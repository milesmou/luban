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

using Luban.Diagnostics;
using Luban.Pipeline;
using Luban.RawDefs;
using Luban.Schema;
using Luban.Utils;
using NLog;
using System.Text;

namespace Luban;

internal static partial class Program
{
    private static string ToolVersion => typeof(Program).Assembly.GetName().Version.ToString(3);

    private sealed class CommandOptions
    {
        public string DataDir { get; set; } = Directory.Exists("Data") ? "Data" : ".";
        public string Target { get; set; } = "all";
        public string TopModule { get; set; } = "cfg";
        public string Manager { get; set; } = "Tables";
        public List<string> TargetGroups { get; } = new();
        public List<string> DefineGroups { get; } = new();
        public List<string> CodeTargets { get; } = new();
        public List<string> DataTargets { get; } = new();
        public List<string> IncludeTags { get; } = new();
        public List<string> ExcludeTags { get; } = new();
        public List<string> Variants { get; } = new();
        public List<string> OutputTables { get; } = new();
        public string TimeZone { get; set; }
        public string Inspect, Table, Id, DataVersion;
        public bool DryRun;
        public List<string> Xargs { get; } = new();
        public bool Verbose { get; set; }
    }

    private static void Main(string[] args)
    {
        Console.OutputEncoding = new UTF8Encoding(false);
        CommandOptions opts;
        try { opts = ParseArgs(args); }
        catch (ArgumentException ex)
        {
            Console.Error.WriteLine(CliError(ex.Message).ToJson());
            Environment.ExitCode = 1;
            return;
        }
        SetupApp(opts);
        RunGeneration(opts);
    }

    private static LubanConfig BuildConfig(CommandOptions opts)
    {
        string dataDir = Path.GetFullPath(string.IsNullOrWhiteSpace(opts.DataDir) ? "." : opts.DataDir);
        if (!Directory.Exists(dataDir))
        {
            throw new LubanException("error.schema.file_not_exist", dataDir);
        }

        List<RawGroup> groups = BuildGroups(opts);
        List<RawTarget> targets = BuildTargets(opts, groups);
        List<SchemaFileInfo> imports = BuildSchemaImports(dataDir);

        return new LubanConfig
        {
            ConfigFileName = "cli",
            ConfigDir = FileUtil.Standardize(dataDir),
            InputDataDir = dataDir,
            Groups = groups,
            Targets = targets,
            Imports = imports,
            Xargs = new List<string>(),
        };
    }

    private static List<RawGroup> BuildGroups(CommandOptions opts)
    {
        if (opts.DefineGroups.Count == 0)
        {
            return new List<RawGroup>
            {
                new() { Names = new List<string> { "c" }, IsDefault = true },
                new() { Names = new List<string> { "s" }, IsDefault = true },
                new() { Names = new List<string> { "e" }, IsDefault = false },
            };
        }

        var result = new List<RawGroup>();
        foreach (string raw in opts.DefineGroups)
        {
            foreach (string token in raw.Split(',', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries))
            {
                bool isDefault = true;
                string namePart = token;
                int colon = token.IndexOf(':');
                if (colon > 0)
                {
                    namePart = token[..colon].Trim();
                    string flag = token[(colon + 1)..].Trim();
                    isDefault = !string.Equals(flag, "optional", StringComparison.OrdinalIgnoreCase)
                        && !string.Equals(flag, "false", StringComparison.OrdinalIgnoreCase);
                }
                var aliases = namePart.Split('|', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries).ToList();
                if (aliases.Count > 0)
                {
                    result.Add(new RawGroup { Names = aliases, IsDefault = isDefault });
                }
            }
        }
        return result;
    }

