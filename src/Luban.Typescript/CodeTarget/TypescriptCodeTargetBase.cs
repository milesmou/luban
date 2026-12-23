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
using Luban.TemplateExtensions;
using Luban.Types;
using Luban.Typescript.TemplateExtensions;
using System.Text;

namespace Luban.Typescript.CodeTarget;

public abstract class TypescriptCodeTargetBase : AllInOneCodeTargetBase
{
    public override string FileHeader => CommonFileHeaders.AUTO_GENERATE_C_LIKE;

    protected override string FileSuffixName => "ts";

    protected override ICodeStyle DefaultCodeStyle => CodeFormatManager.Ins.TypescriptDefaultCodeStyle;

    protected override string DefaultOutputFileName => "schema.ts";

    private static readonly HashSet<string> s_preservedKeyWords = new()
    {
        // typescript preserved key words
        // remove `type` because it's used frequently
        "abstract", "as", "any", "boolean", "break", "case", "catch", "class", "const", "continue", "debugger", "declare",
        "default", "delete", "do", "else", "enum", "export", "extends", "false", "finally", "for", "from", "function", "get",
        "if", "implements", "import", "in", "instanceof", "interface", "let", "module", "namespace", "new", "null", "number",
        "object", "package", "private", "protected", "public", "require", "return", "set", "static", "string", "super", "switch",
        "symbol", "this", "throw", "true", "try", /*"type",*/ "typeof", "undefined", "var", "void", "while", "with", "yield"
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

    private string TableParamDefList(DefTable table)
    {
        return string.Join(", ", table.IndexList.Select(idx => $"{CodeStyle.FormatField(idx.IndexField.Name)}: {TypescriptCommonTemplateExtension.DeclaringTypeName(idx.Type)}"));
    }

    private string TableIndexGetterName(IndexInfo idx)
    {
        return CodeStyle.FormatMethod($"get_by_{idx.IndexField.Name}");
    }

    protected override string GenerateSchema(GenerationContext ctx)
    {
        var sb = new StringBuilder(64 * 1024);
        string managerName = ctx.Target.Manager;
        string ctorArg = IsBinMode ? "_buf_: ByteBuf" : "_json_: any";

        if (IsBinMode)
        {
            sb.Append("\nimport ByteBuf from '../luban/ByteBuf'\n\n");
        }
        else
        {
            sb.Append('\n');
        }

        // Enums
        foreach (var @enum in ctx.ExportEnums)
        {
            sb.Append(TypescriptCommonTemplateExtension.NamespaceWithGraceBegin(@enum.Namespace)).Append(" \n");
            if (!string.IsNullOrEmpty(@enum.Comment))
            {
                sb.Append("/**\n");
                sb.Append($" * {TypeTemplateExtension.HtmlEscape(@enum.Comment)}\n");
                sb.Append(" */\n");
            }
            sb.Append($"export enum {@enum.Name} {{\n");
            foreach (var item in @enum.Items)
            {
                if (!string.IsNullOrEmpty(item.Comment))
                {
                    sb.Append("    /**\n");
                    sb.Append($"     * {TypeTemplateExtension.EscapeComment(item.Comment)}\n");
                    sb.Append("     */\n");
                }
                sb.Append($"    {item.Name} = {item.Value},\n");
            }
            sb.Append("}\n\n");
            sb.Append(TypescriptCommonTemplateExtension.NamespaceWithGraceEnd(@enum.Namespace)).Append(" \n");
        }

        // Beans
        foreach (var bean in ctx.ExportBeans)
        {
            sb.Append('\n');
            sb.Append(TypescriptCommonTemplateExtension.NamespaceWithGraceBegin(bean.Namespace)).Append('\n');
            if (!string.IsNullOrEmpty(bean.Comment))
            {
                sb.Append("/**\n");
                sb.Append($" * {TypeTemplateExtension.EscapeComment(bean.Comment)}\n");
                sb.Append(" */\n");
            }
            string abstractKw = bean.IsAbstractType ? "abstract " : string.Empty;
            string extendsClause = bean.ParentDefType != null ? $" extends {bean.ParentDefType.FullName}" : string.Empty;
            sb.Append($"export {abstractKw}class {bean.Name}{extendsClause} {{\n");

            if (bean.IsAbstractType)
            {
                sb.Append($"    static constructorFrom({ctorArg}): {bean.Name}{{\n");
                if (IsBinMode)
                {
                    sb.Append("        switch (_buf_.readInt()) {\n");
                    foreach (var child in bean.HierarchyNotAbstractChildren)
                    {
                        sb.Append($"            case {child.Id}: return new {child.FullName}(_buf_)\n");
                    }
                }
                else
                {
                    sb.Append("        switch (_json_[\"$type\"]) {\n");
                    foreach (var child in bean.HierarchyNotAbstractChildren)
                    {
                        sb.Append($"            case '{TypeTemplateExtension.ImplDataType(child, bean)}': return new {child.FullName}(_json_)\n");
                    }
                }
                sb.Append("            default: throw new Error()\n");
                sb.Append("        }\n");
                sb.Append("    }\n");
            }

            sb.Append($"\n    constructor({ctorArg}) {{\n");
            if (bean.ParentDefType != null)
            {
                sb.Append(IsBinMode ? "        super(_buf_)\n" : "        super(_json_)\n");
            }
            foreach (var field in bean.ExportFields)
            {
                string fieldName = CodeStyle.FormatField(field.Name);
                if (!IsBinMode && !field.CType.IsNullable)
                {
                    sb.Append($"        if (_json_.{field.Name} === undefined) {{ throw new Error() }}\n");
                }
                string srcExpr = IsBinMode ? "_buf_" : $"_json_.{field.Name}";
                sb.Append($"        {DeserializeExpr($"this.{fieldName}", srcExpr, field.CType)}\n");
                if (TypeTemplateExtension.HasIndex(field))
                {
                    var indexMapType = TypeTemplateExtension.GetIndexMapType(field);
                    string keyT = TypescriptCommonTemplateExtension.DeclaringTypeName(indexMapType.KeyType);
                    string valT = TypescriptCommonTemplateExtension.DeclaringTypeName(indexMapType.ValueType);
                    string indexFieldName = CodeStyle.FormatField(TypeTemplateExtension.GetIndexField(field).Name);
                    sb.Append($"        this.{fieldName}_Index = new Map<{keyT}, {valT}>()\n");
                    sb.Append($"        for (let _e of this.{fieldName}) {{\n");
                    sb.Append($"            this.{fieldName}_Index.set(_e.{indexFieldName}, _e)\n");
                    sb.Append("        }\n");
                }
            }
            sb.Append("    }\n\n");

            foreach (var field in bean.ExportFields)
            {
                if (!string.IsNullOrEmpty(field.Comment))
                {
                    sb.Append("    /**\n");
                    sb.Append($"     * {TypeTemplateExtension.EscapeComment(field.Comment)}\n");
                    sb.Append("     */\n");
                }
                string fieldName = CodeStyle.FormatField(field.Name);
                sb.Append($"    readonly {fieldName}: {TypescriptCommonTemplateExtension.DeclaringTypeName(field.CType)}\n");
                if (TypeTemplateExtension.CanGenerateRef(field))
                {
                    sb.Append($"    {GetRefName(field)}: {TypescriptCommonTemplateExtension.DeclaringTypeName(TypeTemplateExtension.GetRefType(field))} | undefined\n");
                }
                if (TypeTemplateExtension.HasIndex(field))
                {
                    var indexMapType = TypeTemplateExtension.GetIndexMapType(field);
                    string keyT = TypescriptCommonTemplateExtension.DeclaringTypeName(indexMapType.KeyType);
                    string valT = TypescriptCommonTemplateExtension.DeclaringTypeName(indexMapType.ValueType);
                    sb.Append($"    readonly {fieldName}_Index: Map<{keyT}, {valT}>\n");
                }
            }

            sb.Append($"\n    resolve(tables:{managerName}) {{\n");
            if (bean.ParentDefType != null)
            {
                sb.Append("        super.resolve(tables)\n");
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
            sb.Append(TypescriptCommonTemplateExtension.NamespaceWithGraceEnd(bean.Namespace)).Append("\n\n");
        }

        // ReadonlyMap helper
        if (ctx.ExportTables.Any(t => t.IsMapTable))
        {
            sb.Append("function _readonlyMap<K, V>(source: Map<K, V>): ReadonlyMap<K, V> {\n");
            sb.Append("    const view: ReadonlyMap<K, V> = {\n");
            sb.Append("        get size() { return source.size },\n");
            sb.Append("        get: key => source.get(key),\n");
            sb.Append("        has: key => source.has(key),\n");
            sb.Append("        keys: () => source.keys(),\n");
            sb.Append("        values: () => source.values(),\n");
            sb.Append("        entries: () => source.entries(),\n");
            sb.Append("        [Symbol.iterator]: () => source.entries(),\n");
            sb.Append("        forEach: (callback, thisArg) => source.forEach((row, key) => callback.call(thisArg, row, key, view)),\n");
            sb.Append("    }\n");
            sb.Append("    Object.freeze(view)\n");
            sb.Append("    return view\n");
            sb.Append("}\n");
        }

        // Tables
        foreach (var table in ctx.ExportTables)
        {
            TType keyType = table.KeyTType;
            TType valueType = table.ValueTType;
            string valueTypeName = TypescriptCommonTemplateExtension.DeclaringTypeName(valueType);
            string unionMapType = valueTypeName;
            for (int i = table.IndexList.Count - 1; i >= 0; i--)
            {
                unionMapType = $"Map<{TypescriptCommonTemplateExtension.DeclaringTypeName(table.IndexList[i].Type)}, {unionMapType}>";
            }

            sb.Append('\n');
            sb.Append(TypescriptCommonTemplateExtension.NamespaceWithGraceBegin(table.Namespace)).Append('\n');
            if (!string.IsNullOrEmpty(table.Comment))
            {
                sb.Append("/**\n");
                sb.Append($" * {TypeTemplateExtension.EscapeComment(table.Comment)}\n");
                sb.Append(" */\n");
            }
            sb.Append($"export class {table.Name} {{\n");

            if (table.IsMapTable)
            {
                string keyTypeName = TypescriptCommonTemplateExtension.DeclaringTypeName(keyType);
                sb.Append($"    private readonly _dataMap: ReadonlyMap<{keyTypeName}, {valueTypeName}>\n");
                sb.Append($"    private readonly _dataList: ReadonlyArray<{valueTypeName}>\n");
                sb.Append($"    constructor({ctorArg}) {{\n");
                sb.Append($"        const rowsByKey = new Map<{keyTypeName}, {valueTypeName}>()\n");
                sb.Append($"        const rows: {valueTypeName}[] = []\n");
                if (IsBinMode)
                {
                    sb.Append("        for(let n = _buf_.readInt(); n > 0; n--) {\n");
                    sb.Append($"            let _v: {valueTypeName}\n");
                    sb.Append($"            {DeserializeExpr("_v", "_buf_", valueType)}\n");
                }
                else
                {
                    sb.Append("        for(var _json2_ of _json_) {\n");
                    sb.Append($"            let _v: {valueTypeName}\n");
                    sb.Append($"            {DeserializeExpr("_v", "_json2_", valueType)}\n");
                }
                sb.Append("            rows.push(_v)\n");
                sb.Append($"            const _key = _v.{CodeStyle.FormatField(table.IndexField.Name)}\n");
                sb.Append("            rowsByKey.set(_key, _v)\n");
                sb.Append("        }\n");
                sb.Append("        this._dataList = Object.freeze(rows)\n");
                sb.Append("        this._dataMap = _readonlyMap(rowsByKey)\n");
                sb.Append("    }\n\n");
                sb.Append($"    getDataMap(): ReadonlyMap<{keyTypeName}, {valueTypeName}> {{ return this._dataMap; }}\n");
                sb.Append($"    getDataList(): ReadonlyArray<{valueTypeName}> {{ return this._dataList; }}\n\n");
                sb.Append($"    get(key: {keyTypeName}): {valueTypeName} | undefined {{ return this._dataMap.get(key); }}\n\n");
                sb.Append($"    resolve(tables:{managerName}) {{\n");
                sb.Append("        for(let  data of this._dataList)\n");
                sb.Append("        {\n");
                sb.Append("            data.resolve(tables)\n");
                sb.Append("        }\n");
                sb.Append("    }\n");
            }
            else if (table.IsListTable)
            {
                sb.Append($"    private readonly _dataList: ReadonlyArray<{valueTypeName}>\n");
                if (table.IsUnionIndex)
                {
                    sb.Append($"    private _dataMapUnion: {unionMapType}\n");
                }
                else if (table.IndexList.Count > 0)
                {
                    foreach (var idx in table.IndexList)
                    {
                        sb.Append($"    private _dataMap_{idx.IndexField.Name}: Map<{TypescriptCommonTemplateExtension.DeclaringTypeName(idx.Type)}, {valueTypeName}>\n");
                    }
                }
                sb.Append($"\n    constructor({ctorArg}) {{\n");
                sb.Append($"        const rows: {valueTypeName}[] = []\n");
                if (IsBinMode)
                {
                    sb.Append("        for(let n = _buf_.readInt(); n > 0; n--) {\n");
                    sb.Append($"            let _v: {valueTypeName}\n");
                    sb.Append($"            {DeserializeExpr("_v", "_buf_", valueType)}\n");
                }
                else
                {
                    sb.Append("        for(var _json2_ of _json_) {\n");
                    sb.Append($"            let _v: {valueTypeName}\n");
                    sb.Append($"            {DeserializeExpr("_v", "_json2_", valueType)}\n");
                }
                sb.Append("            rows.push(_v)\n");
                sb.Append("        }\n");
                sb.Append("        this._dataList = Object.freeze(rows)\n");
                if (table.IsUnionIndex)
                {
                    sb.Append("        this._dataMapUnion = new Map()\n");
                    sb.Append("        for (let _v of this._dataList) {\n");
                    sb.Append("            let _m: any = this._dataMapUnion\n");
                    for (int i = 0; i < table.IndexList.Count; i++)
                    {
                        var idx = table.IndexList[i];
                        sb.Append($"            var _k{i} = _v.{CodeStyle.FormatField(idx.IndexField.Name)}\n");
                        if (i < table.IndexList.Count - 1)
                        {
                            sb.Append($"            var _sub{i} = _m.get(_k{i}); if (_sub{i} === undefined) {{ _sub{i} = new Map(); _m.set(_k{i}, _sub{i}); }} _m = _sub{i}\n");
                        }
                        else
                        {
                            sb.Append($"            _m.set(_k{i}, _v)\n");
                        }
                    }
                    sb.Append("        }\n");
                }
                else if (table.IndexList.Count > 0)
                {
                    foreach (var idx in table.IndexList)
                    {
                        sb.Append($"        this._dataMap_{idx.IndexField.Name} = new Map<{TypescriptCommonTemplateExtension.DeclaringTypeName(idx.Type)}, {valueTypeName}>()\n");
                    }
                    sb.Append("        for (let _v of this._dataList) {\n");
                    foreach (var idx in table.IndexList)
                    {
                        sb.Append($"            this._dataMap_{idx.IndexField.Name}.set(_v.{CodeStyle.FormatField(idx.IndexField.Name)}, _v)\n");
                    }
                    sb.Append("        }\n");
                }
                sb.Append("    }\n\n");
                sb.Append($"    getDataList(): ReadonlyArray<{valueTypeName}> {{ return this._dataList }}\n\n");
                if (table.IsUnionIndex)
                {
                    sb.Append($"    get({TableParamDefList(table)}): {valueTypeName} | undefined {{\n");
                    sb.Append("        let _m: any = this._dataMapUnion\n");
                    for (int i = 0; i < table.IndexList.Count; i++)
                    {
                        string paramName = CodeStyle.FormatField(table.IndexList[i].IndexField.Name);
                        if (i == table.IndexList.Count - 1)
                        {
                            sb.Append($"        return _m.get({paramName})\n");
                        }
                        else
                        {
                            sb.Append($"        _m = _m.get({paramName})\n");
                            sb.Append("        if (_m === undefined) { return undefined }\n");
                        }
                    }
                    sb.Append("    }\n");
                }
                else if (table.IndexList.Count > 0)
                {
                    foreach (var idx in table.IndexList)
                    {
                        sb.Append($"    {TableIndexGetterName(idx)}(key: {TypescriptCommonTemplateExtension.DeclaringTypeName(idx.Type)}): {valueTypeName} | undefined {{ return this._dataMap_{idx.IndexField.Name}.get(key) }}\n");
                    }
                }
                sb.Append($"\n    resolve(tables:{managerName}) {{\n");
                sb.Append("        for(let  data of this._dataList)\n");
                sb.Append("        {\n");
                sb.Append("            data.resolve(tables)\n");
                sb.Append("        }\n");
                sb.Append("    }\n");
            }
            else
            {
                sb.Append($"\n    private _data: {valueTypeName}\n");
                sb.Append($"    constructor({ctorArg}) {{\n");
                if (IsBinMode)
                {
                    sb.Append("        if (_buf_.readInt() != 1) throw new Error('table mode=one, but size != 1')\n");
                    sb.Append($"        {DeserializeExpr("this._data", "_buf_", valueType)}\n");
                }
                else
                {
                    sb.Append("        if (_json_.length != 1) throw new Error('table mode=one, but size != 1')\n");
                    sb.Append($"        {DeserializeExpr("this._data", "_json_[0]", valueType)}\n");
                }
                sb.Append("    }\n\n");
                sb.Append($"    getData(): {valueTypeName} {{ return this._data; }}\n\n");
                foreach (var field in table.ValueTType.DefBean.HierarchyExportFields)
                {
                    if (!string.IsNullOrEmpty(field.Comment))
                    {
                        sb.Append("    /**\n");
                        sb.Append($"     * {TypeTemplateExtension.EscapeComment(field.Comment)}\n");
                        sb.Append("     */\n");
                    }
                    string fieldName = CodeStyle.FormatField(field.Name);
                    sb.Append($"    get  {fieldName}(): {TypescriptCommonTemplateExtension.DeclaringTypeName(field.CType)} {{ return this._data.{fieldName}; }}\n");
                    if (TypeTemplateExtension.CanGenerateRef(field))
                    {
                        sb.Append($"    get  {fieldName}_ref(): {TypescriptCommonTemplateExtension.DeclaringTypeName(TypeTemplateExtension.GetRefType(field))} | undefined {{ return this._data.{fieldName}_ref; }}\n");
                    }
                }
                sb.Append($"\n    resolve(tables:{managerName}) {{\n");
                sb.Append("        this._data.resolve(tables)\n");
                sb.Append("    }\n");
            }

            sb.Append("}\n");
            sb.Append(TypescriptCommonTemplateExtension.NamespaceWithGraceEnd(table.Namespace)).Append("\n\n");
        }

        // Manager
        string loaderTypeName = IsBinMode ? "ByteBufLoader" : "JsonLoader";
        sb.Append('\n');
        sb.Append(IsBinMode
            ? "type ByteBufLoader = (file: string) => ByteBuf\n\n"
            : "type JsonLoader = (file: string) => any\n\n");
        sb.Append($"export class {managerName} {{\n");
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"    private _{table.Name}: {table.FullName}\n");
            if (!string.IsNullOrEmpty(table.Comment))
            {
                sb.Append("    /**\n");
                sb.Append($"     * {TypeTemplateExtension.EscapeComment(table.Comment)}\n");
                sb.Append("     */\n");
            }
            sb.Append($"    get {table.Name}(): {table.FullName}  {{ return this._{table.Name};}}\n");
        }
        if (IsBinMode)
        {
            sb.Append("\n    static getTableNames(): string[] {\n");
            sb.Append("        let names: string[] = [];\n");
            foreach (var table in ctx.ExportTables)
            {
                sb.Append($"        names.push('{table.OutputDataFile}');\n");
            }
            sb.Append("        return names;\n");
            sb.Append("    }\n");
        }
        sb.Append($"\n    constructor(loader: {loaderTypeName}) {{\n");
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"        this._{table.Name} = new {table.FullName}(loader('{table.OutputDataFile}'))\n");
        }
        sb.Append('\n');
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"        this._{table.Name}.resolve(this)\n");
        }
        sb.Append("    }\n");
        sb.Append("}\n");

        var writer = new CodeWriter();
        writer.Write(sb.ToString());
        return writer.ToResult(FileHeader);
    }
}
