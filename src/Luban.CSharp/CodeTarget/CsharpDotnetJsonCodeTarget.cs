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
using Luban.CSharp.TemplateExtensions;
using Luban.Defs;
using Luban.TemplateExtensions;
using Luban.Types;
using System.Text;

namespace Luban.CSharp.CodeTarget;

[CodeTarget("cs-dotnet-json")]
public class CsharpDotnetJsonCodeTarget : CsharpCodeTargetBase
{
    public override string Name => "cs-dotnet-json";

    protected override string[] BeanUsings => ["using Luban;", "using System.Text.Json;"];
    protected override string[] TableUsings => ["using Luban;", "using System.Text.Json;"];
    protected override string[] TablesUsings => ["using Luban;", "using System.Text.Json;"];
    protected override string BeanCtorArgType => "JsonElement";
    protected override string TableCtorArgType => "JsonElement";
    protected override string LoaderArgType => "JsonElement";

    protected override string FormatBeanFieldDeserialize(string fieldName, DefField field)
    {
        return CsharpDotNetJsonTemplateExtension.DeserializeField(fieldName, "_buf", field.Name, field.CType);
    }

    protected override void WriteBeanAbstractSwitch(StringBuilder sb, DefBean bean)
    {
        sb.Append("        switch (_buf.GetProperty(\"$type\").GetString())\n");
        sb.Append("        {\n");
        foreach (var child in bean.HierarchyNotAbstractChildren)
        {
            sb.Append($"            case \"{TypeTemplateExtension.ImplDataType(child, bean)}\": return new {child.FullName}(_buf);\n");
        }
        sb.Append("            default: throw new SerializationException();\n");
        sb.Append("        }\n");
    }

    protected override void WriteTableMapCtorBody(StringBuilder sb, DefTable table, TType keyType, TType valueType)
    {
        string keyTypeName = CsharpTemplateExtension.DeclaringTypeName(keyType);
        string valueTypeName = CsharpTemplateExtension.DeclaringTypeName(valueType);
        sb.Append("        int count = _buf.GetArrayLength();\n");
        sb.Append($"        _dataMap = new System.Collections.Generic.Dictionary<{keyTypeName}, {valueTypeName}>(count);\n");
        sb.Append($"        _dataList = new System.Collections.Generic.List<{valueTypeName}>(count);\n");
        sb.Append("        foreach(JsonElement _ele in _buf.EnumerateArray())\n");
        sb.Append("        {\n");
        sb.Append($"            {valueTypeName} _v;\n");
        sb.Append($"            {CsharpDotNetJsonTemplateExtension.Deserialize("_v", "_ele", valueType)}\n");
        sb.Append("            _dataList.Add(_v);\n");
        sb.Append($"            _dataMap.Add(_v.{CodeStyle.FormatProperty(table.IndexField.Name)}, _v);\n");
        sb.Append("        }\n");
    }

    protected override void WriteTableListCtorBody(StringBuilder sb, DefTable table, TType valueType)
    {
        string valueTypeName = CsharpTemplateExtension.DeclaringTypeName(valueType);
        sb.Append("        int count = _buf.GetArrayLength();\n");
        sb.Append($"        _dataList = new System.Collections.Generic.List<{valueTypeName}>(count);\n");
        sb.Append("        foreach(JsonElement _ele in _buf.EnumerateArray())\n");
        sb.Append("        {\n");
        sb.Append($"            {valueTypeName} _v;\n");
        sb.Append($"            {CsharpDotNetJsonTemplateExtension.Deserialize("_v", "_ele", valueType)}\n");
        sb.Append("            _dataList.Add(_v);\n");
        sb.Append("        }\n");
        if (table.IsUnionIndex)
        {
            sb.Append($"        _dataMapUnion = new {TableUnionMapTypeName(table, valueType)}();\n");
            sb.Append("        foreach(var _v in _dataList)\n");
            sb.Append("        {\n");
            sb.Append($"            _dataMapUnion.Add(({TableKeyList(table, "_v")}), _v);\n");
            sb.Append("        }\n");
        }
        else if (table.IndexList.Count > 0)
        {
            foreach (var idx in table.IndexList)
            {
                sb.Append($"        _dataMap_{idx.IndexField.Name} = new System.Collections.Generic.Dictionary<{CsharpTemplateExtension.DeclaringTypeName(idx.Type)}, {valueTypeName}>(count);\n");
            }
            sb.Append("        foreach(var _v in _dataList)\n");
            sb.Append("        {\n");
            foreach (var idx in table.IndexList)
            {
                sb.Append($"            _dataMap_{idx.IndexField.Name}.Add(_v.{CodeStyle.FormatProperty(idx.IndexField.Name)}, _v);\n");
            }
            sb.Append("        }\n");
        }
    }

    protected override void WriteTableOneCtorBody(StringBuilder sb, DefTable table, TType valueType)
    {
        sb.Append("        int n = _buf.GetArrayLength();\n");
        sb.Append("        if (n != 1) throw new SerializationException(\"table mode=one, but size != 1\");\n");
        sb.Append($"        {CsharpDotNetJsonTemplateExtension.Deserialize("_data", "_buf[0]", valueType)}\n");
    }
}
