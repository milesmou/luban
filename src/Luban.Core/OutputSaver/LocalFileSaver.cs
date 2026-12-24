// Copyright 2025 Code Philosophy
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

using System.Security.Cryptography;
using System.Text.Json;

namespace Luban.OutputSaver;

public static class LocalFileSaver
{
    private const string Index = ".luban-manifest.json";
    private static readonly NLog.Logger Log = NLog.LogManager.GetCurrentClassLogger();

    private static string Hash(byte[] bytes) => Convert.ToHexString(SHA256.HashData(bytes));

    private static string CurrentHash(string path)
    {
        if (!File.Exists(path)) return null;
        using var stream = File.OpenRead(path);
        return Convert.ToHexString(SHA256.HashData(stream));
    }

    private static string CheckedPath(string root, string name)
    {
        var parts = name.Replace('\\', '/').Split('/');
        if (parts.Any(s => s is "" or "." or ".." || s.EndsWith('.') || s.EndsWith(' ') ||
            s.Contains(':') || s.IndexOfAny(Path.GetInvalidFileNameChars()) >= 0))
            throw new IOException($"Invalid output path {name}");
        var path = Path.Combine(root, name);
        for (string part = path; part != null; part = Path.GetDirectoryName(part))
        {
            if (new FileInfo(part).LinkTarget != null || (Directory.Exists(part) &&
                File.GetAttributes(part).HasFlag(FileAttributes.ReparsePoint)))
                throw new IOException($"Linked output path {part}");
        }
        if (Directory.Exists(path)) throw new IOException($"Expected file at {path}");
        return path;
    }