    private static List<RawTarget> BuildTargets(CommandOptions opts, List<RawGroup> definedGroups)
    {
        List<string> explicitGroups = opts.TargetGroups
            .SelectMany(g => g.Split(',', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries))
            .ToList();

        List<string> allGroupNames = definedGroups
            .SelectMany(g => g.Names)
            .Distinct(StringComparer.Ordinal)
            .ToList();

        List<string> ResolveTargetGroups(string targetName, List<string> defaultGroups)
        {
            if (explicitGroups.Count > 0 && string.Equals(targetName, opts.Target, StringComparison.Ordinal))
            {
                return explicitGroups;
            }
            return defaultGroups;
        }

        var targets = new List<RawTarget>
        {
            new() { Name = "client", Manager = opts.Manager, TopModule = opts.TopModule, Groups = ResolveTargetGroups("client", new List<string> { "c" }) },
            new() { Name = "server", Manager = opts.Manager, TopModule = opts.TopModule, Groups = ResolveTargetGroups("server", new List<string> { "s" }) },
            new() { Name = "editor", Manager = opts.Manager, TopModule = opts.TopModule, Groups = ResolveTargetGroups("editor", new List<string> { "e" }) },
            new() { Name = "all", Manager = opts.Manager, TopModule = opts.TopModule, Groups = ResolveTargetGroups("all", allGroupNames) },
        };

        if (!targets.Any(t => string.Equals(t.Name, opts.Target, StringComparison.Ordinal)))
        {
            targets.Add(new RawTarget
            {
                Name = opts.Target,
                Manager = opts.Manager,
                TopModule = opts.TopModule,
                Groups = explicitGroups.Count > 0 ? explicitGroups : allGroupNames,
            });
        }

        return targets;
    }

    private static List<SchemaFileInfo> BuildSchemaImports(string dataDir)
    {
        var imports = new List<SchemaFileInfo>();
        // Auto-discover conventional Excel/CSV schema files under dataDir (and optional Defines/ subdir).
        var searchDirs = new List<string> { dataDir };
        string definesDir = Path.Combine(dataDir, "Defines");
        if (Directory.Exists(definesDir))
        {
            searchDirs.Add(definesDir);
        }

        (string BaseName, string Type)[] conventions =
        [
            ("__enums__", "enum"),
            ("__beans__", "bean"),
            ("__tables__", "table"),
        ];

        string[] exts = [".xlsx", ".csv"];
        foreach (string dir in searchDirs)
        {
            foreach (var (baseName, schemaType) in conventions)
            {
                foreach (string ext in exts)
                {
                    string candidate = Path.Combine(dir, baseName + ext);
                    if (File.Exists(candidate))
                    {
                        imports.Add(new SchemaFileInfo { FileName = candidate, Type = schemaType });
                    }
                }
            }
        }

        return imports;
    }

    private static void ApplyGenerationDefaults(CommandOptions opts, EnvManager env)
    {
        if (opts.Inspect != null) return;

        // Previously a code target with an explicit code directory and no -d meant code only.
        if (opts.DataTargets.Count == 0)
        {
            var targets = opts.CodeTargets.Where(name => name != "schema-json").ToArray();
            var formats = targets.Select(name => name.EndsWith("-bin", StringComparison.Ordinal) ? "bin" : "json").Distinct().ToArray();
            bool codeOnly = targets.All(name => env.TryGetOption(name, BuiltinOptionNames.OutputCodeDir, true, out _)) &&
                            !formats.Any(name => env.TryGetOption(name, BuiltinOptionNames.OutputDataDir, true, out _));
            if (!codeOnly) opts.DataTargets.AddRange(formats);
        }
    }

    private static void RunGeneration(CommandOptions opts)
    {
        try
        {
            LubanConfig config = BuildConfig(opts);

            using var scope = PipelineScope.Create(ParseXargs(config.Xargs, opts.Xargs), BuiltinPluginRegistry.RegisterScope);
            using (scope.Enter())
            {
                scope.Config = config;
                ApplyGenerationDefaults(opts, scope.Env);

                var report = DefaultPipeline.Run(CreatePipelineArgs(opts, config));
                if (!report.Ok)
                {
                    Console.Error.WriteLine(report.ToJson());
                    Environment.ExitCode = report.ExitCode;
                    return;
                }
                if (opts.Inspect != null) Inspect(opts, scope.GenerationContext);
                else Console.WriteLine(report.ToJson());
            }
        }
        catch (Exception e)
        {
            var report = e is ArgumentException ? CliError(e.Message) : DiagnosticReport.FromException(e);
            Console.Error.WriteLine(report.ToJson());
            Environment.ExitCode = 1;
        }
        finally
        {
            LogManager.Flush();
        }
    }

