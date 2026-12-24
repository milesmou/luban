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

using Luban.CodeTarget;
using Luban.CustomBehaviour;
using Luban.DataTarget;
using Luban.Defs;
using Luban.Diagnostics;
using Luban.OutputSaver;
using Luban.Schema;
using Luban.Validator;
using NLog;

namespace Luban.Pipeline;

public static class DefaultPipeline
{
    private static readonly Logger Log = LogManager.GetCurrentClassLogger();

    public static DiagnosticReport Run(PipelineArguments args)
    {
        var collector = SchemaManager.Ins.CreateSchemaCollector("default");
        collector.SetVariants(args.Variants);
        collector.Load(args.Config);
        var ctx = new GenerationContext { DataVersion = args.DataVersion };
        ctx.Init(new GenerationContextBuilder
        {
            Assembly = new DefAssembly(collector.CreateRawAssembly(), args.Target, args.OutputTables, args.Config.Groups, args.Variants, args.Inspection),
            IncludeTags = args.IncludeTags,
            ExcludeTags = args.ExcludeTags,
            TimeZone = args.TimeZone,
        });

        if (args.DataTargets.Count > 0)
        {
            ctx.InputHashes = new();
            // Bump the cache format when serialization rules change.
            var key = string.Join("\0", "luban-data-v1", Environment.OSVersion.Platform,
                System.Globalization.CultureInfo.CurrentCulture.Name, TimeZoneInfo.Local.Id,
                string.Join("\0", Environment.GetCommandLineArgs().Skip(1).Where(a => a != "--dryRun")),
                SchemaJsonExporter.Export(ctx));
            ctx.ExportKey = Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(System.Text.Encoding.UTF8.GetBytes(key)));
        }
        var report = DiagnosticReport.Success();
        report.Tables = args.SchemaOnly ? ctx.ExportTables.Count : ctx.Tables.Count;
        if (!args.SchemaOnly)
        {
            ctx.LoadDatas();
            Log.Info("validation begin");
            new DataValidatorContext(ctx.Assembly).ValidateTables(ctx.Tables);
            Log.Info("validation end");
            report.Records = ctx.Tables.Sum(table => ctx.GetTableAllDataList(table).Count);
            if (ctx.AnyValidatorFail)
            {
                report.Ok = false;
                report.ExitCode = 1;
                report.Errors = ctx.ValidationErrors.OrderBy(e => e.File).ThenBy(e => e.Row)
                    .ThenBy(e => e.Column).ThenBy(e => e.FieldPath).ToList();
                return report;
            }
        }

        // Each task owns its manifest and its async-local code target.
        if (args.CodeTargets.Count + args.DataTargets.Count == 0) return report;
        report.Created = report.Updated = report.Deleted = report.Unchanged = report.Reused = 0;
        if (args.DryRun)
        {
            report.DryRun = true;
            report.Changes = new();
        }
        var tasks = args.CodeTargets.Select(name => Task.Run(() => GenerateCode(name, ctx)))
            .Concat(args.DataTargets.Select(name => Task.Run(() => GenerateData(name, ctx)))).ToArray();
        Task.WaitAll(tasks);
        var directories = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        var plans = new List<Action>();
        foreach (var task in tasks)
        {
            var output = task.Result;
            if (output == null || SkipOutput(output.TargetName, BuiltinOptionNames.OutputSaver, "local")) continue;
            output.IsPartial = args.OutputTables is { Count: > 0 };
            plans.Add(LocalFileSaver.Plan(output, directories, args.Config.InputDataDir, report));
        }
        if (!args.DryRun)
            foreach (var plan in plans) plan();
        return report;
    }

    // Legacy null options suppress output entirely. An empty manifest would delete prior files.
    private static bool SkipOutput(string target, string option, string supported)
    {
        string value = EnvManager.Current.GetOptionOrDefault(target, option, true, supported);
        if (value == "null") return true;
        if (value != supported) throw new LubanException("error.cli.invalid_xargs", $"{option}={value}");
        return false;
    }

    private static OutputFileManifest GenerateCode(string name, GenerationContext ctx)
    {
        var target = CustomBehaviourManager.Ins.Create<ICodeTarget>(name);
        GenerationContext.CurrentCodeTarget = target;
        var output = new OutputFileManifest(name, OutputType.Code);
        target.ValidateDefinition(ctx);
        target.Handle(ctx, output);
        return output;
    }

    private static OutputFileManifest GenerateData(string name, GenerationContext ctx)
    {
        var target = CustomBehaviourManager.Ins.Create<DataTargetBase>(name);
        if (SkipOutput("", BuiltinOptionNames.DataExporter, "default")) return null;

        var output = new OutputFileManifest(name, OutputType.Data);
        Parallel.ForEach(ctx.ExportTables, table =>
        {
            OutputFile Export() => target.ExportTable(table, ctx.GetTableExportDataList(table));
            output.AddFile(new OutputFile
            {
                File = target.TablePath(table),
                InputKey = ctx.ExportKey + ctx.InputHashes[table],
                Render = () => Export().GetContentBytes(),
            });
        });
        if (ctx.DataVersion != null)
            output.AddFile(new OutputFile { File = "luban.version", Content = ctx.DataVersion });
        return output;
    }
}
