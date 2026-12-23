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

using Luban.DataLoader;
using Luban.Diagnostics;
using Luban.Pipeline;
using Luban.RawDefs;
using Luban.Schema;
using Luban.Utils;
using NLog;
using System.Text;

namespace Luban;

internal static class Program
{
    private static string ToolVersion => typeof(Program).Assembly.GetName().Version.ToString(3);

    private sealed class CommandOptions
    {
        public string DataDir { get; set; } = ".";
        public string Target { get; set; } = "all";
        public string TopModule { get; set; } = "cfg";
        public string Manager { get; set; } = "Tables";
        public List<string> TargetGroups { get; } = new();
        public List<string> DefineGroups { get; } = new();
        public List<string> TableSchemas { get; } = new();
        public List<string> BeanSchemas { get; } = new();
        public List<string> EnumSchemas { get; } = new();
        public List<string> CodeTargets { get; } = new();
        public List<string> DataTargets { get; } = new();
        public bool ForceLoadTableDatas { get; set; }
        public List<string> IncludeTags { get; } = new();
        public List<string> ExcludeTags { get; } = new();
        public List<string> Variants { get; } = new();
        public List<string> OutputTables { get; } = new();
        public string TimeZone { get; set; }
        public bool Strict { get; set; }
        public string Locale { get; set; }
        public string ErrorFormat { get; set; } = "text";
        public List<string> Xargs { get; } = new();
        public bool Verbose { get; set; }
    }

    private static ILogger s_logger;

    private static void Main(string[] args)
    {
        BuiltinPluginRegistry.RegisterAll();
        CommandOptions opts = ParseArgs(args);
        SetupApp(opts);
        RunGeneration(opts);
    }

    private static bool UseJsonErrors(CommandOptions opts)
        => string.Equals(opts.ErrorFormat, "json", StringComparison.OrdinalIgnoreCase);

