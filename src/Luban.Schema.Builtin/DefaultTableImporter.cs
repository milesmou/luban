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

using Luban.DataLoader.Builtin.Excel;
using Luban.Defs;
using Luban.Diagnostics;
using Luban.RawDefs;
using Luban.Schema;
using Luban.Utils;
using System.Text.RegularExpressions;

namespace Luban.Schema.Builtin;

[TableImporter("default")]
public class DefaultTableImporter : ITableImporter
{
    private static readonly NLog.Logger s_logger = NLog.LogManager.GetCurrentClassLogger();

    public List<RawTable> LoadImportTables()
    {
        string dataDir = GenerationContext.GlobalConf.InputDataDir;

        string csvFilePatternStr = EnvManager.Current.GetOptionOrDefault("tableImporter", "filePattern", false, "#([a-zA-Z0-9-._]+)(-.*)?$");
        string sheetNamePatternStr = EnvManager.Current.GetOptionOrDefault("tableImporter", "sheetPattern", false, "^([a-zA-Z0-9._]+)(-.*)?$");
        string tableNamespaceFormatStr = EnvManager.Current.GetOptionOrDefault("tableImporter", "tableNamespaceFormat", false, "{0}");
        string tableNameFormatStr = EnvManager.Current.GetOptionOrDefault("tableImporter", "tableNameFormat", false, "Tb{0}");
        string valueTypeNameFormatStr = EnvManager.Current.GetOptionOrDefault("tableImporter", "valueTypeNameFormat", false, "{0}");
        var csvFilePattern = new Regex(csvFilePatternStr);
        var sheetNamePattern = new Regex(sheetNamePatternStr);

        var tables = new List<RawTable>();
        foreach (string file in Directory.GetFiles(dataDir, "*", SearchOption.AllDirectories))
        {
            if (FileUtil.IsIgnoreFile(dataDir, file))
            {
                continue;
            }
            string fileName = Path.GetFileName(file);
            string ext = Path.GetExtension(fileName).TrimStart('.').ToLowerInvariant();
            if (ext is not ("xlsx" or "csv"))
            {
                continue;
            }

            string relativePath = FileUtil.Standardize(file.Substring(dataDir.Length + 1).TrimStart('\\', '/'));
            string namespaceFromRelativePath = (Path.GetDirectoryName(relativePath) ?? "").Replace('/', '.').Replace('\\', '.');

            if (ext == "xlsx")
            {
                // Each valid sheet (A1 starts with ##) in an .xlsx file is imported as an independent table named by its sheet name.
                foreach (var (sheetName, metaAttrs) in SheetLoadUtil.ReadAllSheetMetaAttrs(file))
                {
                    string trimmedSheetName = sheetName?.Trim();
                    if (string.IsNullOrWhiteSpace(trimmedSheetName)
                        || trimmedSheetName.StartsWith('.')
                        || trimmedSheetName.StartsWith('_')
                        || trimmedSheetName.StartsWith('~')
                        || trimmedSheetName.StartsWith('#'))
                    {
                        continue;
                    }

                    var match = sheetNamePattern.Match(trimmedSheetName);
                    if (!match.Success || match.Groups.Count <= 1)
                    {
                        continue;
                    }

                    string rawTableFullName = match.Groups[1].Value;
                    string comment = match.Groups.Count >= 3 ? match.Groups[2].Value : null;
                    comment = comment != null && comment.Length >= 1 ? comment.TrimStart('-').Trim() : "";

                    var table = CreateRawTable(
                        SchemaSource.Create(file, sheetName),
                        file,
                        $"{sheetName}@{relativePath}",
                        namespaceFromRelativePath,
                        rawTableFullName,
                        comment,
                        metaAttrs,
                        tableNamespaceFormatStr,
                        tableNameFormatStr,
                        valueTypeNameFormatStr);
                    s_logger.Debug("import xlsx sheet table: {} <- {}", TypeUtil.MakeFullName(table.Namespace, table.Name), table.InputFiles[0]);
                    tables.Add(table);
                }
            }
            else
            {
                // CSV uses file name pattern matching (default: #TableName[-Comment].csv).
                string fileNameWithoutExt = Path.GetFileNameWithoutExtension(fileName);
                var match = csvFilePattern.Match(fileNameWithoutExt);
                if (!match.Success || match.Groups.Count <= 1)
                {
                    continue;
                }

                string rawTableFullName = match.Groups[1].Value;
                string comment = match.Groups.Count >= 3 ? match.Groups[2].Value : null;
                comment = comment != null && comment.Length >= 1 ? comment.TrimStart('-').Trim() : "";

                SheetLoadUtil.TryReadTableMetaAttrs(file, out var metaAttrs);

                var table = CreateRawTable(
                    SchemaSource.Create(file),
                    file,
                    relativePath,
                    namespaceFromRelativePath,
                    rawTableFullName,
                    comment,
                    metaAttrs,
                    tableNamespaceFormatStr,
                    tableNameFormatStr,
                    valueTypeNameFormatStr);
                s_logger.Debug("import csv table: {} <- {}", TypeUtil.MakeFullName(table.Namespace, table.Name), table.InputFiles[0]);
                tables.Add(table);
            }
        }

        return tables;
    }

