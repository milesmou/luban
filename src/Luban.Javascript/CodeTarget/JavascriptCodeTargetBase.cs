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

using Luban.CodeFormat;
using Luban.CodeTarget;
using Luban.Defs;
using Luban.Javascript.TemplateExtensions;
using Luban.TemplateExtensions;
using Luban.Types;
using System.Text;

namespace Luban.Javascript.CodeTarget;

public abstract class JavascriptCodeTargetBase : AllInOneCodeTargetBase
{
    public override string FileHeader => CommonFileHeaders.AUTO_GENERATE_C_LIKE;

    protected override string FileSuffixName => "js";

    protected override ICodeStyle DefaultCodeStyle => CodeFormatManager.Ins.TypescriptDefaultCodeStyle;

    protected override string DefaultOutputFileName => "schema.js";

    private static readonly HashSet<string> s_preservedKeyWords = new()
    {
        "class", "function", "var", "let", "const", "if", "else", "switch", "case", "default",
        "for", "while", "do", "break", "continue", "return", "try", "catch", "finally", "throw",
        "new", "delete", "typeof", "instanceof", "void", "this", "super", "extends", "import",
        "export", "from", "as", "in", "of", "await", "async", "yield", "with", "debugger",
        "static", "get", "set",
        "enum", "implements", "interface", "package", "private", "protected", "public"
    };

    protected override IReadOnlySet<string> PreservedKeyWords => s_preservedKeyWords;

    protected abstract bool IsBinMode { get; }

    protected abstract string DeserializeExpr(string fieldName, string sourceVar, TType type);

    private string GetRefName(DefField field) => $"{CodeStyle.FormatProperty(field.Name)}_ref";

    private string GenerateResolveFieldRef(DefField field)
    {
        string fieldName = CodeStyle.FormatProperty(field.Name);
        if (TypeTemplateExtension.CanGenerateRef(field))
        {
            DefTable refTable = TypeTemplateExtension.GetRefTable(field);
            string tableName = refTable.Name;
            if (field.IsNullable)
            {
                return $"this.{GetRefName(field)} = this.{fieldName}!= null ? tables.{tableName}.get(this.{fieldName}) : null";
            }
            return $"this.{GetRefName(field)} = tables.{tableName}.get(this.{fieldName})";
        }
        if (TypeTemplateExtension.IsFieldBeanNeedResolveRef(field))
        {
            return $"this.{fieldName}?.resolve(tables);";
        }
        if (TypeTemplateExtension.IsFieldArrayLikeNeedResolveRef(field))
        {
            return $"for (let _e of this.{fieldName}) {{ _e?.resolve(tables); }}";
        }
        if (TypeTemplateExtension.IsFieldMapNeedResolveRef(field))
        {
            return $"for (let [_, _e] of this.{fieldName}) {{ _e?.resolve(tables); }}";
        }
        return string.Empty;
    }