    public static Action Plan(OutputFileManifest manifest, HashSet<string> directories, string input, Diagnostics.DiagnosticReport report)
    {
        string option = manifest.OutputType == OutputType.Code ? BuiltinOptionNames.OutputCodeDir : BuiltinOptionNames.OutputDataDir;
        if (!EnvManager.Current.TryGetOption(manifest.TargetName, option, true, out var directory))
        {
            string group = GenerationContext.Current.Target.Name;
            if (string.IsNullOrWhiteSpace(group) || group.EndsWith('.') || group.EndsWith(' ') ||
                group.IndexOfAny(Path.GetInvalidFileNameChars()) >= 0 || group.IndexOfAny(['/', '\\', ':']) >= 0)
                throw new IOException($"Unsafe default output directory for target {group}");
            directory = Path.Combine("Gen", group, manifest.TargetName);
        }
        string root = Path.TrimEndingDirectorySeparator(Path.GetFullPath(directory));
        if (Path.GetDirectoryName(root) == null || File.Exists(root) ||
            directories.Any(dir => dir.StartsWith(root + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase) ||
                                   root.StartsWith(dir + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase)) ||
            !directories.Add(root) ||
            new[] { input, Environment.CurrentDirectory }.Any(dir =>
                (Path.GetFullPath(dir) + Path.DirectorySeparatorChar).StartsWith(root + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase)))
            throw new IOException($"Unsafe or shared output directory {root}");

        var indexPath = CheckedPath(root, Index);
        var oldIndex = CurrentHash(indexPath);
        var previous = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        var inputs = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        if (oldIndex != null)
        {
            using var doc = JsonDocument.Parse(File.ReadAllBytes(indexPath));
            var json = doc.RootElement;
            if (json.GetProperty("target").GetString() != manifest.TargetName)
                throw new IOException($"Output directory belongs to another target {root}");
            if (json.TryGetProperty("inputs", out var keys))
                foreach (var entry in keys.EnumerateObject()) inputs.Add(entry.Name, entry.Value.GetString());
            foreach (var item in json.GetProperty("files").EnumerateObject())
                previous.Add(item.Name, item.Value.GetString());
        }
        bool clean = !manifest.IsPartial && EnvManager.Current.GetBoolOptionOrDefault($"outputSaver.{manifest.TargetName}",
            BuiltinOptionNames.CleanUpOutputDir, true, true);
        var next = new SortedDictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        var changes = new List<Action>();
        var paths = new HashSet<string>(StringComparer.OrdinalIgnoreCase) { indexPath };
        int skipped = 0, reused = 0;
        var newInputs = new SortedDictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        foreach (var file in manifest.DataFiles.OrderBy(f => f.File, StringComparer.Ordinal))
        {
            string name = file.File.Replace('\\', '/');
            string path = CheckedPath(root, name);
            if (!paths.Add(path)) throw new IOException($"Duplicate output {path}");
            previous.Remove(name, out var expected);
            string actual = CurrentHash(path);
            if (file.InputKey != null)
            {
                newInputs.Add(name, file.InputKey);
                if (actual != null && actual == expected && inputs.GetValueOrDefault(name) == file.InputKey)
                {
                    next.Add(name, actual);
                    reused++;
                    continue;
                }
            }
            byte[] content = file.GetContentBytes();
            string hash = Hash(content);
            next.Add(name, hash);
            if (actual == hash) { skipped++; continue; }
            if (actual != null && actual != expected)
                throw new IOException($"Unmanaged or edited output {path}. Move it aside or use a fresh directory.");
            if (actual == null) report.Created++;
            else report.Updated++;
            report.Changes?.Add(new(actual == null ? "create" : "update", Path.GetRelativePath(Environment.CurrentDirectory, path)));
            Log.Info("[{}] {}", actual == null ? "new" : "update", path);
            changes.Add(() => Write(CheckedPath(root, name), actual, content));
        }
        foreach (var path in paths)
            for (string parent = Path.GetDirectoryName(path); parent != root; parent = Path.GetDirectoryName(parent))
                if (paths.Contains(parent) || File.Exists(parent)) throw new IOException($"Output conflict {parent}");

        foreach (var (name, hash) in previous)
        {
            string path = CheckedPath(root, name);
            if (!paths.Add(path)) throw new IOException($"Invalid manifest entry {name}");
            if (!clean)
            {
                next.Add(name, hash);
                if (inputs.TryGetValue(name, out var key)) newInputs.Add(name, key);
                continue;
            }
            var actual = CurrentHash(path);
            if (actual == null) continue;
            if (actual != hash)
            {
                (report.KeptEdited ??= new()).Add(path);
                Log.Info("[keep edited] {}", path);
                continue;
            }
            report.Deleted++;
            report.Changes?.Add(new("delete", Path.GetRelativePath(Environment.CurrentDirectory, path)));
            Log.Info("[delete] {}", path);
            changes.Add(() => {
                if (CurrentHash(CheckedPath(root, name)) != hash)
                    throw new IOException($"Output changed during generation {path}");
                File.Delete(path);
            });
        }
        using var buffer = new MemoryStream();
        using (var writer = new Utf8JsonWriter(buffer))
        {
            writer.WriteStartObject();
            writer.WriteString("target", manifest.TargetName);
            writer.WriteStartObject("inputs");
            foreach (var (name, key) in newInputs) writer.WriteString(name, key);
            writer.WriteEndObject();
            writer.WriteStartObject("files");
            foreach (var (name, hash) in next) writer.WriteString(name, hash);
            writer.WriteEndObject();
            writer.WriteEndObject();
        }
        report.Unchanged += skipped + reused;
        report.Reused += reused;
        var bytes = buffer.ToArray();
        Log.Info("[{}] planned changes {}, unchanged {}, reused {}", manifest.TargetName, changes.Count, skipped, reused);
        return () => {
            foreach (var change in changes) change();
            if (Hash(bytes) != oldIndex) Write(CheckedPath(root, Index), oldIndex, bytes);
        };
    }

    private static void Write(string path, string expected, byte[] bytes)
    {
        Directory.CreateDirectory(Path.GetDirectoryName(path));
        string temp = path + "." + Guid.NewGuid().ToString("N") + ".tmp";
        try
        {
            File.WriteAllBytes(temp, bytes);
            if (CurrentHash(path) != expected) throw new IOException($"Output changed during generation {path}");
            File.Move(temp, path, expected != null);
        }
        finally { File.Delete(temp); }
    }
}
