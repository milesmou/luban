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
using Luban.Utils;
using System.Text;

namespace Luban.CSharp.CodeTarget;

[CodeTarget("cs-editor-json")]
public class CsharpEditorJsonCodeTarget : CsharpCodeTargetBase
{
    public override string Name => "cs-editor-json";

    public override void Handle(GenerationContext ctx, OutputFileManifest manifest)
    {
        var tasks = new List<Task<OutputFile>>();

        foreach (var bean in ctx.Assembly.TypeList.OfType<DefBean>())
        {
            tasks.Add(Task.Run(() =>
            {
                var writer = new CodeWriter();
                GenerateBean(ctx, bean, writer);
                return CreateOutputFile($"{GetFileNameWithoutExtByTypeName(bean.FullName)}.{FileSuffixName}", writer.ToResult(FileHeader));
            }));
        }

        foreach (var @enum in ctx.Assembly.TypeList.OfType<DefEnum>())
        {
            tasks.Add(Task.Run(() =>
            {
                var writer = new CodeWriter();
                GenerateEnum(ctx, @enum, writer);
                return CreateOutputFile($"{GetFileNameWithoutExtByTypeName(@enum.FullName)}.{FileSuffixName}", writer.ToResult(FileHeader));
            }));
        }

        Task.WaitAll(tasks.ToArray());
        foreach (var task in tasks)
        {
            manifest.AddFile(task.Result);
        }
    }

    public override void GenerateBean(GenerationContext ctx, DefBean bean, CodeWriter writer)
    {
        string topModule = ctx.Target.TopModule;
        string nsWithTopModule = TypeUtil.MakeFullName(topModule, bean.Namespace);

        var sb = new StringBuilder();
        sb.Append("using System.Collections.Generic;\n");
        sb.Append("using Luban.SimpleJSON;\n");
        sb.Append("using Luban;\n\n");
        AppendNamespaceBegin(sb, nsWithTopModule);

        if (!string.IsNullOrEmpty(bean.Comment))
        {
            sb.Append("/// <summary>\n");
            sb.Append($"/// {TypeTemplateExtension.EscapeComment(bean.Comment)}\n");
            sb.Append("/// </summary>\n");
        }

        string baseType = bean.ParentDefType != null ? bean.Parent : "Luban.EditorBeanBase";
        sb.Append($"public {CsharpTemplateExtension.ClassModifier(bean)} class {bean.Name} : {baseType}\n");
        sb.Append("{\n");
        sb.Append($"    public {bean.Name}()\n");
        sb.Append("    {\n");
        foreach (var field in bean.Fields)
        {
            if (CsharpEditorTemplateExtension.NeedInit(field.CType) && !field.CType.IsNullable)
            {
                sb.Append($"        {CodeStyle.FormatField(field.Name)} = {CsharpEditorTemplateExtension.InitValue(field.CType)};\n");
            }
        }
        sb.Append("    }\n\n");

        if (!bean.IsAbstractType)
        {
            sb.Append("    public override void LoadJson(JSONObject _json)\n");
            sb.Append("    {\n");
            foreach (var field in bean.HierarchyFields)
            {
                sb.Append("        {\n");
                sb.Append($"            var _fieldJson = _json[\"{field.Name}\"];\n");
                sb.Append("            if (_fieldJson != null)\n");
                sb.Append("            {\n");
                sb.Append($"                {CsharpEditorTemplateExtension.Deserialize("_fieldJson", CodeStyle.FormatField(field.Name), field.CType)}\n");
                sb.Append("            }\n");
                sb.Append("        }\n");
            }
            sb.Append("    }\n\n");

            sb.Append("    public override void SaveJson(JSONObject _json)\n");
            sb.Append("    {\n");
            foreach (var field in bean.HierarchyFields)
            {
                string fieldName = CodeStyle.FormatField(field.Name);
                if (field.CType.IsNullable)
                {
                    sb.Append($"        if ({fieldName} != null)\n");
                    sb.Append("        {\n");
                    sb.Append($"            {CsharpEditorTemplateExtension.Serialize("_json", field.Name, fieldName, field.CType)}\n");
                    sb.Append("        }\n");
                }
                else
                {
                    sb.Append("        {\n");
                    if (CsharpEditorTemplateExtension.IsRawNullable(field.CType))
                    {
                        sb.Append($"            if ({fieldName} == null) {{ throw new System.ArgumentNullException(); }}\n");
                    }
                    sb.Append($"            {CsharpEditorTemplateExtension.Serialize("_json", field.Name, fieldName, field.CType)}\n");
                    sb.Append("        }\n");
                }
            }
            sb.Append("    }\n\n");
        }

        sb.Append($"    public static {bean.Name} LoadJson{bean.Name}(JSONNode _json)\n");
        sb.Append("    {\n");
        if (bean.IsAbstractType)
        {
            sb.Append("        string type = _json[\"$type\"];\n");
            sb.Append($"        {bean.Name} obj;\n");
            sb.Append("        switch (type)\n");
            sb.Append("        {\n");
            foreach (var child in bean.HierarchyNotAbstractChildren)
            {
                if (child.Namespace == bean.Namespace && !string.IsNullOrEmpty(bean.Namespace))
                {
                    sb.Append($"            case \"{child.FullName}\":\n");
                }
                sb.Append($"            case \"{TypeTemplateExtension.ImplDataType(child, bean)}\": obj = new {child.FullName}(); break;\n");
            }
            sb.Append("            default: throw new SerializationException();\n");
            sb.Append("        }\n");
        }
        else
        {
            sb.Append($"        {bean.Name} obj = new {bean.FullName}();\n");
        }
        sb.Append("        obj.LoadJson((JSONObject)_json);\n");
        sb.Append("        return obj;\n");
        sb.Append("    }\n\n");

        sb.Append($"    public static void SaveJson{bean.Name}({bean.Name} _obj, JSONNode _json)\n");
        sb.Append("    {\n");
        if (bean.IsAbstractType)
        {
            sb.Append("        _json[\"$type\"] = _obj.GetType().Name;\n");
        }
        sb.Append("        _obj.SaveJson((JSONObject)_json);\n");
        sb.Append("    }\n\n");

        foreach (var field in bean.Fields)
        {
            if (!string.IsNullOrEmpty(field.Comment))
            {
                sb.Append("    /// <summary>\n");
                sb.Append($"    /// {TypeTemplateExtension.EscapeComment(field.Comment)}\n");
                sb.Append("    /// </summary>\n");
            }
            sb.Append($"    public {CsharpEditorTemplateExtension.DeclaringTypeName(field.CType)} {CodeStyle.FormatField(field.Name)};\n\n");
        }

        sb.Append("}\n");
        AppendNamespaceEnd(sb, nsWithTopModule);
        writer.Write(sb.ToString());
    }