    private static CommandOptions ParseArgs(string[] args)
    {
        var opts = new CommandOptions();
        int start = 0;
        if (args.Length > 0 && args[0] is "list" or "info" or "get" or "schema")
        {
            opts.Inspect = args[start++];
            if (opts.Inspect is "get" or "info")
            {
                if (start == args.Length || IsOptionToken(args[start])) FailUsage($"{opts.Inspect} requires a table name.");
                opts.Table = args[start++];
                if (opts.Inspect == "get" && start < args.Length && !IsOptionToken(args[start])) opts.Id = args[start++];
            }
        }
        for (int i = start; i < args.Length; i++)
        {
            string arg = args[i];
            if (arg is "-h" or "--help")
            {
                PrintHelp();
                Environment.Exit(0);
            }
            if (arg is "--version")
            {
                Console.WriteLine($"Luban {ToolVersion} (NativeAOT Lite)");
                Environment.Exit(0);
            }

            string key = arg;
            string inlineValue = null;
            if (arg.StartsWith("--", StringComparison.Ordinal))
            {
                int eq = arg.IndexOf('=');
                if (eq > 0)
                {
                    key = arg[..eq];
                    inlineValue = arg[(eq + 1)..];
                }
            }

            string ReadSingleValue()
            {
                if (inlineValue != null)
                {
                    return inlineValue;
                }
                if (i + 1 >= args.Length || IsOptionToken(args[i + 1]))
                {
                    FailUsage($"Option '{key}' requires a value.");
                }
                return args[++i];
            }

            void ReadMultiValues(List<string> target)
            {
                if (inlineValue != null)
                {
                    target.Add(inlineValue);
                    return;
                }
                int added = 0;
                while (i + 1 < args.Length && !IsOptionToken(args[i + 1]))
                {
                    target.Add(args[++i]);
                    added++;
                }
                if (added == 0)
                {
                    FailUsage($"Option '{key}' requires at least one value.");
                }
            }

            switch (key)
            {
                case "--dataDir":
                    opts.DataDir = ReadSingleValue();
                    break;
                case "-t":
                case "--target":
                    opts.Target = ReadSingleValue();
                    break;
                case "--topModule":
                    opts.TopModule = ReadSingleValue();
                    break;
                case "--manager":
                    opts.Manager = ReadSingleValue();
                    break;
                case "-g":
                case "--group":
                    ReadMultiValues(opts.TargetGroups);
                    break;
                case "--defineGroup":
                    ReadMultiValues(opts.DefineGroups);
                    break;
                case "-c":
                case "--codeTarget":
                    ReadMultiValues(opts.CodeTargets);
                    break;
                case "-d":
                case "--dataTarget":
                    ReadMultiValues(opts.DataTargets);
                    break;
                case "-i":
                case "--includeTag":
                    ReadMultiValues(opts.IncludeTags);
                    break;
                case "-e":
                case "--excludeTag":
                    ReadMultiValues(opts.ExcludeTags);
                    break;
                case "--variant":
                    ReadMultiValues(opts.Variants);
                    break;
                case "-o":
                case "--outputTable":
                    ReadMultiValues(opts.OutputTables);
                    break;
                case "--timeZone":
                    opts.TimeZone = ReadSingleValue();
                    break;
                case "--listTables":
                case "--describe":
                case "--query":
                    if (opts.Inspect != null) FailUsage("Choose one inspection command.");
                    opts.Inspect = key switch { "--listTables" => "list", "--describe" => "info", _ => "get" };
                    if (key != "--listTables") opts.Table = ReadSingleValue();
                    break;
                case "--id":
                    if (opts.Id != null) FailUsage("Only one record id is allowed.");
                    opts.Id = ReadSingleValue();
                    break;
                case "--dryRun":
                    opts.DryRun = true;
                    break;
                case "--dataVersion":
                    opts.DataVersion = ReadSingleValue();
                    if (!System.Text.RegularExpressions.Regex.IsMatch(opts.DataVersion, @"\A[A-Za-z0-9_.-]{1,128}\z"))
                        FailUsage("Invalid --dataVersion");
                    break;
                case "-x":
                case "--xargs":
                    ReadMultiValues(opts.Xargs);
                    break;
                case "-v":
                case "--verbose":
                    opts.Verbose = true;
                    break;
                default:
                    FailUsage($"Unknown option: '{arg}'");
                    break;
            }
        }

        if (opts.Id != null && opts.Inspect != "get") FailUsage("--id requires get");
        if (opts.Inspect != null)
        {
            if (opts.CodeTargets.Count + opts.DataTargets.Count > 0 || opts.DryRun)
                FailUsage("Inspection cannot be combined with generation.");
        }
        return opts;
    }