    protected override string GenerateSchema(GenerationContext ctx)
    {
        var sb = new StringBuilder(64 * 1024);
        string ctorArg = IsBinMode ? "_buf_" : "_json_";

        sb.Append('\n');
        // Enums
        foreach (var @enum in ctx.ExportEnums)
        {
            if (!string.IsNullOrEmpty(@enum.Comment))
            {
                sb.Append("/**\n");
                sb.Append($" * {TypeTemplateExtension.HtmlEscape(@enum.Comment)}\n");
                sb.Append(" */\n");
            }
            sb.Append($"export const {JavascriptCommonTemplateExtension.FullName(@enum)} = Object.freeze({{\n");
            foreach (var item in @enum.Items)
            {
                if (!string.IsNullOrEmpty(item.Comment))
                {
                    sb.Append("    /**\n");
                    sb.Append($"     * {TypeTemplateExtension.EscapeComment(item.Comment)}\n");
                    sb.Append("     */\n");
                }
                sb.Append($"    {item.Name}: {item.IntValue},\n");
            }
            sb.Append("});\n\n");
        }

        // Beans
        foreach (var bean in ctx.ExportBeans)
        {
            sb.Append('\n');
            if (!string.IsNullOrEmpty(bean.Comment))
            {
                sb.Append("/**\n");
                sb.Append($" * {TypeTemplateExtension.EscapeComment(bean.Comment)}\n");
                sb.Append(" */\n");
            }
            string extendsClause = bean.ParentDefType != null ? $" extends {JavascriptCommonTemplateExtension.FullName(bean.ParentDefType)}" : string.Empty;
            sb.Append($"export class {JavascriptCommonTemplateExtension.FullName(bean)}{extendsClause} {{\n");
            if (bean.IsAbstractType)
            {
                sb.Append($"    static constructorFrom({ctorArg}) {{\n");
                if (IsBinMode)
                {
                    sb.Append("        switch (_buf_.readInt()) {\n");
                    foreach (var child in bean.HierarchyNotAbstractChildren)
                    {
                        sb.Append($"            case {child.Id}: return new {JavascriptCommonTemplateExtension.FullName(child)}(_buf_);\n");
                    }
                }
                else
                {
                    sb.Append("        switch (_json_[\"$type\"]) {\n");
                    foreach (var child in bean.HierarchyNotAbstractChildren)
                    {
                        sb.Append($"            case '{TypeTemplateExtension.ImplDataType(child, bean)}': return new {JavascriptCommonTemplateExtension.FullName(child)}(_json_);\n");
                    }
                }
                sb.Append("            default: throw new Error();\n");
                sb.Append("        }\n");
                sb.Append("    }\n");
            }

            sb.Append($"\n    constructor({ctorArg}) {{\n");
            if (bean.ParentDefType != null)
            {
                sb.Append($"        super({ctorArg});\n");
            }
            foreach (var field in bean.ExportFields)
            {
                if (!IsBinMode && !field.CType.IsNullable)
                {
                    sb.Append($"        if (_json_.{field.Name} === undefined) {{ throw new Error() }};\n");
                }
                string srcExpr = IsBinMode ? "_buf_" : $"_json_.{field.Name}";
                sb.Append($"        {DeserializeExpr($"this.{CodeStyle.FormatField(field.Name)}", srcExpr, field.CType)};\n");
            }
            sb.Append("    }\n\n");

            sb.Append("    resolve(tables) {\n");
            if (bean.ParentDefType != null)
            {
                sb.Append("        super.resolve(tables);\n");
            }
            foreach (var field in bean.ExportFields)
            {
                string resolveLine = GenerateResolveFieldRef(field);
                if (!string.IsNullOrEmpty(resolveLine))
                {
                    sb.Append($"        {resolveLine}\n");
                }
            }
            sb.Append("    }\n");
            sb.Append("}\n\n");
        }

        // Tables
        foreach (var table in ctx.ExportTables)
        {
            TType valueType = table.ValueTType;
            sb.Append('\n');
            if (!string.IsNullOrEmpty(table.Comment))
            {
                sb.Append("/**\n");
                sb.Append($" * {TypeTemplateExtension.EscapeComment(table.Comment)}\n");
                sb.Append(" */\n");
            }
            sb.Append($"export class {JavascriptCommonTemplateExtension.FullName(table)} {{\n");
            if (table.IsMapTable)
            {
                sb.Append($"\n    constructor({ctorArg}) {{\n");
                sb.Append("        this._dataMap = new Map();\n");
                sb.Append("        this._dataList = [];\n");
                if (IsBinMode)
                {
                    sb.Append("        for(let n = _buf_.readInt(); n > 0; n--) {\n");
                    sb.Append("            let _v;\n");
                    sb.Append($"            {DeserializeExpr("_v", "_buf_", valueType)};\n");
                }
                else
                {
                    sb.Append("        for(var _json2_ of _json_) {\n");
                    sb.Append("            let _v;\n");
                    sb.Append($"            {DeserializeExpr("_v", "_json2_", valueType)};\n");
                }
                sb.Append("            this._dataList.push(_v);\n");
                sb.Append($"            this._dataMap.set(_v.{CodeStyle.FormatField(table.IndexField.Name)}, _v);\n");
                sb.Append("        }\n");
                sb.Append("    }\n\n");
                sb.Append("    getDataMap() { return this._dataMap; }\n");
                sb.Append("    getDataList() { return this._dataList; }\n\n");
                sb.Append("    get(key) { return this._dataMap.get(key); }\n\n");
                sb.Append("    resolve(tables) {\n");
                sb.Append("        for(let  data of this._dataList) {\n");
                sb.Append("            data.resolve(tables);\n");
                sb.Append("        }\n");
                sb.Append("    }\n");
            }
            else if (table.IsListTable)
            {
                sb.Append($"\n    constructor({ctorArg}) {{\n");
                sb.Append("        this._dataList = [];\n");
                if (IsBinMode)
                {
                    sb.Append("        for(let n = _buf_.readInt(); n > 0; n--) {\n");
                    sb.Append("            let _v;\n");
                    sb.Append($"            {DeserializeExpr("_v", "_buf_", valueType)};\n");
                }
                else
                {
                    sb.Append("        for(var _json2_ of _json_) {\n");
                    sb.Append("            let _v;\n");
                    sb.Append($"            {DeserializeExpr("_v", "_json2_", valueType)};\n");
                }
                sb.Append("            this._dataList.push(_v);\n");
                sb.Append("        }\n");
                sb.Append("    }\n\n");
                sb.Append("    getDataList() { return this._dataList }\n\n");
                sb.Append("    get(index) { return this._dataList[index] }\n\n");
                sb.Append("    resolve(tables) {\n");
                sb.Append("        for(let  data of this._dataList) {\n");
                sb.Append("            data.resolve(tables);\n");
                sb.Append("        }\n");
                sb.Append("    }\n");
            }
            else
            {
                sb.Append($"\n    constructor({ctorArg}) {{\n");
                if (IsBinMode)
                {
                    sb.Append("        if (_buf_.readInt() != 1) throw new Error('table mode=one, but size != 1')\n");
                    sb.Append($"        {DeserializeExpr("this._data", "_buf_", valueType)}\n");
                }
                else
                {
                    sb.Append("        if (_json_.length != 1) throw new Error('table mode=one, but size != 1');\n");
                    sb.Append($"        {DeserializeExpr("this._data", "_json_[0]", valueType)};\n");
                }
                sb.Append("    }\n\n");
                sb.Append("    getData() { return this._data; }\n\n");
                foreach (var field in table.ValueTType.DefBean.HierarchyExportFields)
                {
                    if (!string.IsNullOrEmpty(field.Comment))
                    {
                        sb.Append("    /**\n");
                        sb.Append($"     * {TypeTemplateExtension.EscapeComment(field.Comment)}\n");
                        sb.Append("     */\n");
                    }
                    string fieldName = CodeStyle.FormatField(field.Name);
                    sb.Append($"    get  {fieldName}() {{ return this._data.{fieldName}; }}\n");
                    if (TypeTemplateExtension.CanGenerateRef(field))
                    {
                        sb.Append($"    get  {fieldName}_ref() {{ return this._data.{fieldName}_ref; }}\n");
                    }
                }
                sb.Append("\n    resolve(tables) {\n");
                sb.Append("        this._data.resolve(tables);\n");
                sb.Append("    }\n");
            }
            sb.Append("}\n\n");
        }

        // Manager
        sb.Append($"export class {ctx.Target.Manager} {{\n");
        foreach (var table in ctx.ExportTables)
        {
            if (!string.IsNullOrEmpty(table.Comment))
            {
                sb.Append("    /**\n");
                sb.Append($"     * {TypeTemplateExtension.EscapeComment(table.Comment)}\n");
                sb.Append("     */\n");
            }
            sb.Append($"    get {table.Name}() {{ return this._{table.Name};}}\n");
        }
        sb.Append("\n    constructor(loader) {\n");
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"        this._{table.Name} = new {JavascriptCommonTemplateExtension.FullName(table)}(loader('{table.OutputDataFile}'));\n");
        }
        sb.Append('\n');
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"        this._{table.Name}.resolve(this);\n");
        }
        sb.Append("    }\n");
        sb.Append("}\n");

        var writer = new CodeWriter();
        writer.Write(sb.ToString());
        return writer.ToResult(FileHeader);
    }
}