    public override void GenerateEnum(GenerationContext ctx, DefEnum @enum, CodeWriter writer)
    {
        string topModule = ctx.Target.TopModule;
        string nsWithTopModule = TypeUtil.MakeFullName(topModule, @enum.Namespace);
        const string itemType = "Luban.EditorEnumItemInfo";

        var sb = new StringBuilder();
        AppendNamespaceBegin(sb, nsWithTopModule);
        if (!string.IsNullOrEmpty(@enum.Comment))
        {
            sb.Append("    /// <summary>\n");
            sb.Append($"    /// {TypeTemplateExtension.EscapeComment(@enum.Comment)}\n");
            sb.Append("    /// </summary>\n");
        }
        if (@enum.IsFlags)
        {
            sb.Append("    [System.Flags]\n");
        }
        sb.Append($"    public enum {@enum.Name}\n");
        sb.Append("    {\n");
        foreach (var item in @enum.Items)
        {
            if (!string.IsNullOrEmpty(item.Comment))
            {
                sb.Append("        /// <summary>\n");
                sb.Append($"        /// {TypeTemplateExtension.EscapeComment(item.CommentOrAlias)}\n");
                sb.Append("        /// </summary>\n");
            }
            sb.Append($"        {CodeStyle.FormatEnumItemName(item.Name)} = {item.Value},\n");
        }
        sb.Append("    }\n\n");

        sb.Append($"    public static class {@enum.Name}_Metadata\n");
        sb.Append("    {\n");
        foreach (var item in @enum.Items)
        {
            sb.Append($"        public static readonly {itemType} {item.Name} = new {itemType}(\"{item.Name}\", \"{item.Alias}\", {item.IntValue}, \"{item.Comment}\");\n");
        }
        sb.Append('\n');
        sb.Append($"        private static readonly System.Collections.Generic.List<{itemType}> __items = new System.Collections.Generic.List<{itemType}>\n");
        sb.Append("        {\n");
        foreach (var item in @enum.Items)
        {
            sb.Append($"            {item.Name},\n");
        }
        sb.Append("        };\n\n");
        sb.Append($"        public static System.Collections.Generic.List<{itemType}> GetItems() => __items;\n\n");
        sb.Append($"        public static {itemType} GetByName(string name)\n");
        sb.Append("        {\n");
        sb.Append("            return __items.Find(c => c.Name == name);\n");
        sb.Append("        }\n\n");
        sb.Append($"        public static {itemType} GetByNameOrAlias(string name)\n");
        sb.Append("        {\n");
        sb.Append("            return __items.Find(c => c.Name == name || c.Alias == name);\n");
        sb.Append("        }\n\n");
        sb.Append($"        public static {itemType} GetByValue(int value)\n");
        sb.Append("        {\n");
        sb.Append("            return __items.Find(c => c.Value == value);\n");
        sb.Append("        }\n");
        sb.Append("    }\n\n");

        AppendNamespaceEnd(sb, nsWithTopModule);
        writer.Write(sb.ToString());
    }
}