    private static RawTable CreateRawTable(
        SchemaSource source,
        string filePath,
        string inputFileSpec,
        string namespaceFromRelativePath,
        string rawTableFullName,
        string comment,
        Dictionary<string, string> metaAttrs,
        string tableNamespaceFormatStr,
        string tableNameFormatStr,
        string valueTypeNameFormatStr)
    {
        string rawTableNamespace = TypeUtil.GetNamespace(rawTableFullName);
        string rawTableName = TypeUtil.GetName(rawTableFullName);

        // Avoid double prefix like TbTbItem when sheet/file is already named TbItem.
        string baseName = rawTableName;
        if (tableNameFormatStr == "Tb{0}" && rawTableName.Length > 2 && rawTableName.StartsWith("Tb", StringComparison.Ordinal) && char.IsUpper(rawTableName[2]))
        {
            baseName = rawTableName.Substring(2);
        }

        string tableNamespace = TypeUtil.MakeFullName(namespaceFromRelativePath, string.Format(tableNamespaceFormatStr, rawTableNamespace));
        string tableName = string.Format(tableNameFormatStr, baseName);
        string valueTypeFullName = TypeUtil.MakeFullName(tableNamespace, string.Format(valueTypeNameFormatStr, baseName));

        TableMode tableMode = TableMode.MAP;
        string index = "";
        string outputFile = "";
        var tableGroups = new List<string>();

        if (metaAttrs != null && metaAttrs.Count > 0)
        {
            if (metaAttrs.TryGetValue("mode", out string modeStr) && !string.IsNullOrWhiteSpace(modeStr))
            {
                tableMode = modeStr.ToLowerInvariant() switch
                {
                    "one" or "singleton" => TableMode.ONE,
                    "map" => TableMode.MAP,
                    "list" => TableMode.LIST,
                    _ => throw new LubanException("error.schema.invalid_table_mode", modeStr, filePath),
                };
            }
            if (metaAttrs.TryGetValue("index", out string indexStr))
            {
                index = indexStr;
            }
            if (metaAttrs.TryGetValue("output", out string outputStr))
            {
                outputFile = outputStr;
            }
            if (metaAttrs.TryGetValue("group", out string groupStr) && !string.IsNullOrWhiteSpace(groupStr))
            {
                tableGroups = groupStr.Split([',', '|'], StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries).ToList();
            }
        }

        return new RawTable()
        {
            Source = source,
            Namespace = tableNamespace,
            Name = tableName,
            Index = index,
            ValueType = valueTypeFullName,
            ReadSchemaFromFile = true,
            Mode = tableMode,
            Comment = comment,
            Groups = tableGroups,
            InputFiles = new List<string> { inputFileSpec },
            OutputFile = outputFile,
            Tags = new Dictionary<string, string>(),
            Variants = new List<string>(),
        };
    }
}
