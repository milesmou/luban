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
using Luban.Gdscript.TemplateExtensions;
using Luban.TemplateExtensions;
using Luban.Utils;
using System.Text;

namespace Luban.Gdscript.CodeTarget;

public class GdscriptJsonCodeTarget : GdscriptCodeTargetBase
{
    public override string Name => "gdscript-json";

    protected override string GenerateSchema(GenerationContext ctx)
    {
        var sb = new StringBuilder(64 * 1024);
        sb.Append("@tool\n");
        sb.Append("class_name Schema\n");
        sb.Append("extends RefCounted\n\n");

        // Enums
        foreach (var @enum in ctx.ExportEnums)
        {
            if (!string.IsNullOrEmpty(@enum.Comment))
            {
                sb.Append($"## {TypeTemplateExtension.HtmlEscape(@enum.Comment)}\n");
            }
            sb.Append($"enum {GdscriptCommonTemplateExtension.FullName(@enum)}\n");
            sb.Append("{\n");
            foreach (var item in @enum.Items)
            {
                if (!string.IsNullOrEmpty(item.CommentOrAlias))
                {
                    sb.Append($"    ## {TypeTemplateExtension.HtmlEscape(item.CommentOrAlias)}\n");
                }
                sb.Append($"    {item.Name} = {item.Value},\n");
            }
            sb.Append("}\n\n\n");
        }

        // Beans
        foreach (var bean in ctx.ExportBeans)
        {
            string name = GdscriptCommonTemplateExtension.FullName(bean);
            if (!string.IsNullOrEmpty(bean.Comment))
            {
                sb.Append($"## {TypeTemplateExtension.HtmlEscape(bean.Comment)}\n");
            }
            string extendsClause = bean.ParentDefType != null ? $" extends {GdscriptCommonTemplateExtension.FullName(bean.ParentDefType)}" : string.Empty;
            sb.Append($"class {name}{extendsClause}:\n");
            foreach (var field in bean.ExportFields)
            {
                if (!string.IsNullOrEmpty(field.Comment))
                {
                    sb.Append($"    ## {TypeTemplateExtension.HtmlEscape(field.Comment)}\n");
                }
                sb.Append($"    var {CodeStyle.FormatField(field.Name)}: {GdscriptCommonTemplateExtension.DeclaringTypeName(field.CType)}\n");
            }

            if (!bean.IsAbstractType && !bean.IsValueType)
            {
                sb.Append('\n');
                sb.Append($"    var __type_id__ = {bean.Id};\n");
                sb.Append("    func get_type_id() : return __type_id__;\n");
                sb.Append('\n');
            }

            if (bean.IsAbstractType)
            {
                sb.Append("    static func fromJson(_json_):\n");
                sb.Append("        var type = _json_['$type']\n");
                sb.Append("        match type:\n");
                foreach (var child in bean.HierarchyNotAbstractChildren)
                {
                    sb.Append($"            \"{TypeTemplateExtension.ImplDataType(child, bean)}\": return {GdscriptCommonTemplateExtension.FullName(child)}.new(_json_)\n");
                }
                sb.Append("            _: assert(false)\n\n");
            }

            sb.Append("    func _init(_json_) -> void:\n");
            if (bean.ParentDefType != null)
            {
                sb.Append("        super(_json_)\n");
            }
            foreach (var field in bean.ExportFields)
            {
                string fieldName = CodeStyle.FormatField(field.Name);
                sb.Append($"        {GdscriptJsonTemplateExtension.DeserializeField($"self.{fieldName}", "_json_", field.Name, field.CType)}\n");
            }
            if (bean.ExportFields.Count == 0)
            {
                sb.Append("        pass\n");
            }
            sb.Append("\n\n");
        }

        // Tables
        foreach (var table in ctx.ExportTables)
        {
            var valueType = table.ValueTType;
            string valueTypeName = GdscriptCommonTemplateExtension.DeclaringTypeName(valueType);
            if (!string.IsNullOrEmpty(table.Comment))
            {
                sb.Append($"## {TypeTemplateExtension.HtmlEscape(table.Comment)}\n");
            }
            sb.Append($"class {GdscriptCommonTemplateExtension.FullName(table)}:\n");
            if (table.IsMapTable)
            {
                sb.Append($"    var _data_list: Array[{valueTypeName}]\n");
                sb.Append("    var _data_map: Dictionary\n\n");
                sb.Append("    func _init(_json_) -> void:\n");
                sb.Append("        for _json2_ in _json_:\n");
                sb.Append($"            var _v: {valueTypeName}\n");
                sb.Append($"            {GdscriptJsonTemplateExtension.Deserialize("_v", "_json2_", valueType)}\n");
                sb.Append("            self._data_list.append(_v)\n");
                sb.Append($"            self._data_map[_v.{CodeStyle.FormatField(table.IndexField.Name)}] = _v\n\n");
                sb.Append($"    func get_data_list() -> Array[{valueTypeName}]:\n");
                sb.Append("        return self._data_list\n\n");
                sb.Append("    func get_data_map() -> Dictionary:\n");
                sb.Append("        return self._data_map\n\n");
                sb.Append($"    func get_item(key) -> {valueTypeName}:\n");
                sb.Append("        return self._data_map.get(key)\n\n");
            }
            else if (table.MultiKey)
            {
                sb.Append($"    var _data_list: Array[{valueTypeName}]\n");
                foreach (var index in table.IndexList)
                {
                    sb.Append($"    var _{index.IndexField.Name}_data_map: Dictionary\n");
                }
                sb.Append("\n    func _init(_json_) -> void:\n");
                foreach (var index in table.IndexList)
                {
                    sb.Append($"        self._{index.IndexField.Name}_data_map = {{}}\n");
                }
                sb.Append("\n        for _json2_ in _json_:\n");
                sb.Append($"            var _v: {valueTypeName}\n");
                sb.Append($"            {GdscriptJsonTemplateExtension.Deserialize("_v", "_json2_", valueType)}\n");
                sb.Append("            self._data_list.append(_v)\n");
                foreach (var index in table.IndexList)
                {
                    sb.Append($"            self._{index.IndexField.Name}_data_map[_v.{index.IndexField.Name}] = _v\n");
                }
                sb.Append($"\n    func get_data_list() -> Array[{valueTypeName}]:\n");
                sb.Append("        return self._data_list\n\n");
                foreach (var index in table.IndexList)
                {
                    sb.Append($"    func get_{index.IndexField.Name}_data_map() -> Dictionary:\n");
                    sb.Append($"        return self._{index.IndexField.Name}_data_map\n");
                }
                sb.Append('\n');
                foreach (var index in table.IndexList)
                {
                    sb.Append($"    func get_item_by_{index.IndexField.Name}({index.IndexField.Name}) -> {valueTypeName}:\n");
                    sb.Append($"        return self._{index.IndexField.Name}_data_map.get({index.IndexField.Name})\n\n");
                }
            }
            else if (table.IsListTable)
            {
                sb.Append($"    var _data_list: Array[{valueTypeName}]\n\n");
                sb.Append("    func _init(_json_) -> void:\n");
                sb.Append("        for _json2_ in _json_:\n");
                sb.Append($"            var _v: {valueTypeName}\n");
                sb.Append($"            {GdscriptJsonTemplateExtension.Deserialize("_v", "_json2_", valueType)}\n");
                sb.Append("            self._data_list.append(_v)\n\n");
                sb.Append($"    func get_data_list() -> Array[{valueTypeName}]:\n");
                sb.Append("        return self._data_list\n\n");
                sb.Append($"    func get_item(index) -> {valueTypeName}:\n");
                sb.Append("        return self._data_list[index]\n");
            }
            else
            {
                sb.Append($"    var _data:{valueTypeName}\n\n");
                sb.Append("    func _init(_json_) -> void:\n");
                sb.Append("        assert(len(_json_) == 1, \"table mode = one, but size != 1\")\n");
                sb.Append($"        {GdscriptJsonTemplateExtension.Deserialize("self._data", "_json_[0]", valueType)}\n\n");
                sb.Append($"    func get_data() -> {valueTypeName}:\n");
                sb.Append("        return self._data\n\n");
                foreach (var field in table.ValueTType.DefBean.HierarchyExportFields)
                {
                    string fieldName = CodeStyle.FormatField(field.Name);
                    if (!string.IsNullOrEmpty(field.Comment))
                    {
                        sb.Append($"    ## {TypeTemplateExtension.EscapeComment(field.Comment)}\n");
                    }
                    sb.Append($"    var {fieldName}: {GdscriptCommonTemplateExtension.DeclaringTypeName(field.CType)}:\n");
                    sb.Append($"        get: return self._data.{fieldName}\n\n");
                }
            }
            sb.Append('\n');
        }

        // Manager
        string fullManagerName = TypeUtil.MakeFullName(ctx.Target.TopModule, ctx.Target.Manager);
        sb.Append($"class {GdscriptCommonTemplateExtension.StrFullName(fullManagerName)}:\n");
        if (ctx.DataVersion != null)
        {
            sb.Append($"    const DATA_VERSION = \"{ctx.DataVersion}\"\n");
            sb.Append("    static func check_version(version: String) -> bool:\n        return version == DATA_VERSION\n");
        }
        sb.Append("    var _loader: Callable\n    var _cache: Dictionary = {}\n");
        foreach (var table in ctx.ExportTables)
        {
            if (!string.IsNullOrEmpty(table.Comment))
            {
                sb.Append($"    ## {TypeTemplateExtension.HtmlEscape(table.Comment)}\n");
            }
            sb.Append($"    var {GdscriptCommonTemplateExtension.ToFieldName(table.Name)}: {GdscriptCommonTemplateExtension.FullName(table)}:\n");
            sb.Append($"        get: return load_table(\"{table.Name}\")\n");
        }
        sb.Append("""

    func _init(loader: Callable, lazy: bool = false) -> void:
        _loader = loader
        if not lazy:
            load_all()

    func is_loaded(table_name: String) -> bool:
        return _cache.has(table_name)

    func load_table(table_name: String):
        if _cache.has(table_name):
            return _cache[table_name]
        match table_name:

""");
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"            \"{table.Name}\":\n                _cache[table_name] = {GdscriptCommonTemplateExtension.FullName(table)}.new(_loader.call(\"{table.OutputDataFile}\"))\n");
        }
        sb.Append("""
            _:
                push_error("Unknown table: " + table_name)
                return null
        return _cache[table_name]

    func unload(table_name: String) -> bool:
        return _cache.erase(table_name)

    func unload_all() -> void:
        _cache.clear()

    func load_all() -> void:

""");
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"        load_table(\"{table.Name}\")\n");
        }
        if (ctx.ExportTables.Count == 0) sb.Append("        pass\n");

        var writer = new CodeWriter();
        writer.Write(sb.ToString());
        return writer.ToResult(FileHeader);
    }
}