    private static void EmitErrorReport(DiagnosticReport report, CommandOptions opts)
    {
        if (UseJsonErrors(opts))
        {
            Console.Error.WriteLine(report.ToJson());
            return;
        }
        foreach (var err in report.Errors)
        {
            s_logger.Error("[{}] {}{}", err.Category, err.Code != null ? err.Code + ": " : "", err.Message);
            if (!string.IsNullOrEmpty(err.File))
            {
                s_logger.Error("  file: {}", err.File);
            }
            if (!string.IsNullOrEmpty(err.Location))
            {
                s_logger.Error("  location: {}", err.Location);
            }
            if (!string.IsNullOrEmpty(err.FieldPath))
            {
                s_logger.Error("  field: {}", err.FieldPath);
            }
        }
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
        List<SchemaFileInfo> imports = BuildSchemaImports(opts, dataDir);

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

    private static List<SchemaFileInfo> BuildSchemaImports(CommandOptions opts, string dataDir)
    {
        var imports = new List<SchemaFileInfo>();
        bool hasExplicitSchemas = opts.TableSchemas.Count > 0 || opts.BeanSchemas.Count > 0 || opts.EnumSchemas.Count > 0;

        if (hasExplicitSchemas)
        {
            AddExplicitSchemaFiles(imports, dataDir, opts.EnumSchemas, "enum");
            AddExplicitSchemaFiles(imports, dataDir, opts.BeanSchemas, "bean");
            AddExplicitSchemaFiles(imports, dataDir, opts.TableSchemas, "table");
            return imports;
        }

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

    private static void AddExplicitSchemaFiles(List<SchemaFileInfo> imports, string dataDir, List<string> paths, string schemaType)
    {
        foreach (string rawPath in paths)
        {
            string resolved = ResolvePath(dataDir, rawPath);
            if (!File.Exists(resolved) && !Directory.Exists(resolved))
            {
                throw new LubanException("error.schema.file_not_exist", resolved);
            }
            foreach (string subFile in FileUtil.GetFileOrDirectory(dataDir, resolved))
            {
                imports.Add(new SchemaFileInfo { FileName = subFile, Type = schemaType });
            }
        }
    }

    private static string ResolvePath(string baseDir, string path)
    {
        if (Path.IsPathRooted(path))
        {
            return Path.GetFullPath(path);
        }
        string underBase = Path.GetFullPath(Path.Combine(baseDir, path));
        if (File.Exists(underBase) || Directory.Exists(underBase))
        {
            return underBase;
        }
        return Path.GetFullPath(path);
    }

    private static void RunGeneration(CommandOptions opts)
    {
        try
        {
            LubanConfig config = BuildConfig(opts);

            using var scope = PipelineScope.Create(ParseXargs(config.Xargs, opts.Xargs));
            using (scope.Enter())
            {
                scope.Config = config;

                var pipeline = scope.Pipelines.CreatePipeline("default");
                scope.Pipeline = pipeline;
                pipeline.Run(CreatePipelineArgs(opts, config));
                if (opts.Strict && scope.GenerationContext.AnyValidatorFail)
                {
                    var report = DiagnosticReport.ValidationFailed();
                    if (UseJsonErrors(opts))
                    {
                        EmitErrorReport(report, opts);
                    }
                    else
                    {
                        s_logger.Error(MessageCatalog.Format("error.cli.validation_fail"));
                    }
                    Environment.Exit(1);
                }
                if (UseJsonErrors(opts))
                {
                    Console.Error.WriteLine(DiagnosticReport.Success().ToJson());
                }
                s_logger.Info("bye~");
            }
        }
        catch (Exception e)
        {
            if (UseJsonErrors(opts))
            {
                EmitErrorReport(DiagnosticReport.FromException(e), opts);
            }
            else
            {
                PrettyPrintException(e);
                s_logger.Error(MessageCatalog.Format("error.cli.run_failed"));
            }
            Environment.Exit(1);
        }
        finally
        {
            LogManager.Flush();
        }
    }

    private static void PrettyPrintException(Exception e)
    {
        if (TryExtractDataCreateException(e, out var dce))
        {
            s_logger.Error("=======================================================================");
            s_logger.Error(MessageCatalog.Format("error.data.parse_failed"));
            s_logger.Error(MessageCatalog.Format("error.data.parse_file", dce.OriginDataLocation));
            s_logger.Error(MessageCatalog.Format("error.data.parse_location", dce.DataLocationInFile));
            s_logger.Error(MessageCatalog.Format("error.data.parse_err", dce.OriginErrorMsg));
            s_logger.Error(MessageCatalog.Format("error.data.parse_field", dce.VariableFullPathStr));
            s_logger.Error("=======================================================================");
            return;
        }
        do
        {
            s_logger.Error("===> {}", e.Message);
            if (e is LubanException { SchemaOrigin: not null } le)
            {
                if (!string.IsNullOrEmpty(le.SchemaOrigin.File))
                {
                    s_logger.Error("  file: {}", le.SchemaOrigin.File);
                }
                if (!string.IsNullOrEmpty(le.SchemaOrigin.Sheet))
                {
                    s_logger.Error("  sheet: {}", le.SchemaOrigin.Sheet);
                }
            }
            e = e.InnerException;
        } while (e != null);
    }

    private static bool TryExtractDataCreateException(Exception e, out DataCreateException extract)
    {
        if (e is DataCreateException dce)
        {
            extract = dce;
            return true;
        }

        if (e is AggregateException ae)
        {
            foreach (var innerException in ae.InnerExceptions)
            {
                if (TryExtractDataCreateException(innerException, out extract))
                {
                    return true;
                }
            }
        }

        if (e.InnerException != null)
        {
            if (TryExtractDataCreateException(e.InnerException, out extract))
            {
                return true;
            }
        }
        extract = null;
        return false;
    }

    private static CommandOptions ParseArgs(string[] args)
    {
        var opts = new CommandOptions();
        for (int i = 0; i < args.Length; i++)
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
                if (i + 1 >= args.Length)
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
                case "--tableSchema":
                    ReadMultiValues(opts.TableSchemas);
                    break;
                case "--beanSchema":
                    ReadMultiValues(opts.BeanSchemas);
                    break;
                case "--enumSchema":
                    ReadMultiValues(opts.EnumSchemas);
                    break;
                case "-c":
                case "--codeTarget":
                    ReadMultiValues(opts.CodeTargets);
                    break;
                case "-d":
                case "--dataTarget":
                    ReadMultiValues(opts.DataTargets);
                    break;
                case "-f":
                case "--forceLoadTableDatas":
                    opts.ForceLoadTableDatas = true;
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
                case "--strict":
                    opts.Strict = true;
                    break;
                case "--locale":
                    opts.Locale = ReadSingleValue();
                    break;
                case "--errorFormat":
                    opts.ErrorFormat = ReadSingleValue();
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
        Console.Error.WriteLine($"Error: {message}");
        PrintHelp();
        Environment.Exit(1);
    }

    private static void PrintHelp()
    {
        Console.Error.WriteLine($$"""
            Luban {{ToolVersion}} (NativeAOT Lite: C#, TypeScript, JavaScript, GDScript | xlsx, UTF-8 csv | bin, json)
            Usage: Luban [options]

            Config & Schema (no luban.conf required):
              --dataDir <dir>             input data directory (default: .)
              -t, --target <name>         target name: all|client|server|editor|<custom> (default: all)
              --topModule <ns>            top module / namespace (default: cfg; pass "" for none)
              --manager <name>            root tables manager class name (default: Tables)
              -g, --group <groups>        override groups for current target, e.g. -g c,s
              --defineGroup <specs>       define available groups (default: c,s,e:optional)
              --tableSchema <files>       table schema xlsx/csv (auto-discovers __tables__.xlsx/.csv)
              --beanSchema <files>        bean schema xlsx/csv (auto-discovers __beans__.xlsx/.csv)
              --enumSchema <files>        enum schema xlsx/csv (auto-discovers __enums__.xlsx/.csv)

            Generation Options:
              -c, --codeTarget <names>    cs-bin, cs-simple-json, cs-dotnet-json, cs-newtonsoft-json,
                                          cs-editor-json, typescript-bin, typescript-json,
                                          javascript-bin, javascript-json, gdscript-json, schema-json
              -d, --dataTarget <names>    bin (.bin) or json (compact .json)
              -f, --forceLoadTableDatas   force load table datas when no dataTarget
              -i, --includeTag <tags>     include tag
              -e, --excludeTag <tags>     exclude tag
              --variant <k=v>             field/table variants
              -o, --outputTable <names>   output table
              --timeZone <tz>             time zone
              --strict                    treat validation failure as error
              --locale <en|zh>            locale for error/warning messages
              --errorFormat <text|json>   error output format (default: text)
              -x, --xargs <k=v>           extra args like -x outputCodeDir=... -x outputDataDir=...
                                          -x bin.fileExt=bytes changes the binary suffix to .bytes
                                          -x json.compact=false enables indented JSON
              -v, --verbose               verbose logging
              -h, --help                  show help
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
            ForceLoadTableDatas = opts.ForceLoadTableDatas,
            SchemaCollector = "default",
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
        Console.OutputEncoding = Encoding.UTF8;
        Encoding.RegisterProvider(Utf8FallbackEncodingProvider.Instance);

        int processorCount = Environment.ProcessorCount;
        ThreadPool.SetMinThreads(Math.Max(4, processorCount), 0);
        ThreadPool.SetMaxThreads(Math.Max(16, processorCount * 2), 2);

        ConfigureLogging(opts.Verbose);
        s_logger = LogManager.GetCurrentClassLogger();
        MessageCatalog.Init(opts.Locale);
        PrintCopyRight();
    }

    private static void ConfigureLogging(bool verbose)
    {
        LogManager.MinLevel = verbose ? LogLevel.Debug : LogLevel.Info;
    }

    private static void PrintCopyRight()
    {
        s_logger.Info(" ==========================================================================================");
        s_logger.Info("");
        s_logger.Info("  Luban is developed by Code Philosophy Technology Co., LTD. https://code-philosophy.com");
        s_logger.Info("  Github: https://github.com/focus-creative-games/luban");
        s_logger.Info("  Document: https://www.datable.cn");
        s_logger.Info("");
        s_logger.Info(" ==========================================================================================");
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