    private static bool IsOptionToken(string token)
    {
        if (string.IsNullOrEmpty(token) || token[0] != '-')
        {
            return false;
        }
        if (token.StartsWith("--", StringComparison.Ordinal))
        {
            return token.Length > 2;
        }
        return token.Length == 2 && char.IsLetter(token[1]);
    }

    private static void FailUsage(string message)
    {
        throw new ArgumentException(message);
    }

    private static void PrintHelp()
    {
        Console.Error.WriteLine($$"""
            Luban {{ToolVersion}} (NativeAOT Lite: C#, TypeScript, JavaScript, GDScript | xlsx, UTF-8 csv | bin, json)
            Usage: Luban [list | info <table> | get <table> [id] | schema] [options]

            Quick start:
              luban                       validate all tables, no files written
              luban -c typescript-bin     generate TypeScript and Bin in Gen/all/
              luban -c cs-bin gdscript-json   generate both Bin and JSON

            Input and inspection:
              --dataDir <dir>             input directory (default: ./Data if present, else .)
              -t, --target <name>         target name: all|client|server|editor|<custom> (default: all)
              list                        list tables, input files and keys
              info <table>                fields, constraints and dependencies
              get <table> [id]            exported rows after strict validation
              schema                      full schema on stdout, no files written
              Short names are accepted when unique, e.g. luban get Item 1001.
              JSON results go to stdout, failures to stderr. Use -v for logs on stderr.

            Generation (strict validation and automatic incremental export):
              Outputs go to Gen/<target>/<code or data name>/ unless overridden.
              Without -d, infer formats from -c. Setting only outputCodeDir keeps code-only mode.
              --dryRun                    preview file changes without writing
              --dataVersion <version>     generate luban.version and version checks
              -c, --codeTarget <names>    cs-bin, cs-simple-json, cs-dotnet-json,
                                          typescript-bin, typescript-json,
                                          javascript-bin, javascript-json, gdscript-json, schema-json
              -d, --dataTarget <names>    bin (.bin) or json (compact .json)
              -x, --xargs <k=v>           extra args like -x outputCodeDir=... -x outputDataDir=...
                                          -x bin.fileExt=bytes changes the binary suffix to .bytes
                                          -x json.compact=false enables indented JSON
              -v, --verbose               verbose logging
              -h, --help                  show all options
              --version                   print version

            Advanced options:
              --listTables, --describe <table>, --query <table> [--id key]   aliases for list, info, get
              Schema files: __tables__, __beans__, __enums__ (.csv or .xlsx) in the input directory or Defines/
              --topModule <ns>            top module / namespace (default: cfg; pass "" for none)
              --manager <name>            root tables manager class name (default: Tables)
              -g, --group <groups>        override groups for current target, e.g. -g c,s
              --defineGroup <specs>       define available groups (default: c,s,e:optional)
              -i, --includeTag <tags>     include tag
              -e, --excludeTag <tags>     exclude tag
              --variant <k=v>             field/table variants
              -o, --outputTable <names>   output table
              --timeZone <tz>             time zone
            """);
    }

