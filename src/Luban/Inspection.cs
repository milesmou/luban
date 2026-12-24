using Luban.DataExporter.Builtin.Json;
using Luban.Defs;
using Luban.Diagnostics;
using Luban.Schema;
using System.Text.Encodings.Web;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Luban;

internal static partial class Program
{
    private static readonly JsonWriterOptions CompactJson = new() { Encoder = JavaScriptEncoder.UnsafeRelaxedJsonEscaping };

    private static void WriteResult(JsonNode node)
    {
        using var stream = Console.OpenStandardOutput();
        using (var writer = new Utf8JsonWriter(stream, CompactJson)) node.WriteTo(writer);
        Console.WriteLine();
    }

    private static DiagnosticReport CliError(string message) => new()
    {
        ExitCode = 1,
        Errors = { new DiagnosticItem { Category = "cli", Code = "error.cli.argument", Message = message } }
    };

    private static void Inspect(CommandOptions opts, GenerationContext ctx)
    {
        if (opts.Inspect == "schema")
        {
            Console.WriteLine(SchemaJsonExporter.Export(ctx));
            return;
        }
        var tables = ctx.ExportTables;
        if (opts.Inspect == "list")
        {
            var list = new JsonArray();
            foreach (var entry in tables.OrderBy(t => t.FullName, StringComparer.Ordinal))
                list.Add((JsonNode)Summary(entry));
            WriteResult(list);
            return;
        }
        var table = ResolveTable(tables, opts.Table);
        if (opts.Inspect == "get")
        {
            var records = ctx.GetTableExportDataList(table);
            if (opts.Id != null)
            {
                if (table.IndexField == null || table.IndexList.Count > 1)
                    throw new ArgumentException("--id requires a single primary key.");
                records = records.Where(r =>
                {
                    var key = r.Data.GetField(table.IndexField.Name);
                    return (key is Datas.DString text ? text.Value : key.ToString()) == opts.Id;
                }).ToList();
            }
            using var stream = Console.OpenStandardOutput();
            using (var writer = new Utf8JsonWriter(stream, CompactJson))
                new JsonDataTarget().WriteAsArray(records, writer, JsonDataVisitor.Ins);
            Console.WriteLine();
            return;
        }
        var info = Summary(table);
        info["mode"] = table.Mode.ToString().ToLowerInvariant();
        info["bean"] = table.ValueTType.DefBean.FullName;
        if (!string.IsNullOrEmpty(table.Comment)) info["comment"] = table.Comment;
        if (table.Groups is { Count: > 0 }) info["groups"] = Strings(table.Groups);
        var fields = new JsonObject();
        var details = new JsonObject();
        foreach (var field in table.ValueTType.DefBean.HierarchyFields)
        {
            fields[field.Name] = field.Type;
            var meta = new JsonObject();
            if (!string.IsNullOrEmpty(field.Comment)) meta["comment"] = field.Comment;
            if (!string.IsNullOrEmpty(field.Alias)) meta["alias"] = field.Alias;
            if (field.Groups is { Count: > 0 }) meta["groups"] = Strings(field.Groups);
            if (field.Tags is { Count: > 0 })
            {
                var tags = new JsonObject();
                foreach (var (key, value) in field.Tags) tags[key] = value;
                meta["tags"] = tags;
            }
            if (meta.Count > 0) details[field.Name] = meta;
        }
        info["fields"] = fields;
        if (details.Count > 0) info["details"] = details;
        info["dependencies"] = Strings(table.Dependencies().Select(t => t.FullName));
        info["dependents"] = Strings(tables.Where(t => t.Dependencies().Contains(table)).Select(t => t.FullName).Order(StringComparer.Ordinal));
        WriteResult(info);
    }

    private static JsonArray Strings(IEnumerable<string> values) =>
        new(values.Select(value => (JsonNode)JsonValue.Create(value)).ToArray());

    private static JsonObject Summary(DefTable table)
    {
        var summary = new JsonObject { ["name"] = table.FullName, ["key"] = table.Index };
        if (table.InputFiles.Count == 1) summary["file"] = table.InputFiles[0];
        else summary["files"] = Strings(table.InputFiles);
        return summary;
    }

    private static DefTable ResolveTable(List<DefTable> tables, string name)
    {
        int start = name.LastIndexOf('.') + 1;
        string qualified = name.Insert(start, "Tb");
        var matches = tables.Where(t => start == 0
            ? t.Name == name || t.Name == qualified
            : t.FullName == name || t.FullName == qualified).ToList();
        if (matches.Count == 1) return matches[0];
        if (matches.Count == 0) throw new ArgumentException($"Unknown table {name}. Use luban list.");
        var exact = matches.FirstOrDefault(t => t.FullName == name);
        if (exact != null) return exact;
        throw new ArgumentException($"Ambiguous table {name}. Use a full name: {string.Join(", ", matches.Select(t => t.FullName))}");
    }
}