    private static Dictionary<string, string> ParseXargs0(IEnumerable<string> xargs)
    {
        var result = new Dictionary<string, string>();
        if (xargs == null)
        {
            return result;
        }
        foreach (var arg in xargs)
        {
            string[] pair = arg.Split('=', 2);
            if (pair.Length != 2)
            {
                throw new LubanException("error.cli.invalid_xargs", arg);
            }

            if (!result.TryAdd(pair[0], pair[1]))
            {
                throw new LubanException("error.cli.duplicate_xargs", arg);
            }
        }
        return result;
    }

    private static Dictionary<string, string> ParseXargs(IEnumerable<string> defaultXargs, IEnumerable<string> cmdXargs)
    {
        var defaultXargsMap = ParseXargs0(defaultXargs);
        var cmdXargsMap = ParseXargs0(cmdXargs);
        foreach (var kv in cmdXargsMap)
        {
            defaultXargsMap[kv.Key] = kv.Value;
        }
        return defaultXargsMap;
    }

    private static Dictionary<string, string> ParseVariants(IEnumerable<string> variants)
    {
        var result = new Dictionary<string, string>();
        if (variants == null)
        {
            return result;
        }
        foreach (var variant in variants)
        {
            string[] pair = variant.Split('=', 2);
            if (pair.Length != 2)
            {
                throw new LubanException("error.cli.invalid_variant", variant);
            }

            if (!result.TryAdd(pair[0], pair[1]))
            {
                throw new LubanException("error.cli.duplicate_variant", variant);
            }
        }
        return result;
    }

    private static PipelineArguments CreatePipelineArgs(CommandOptions opts, LubanConfig config)
    {
        return new PipelineArguments()
        {
            Target = opts.Target,
            Inspection = opts.Inspect != null,
            SchemaOnly = opts.Inspect is "list" or "info" or "schema" ||
                         (opts.DataTargets.Count == 0 && opts.CodeTargets.Count > 0 && opts.CodeTargets.All(name => name == "schema-json")),
            DryRun = opts.DryRun,
            DataVersion = opts.DataVersion,
            Config = config,
            OutputTables = opts.OutputTables,
            CodeTargets = opts.CodeTargets,
            DataTargets = opts.DataTargets,
            IncludeTags = opts.IncludeTags,
            ExcludeTags = opts.ExcludeTags,
            Variants = ParseVariants(opts.Variants),
            TimeZone = opts.TimeZone,
        };
    }

    private static void SetupApp(CommandOptions opts)
    {
        ConsoleUtil.EnableQuickEditMode(false);
        Console.OutputEncoding = new UTF8Encoding(false);
        Encoding.RegisterProvider(Utf8FallbackEncodingProvider.Instance);

        int processorCount = Environment.ProcessorCount;
        ThreadPool.SetMinThreads(Math.Max(4, processorCount), 0);
        ThreadPool.SetMaxThreads(Math.Max(16, processorCount * 2), 2);

        LogManager.MinLevel = opts.Verbose ? LogLevel.Debug : (LogLevel)int.MaxValue;
        MessageCatalog.Init(null);
    }

    /// <summary>
    /// Minimal EncodingProvider to satisfy ExcelDataReader's default codepage 1252 lookup
    /// without bundling the large System.Text.Encoding.CodePages tables.
    /// </summary>
    private sealed class Utf8FallbackEncodingProvider : EncodingProvider
    {
        public static readonly Utf8FallbackEncodingProvider Instance = new();

        public override Encoding GetEncoding(int codepage) => codepage == 1252 ? Encoding.UTF8 : null;

        public override Encoding GetEncoding(string name) =>
            string.Equals(name, "windows-1252", StringComparison.OrdinalIgnoreCase) ? Encoding.UTF8 : null;
    }
}
