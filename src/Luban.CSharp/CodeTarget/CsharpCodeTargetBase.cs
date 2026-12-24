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
using Luban.CSharp.TemplateExtensions;
using Luban.Defs;
using Luban.TemplateExtensions;
using Luban.Types;
using System.Text;

namespace Luban.CSharp.CodeTarget;

public abstract class CsharpCodeTargetBase : CodeTargetBase
{
    public override string FileHeader => CommonFileHeaders.AUTO_GENERATE_C_LIKE;

    protected override string FileSuffixName => "cs";

    protected override ICodeStyle DefaultCodeStyle => CodeFormatManager.Ins.CsharpDefaultCodeStyle;

    private static readonly HashSet<string> s_preservedKeyWords = new()
    {
        "abstract", "as", "base", "bool", "break", "byte", "case", "catch", "char", "checked", "class", "const", "continue", "decimal", "default", "delegate",
        "do", "double", "else", "enum", "event", "explicit", "extern", "false", "finally", "fixed", "float", "for", "foreach", "goto", "if", "implicit", "in",
        "int", "interface", "internal", "is", "lock", "long", "namespace", "new", "null", "object", "operator", "out", "override", "params", "private", "protected",
        "public", "readonly", "ref", "return", "sbyte", "sealed", "short", "sizeof", "stackalloc", "static", "string", "struct", "switch", "this", "throw", "true",
        "try", "typeof", "uint", "ulong", "unchecked", "unsafe", "ushort", "using", "virtual", "void", "volatile", "while"
    };

    protected override IReadOnlySet<string> PreservedKeyWords => s_preservedKeyWords;

    protected override string GetFileNameWithoutExtByTypeName(string name)
    {
        return name.Replace('.', '/');
    }

    protected virtual string[] BeanUsings => ["using Luban;"];
    protected virtual string[] TableUsings => ["using Luban;"];
    protected virtual string[] TablesUsings => ["using Luban;"];
    protected virtual string BeanCtorArgType => "ByteBuf";
    protected virtual string TableCtorArgType => "ByteBuf";
    protected virtual string LoaderArgType => "ByteBuf";

    protected virtual void WriteBeanCtorPreamble(StringBuilder sb) { }
    protected virtual string FormatBeanFieldDeserialize(string fieldName, DefField field) => throw new NotSupportedException();
    protected virtual void WriteBeanAbstractSwitch(StringBuilder sb, DefBean bean) => throw new NotSupportedException();
    protected virtual void WriteTableMapCtorBody(StringBuilder sb, DefTable table, TType keyType, TType valueType) => throw new NotSupportedException();
    protected virtual void WriteTableListCtorBody(StringBuilder sb, DefTable table, TType valueType) => throw new NotSupportedException();
    protected virtual void WriteTableOneCtorBody(StringBuilder sb, DefTable table, TType valueType) => throw new NotSupportedException();

    protected string GetRefName(DefField field) => $"{CodeStyle.FormatProperty(field.Name)}_Ref";

    protected string GetIndexVarName(DefField field) => $"{CodeStyle.FormatProperty(field.Name)}_Index";

    protected string GenerateResolveFieldRef(DefField field)
    {
        string fieldName = CodeStyle.FormatProperty(field.Name);
        if (TypeTemplateExtension.CanGenerateRef(field))
        {
            DefTable refTable = TypeTemplateExtension.GetRefTable(field);
            string tableName = CodeStyle.FormatProperty(refTable.Name);
            if (field.IsNullable)
            {
                return $"{GetRefName(field)} = {fieldName}!= null ? tables.{tableName}.GetOrDefault({CsharpTemplateExtension.GetValueOfNullableType(field.CType, fieldName)}) : null;";
            }
            return $"{GetRefName(field)} = tables.{tableName}.GetOrDefault({fieldName});";
        }
        if (TypeTemplateExtension.CanGenerateCollectionRef(field))
        {
            DefTable collectionRefTable = TypeTemplateExtension.GetCollectionRefTable(field);
            string tableName = CodeStyle.FormatProperty(collectionRefTable.Name);
            string refName = GetRefName(field);
            if (field.CType.TypeName is "list" or "set")
            {
                return $"{refName} = new {CsharpTemplateExtension.DeclaringCollectionRefName(field.CType)}();\n"
                     + $"foreach (var _v in {fieldName}) {{ {refName}.Add(tables.{tableName}.GetOrDefault(_v)); }}\n";
            }
            if (field.CType.TypeName == "array")
            {
                return $"{refName} = new {CsharpTemplateExtension.DeclaringTypeName(collectionRefTable.ValueTType)}[{fieldName}.Length];\n"
                     + $"for (int _i = 0; _i < {fieldName}.Length; _i++) {{ {refName}[_i] = tables.{tableName}.GetOrDefault({fieldName}[_i]); }}\n";
            }
            if (field.CType.TypeName == "map")
            {
                return $"{refName} = new {CsharpTemplateExtension.DeclaringCollectionRefName(field.CType)}();\n"
                     + $"foreach (var kvp in {fieldName}) {{ {refName}.Add(kvp.Key, tables.{tableName}.GetOrDefault(kvp.Value)); }}\n";
            }
            return string.Empty;
        }
        if (TypeTemplateExtension.IsFieldBeanNeedResolveRef(field))
        {
            return $"{fieldName}?.ResolveRef(tables);";
        }
        if (TypeTemplateExtension.IsFieldArrayLikeNeedResolveRef(field))
        {
            return $"foreach (var _e in {fieldName}) {{ _e?.ResolveRef(tables); }}";
        }
        if (TypeTemplateExtension.IsFieldMapNeedResolveRef(field))
        {
            return $"foreach (var _e in {fieldName}.Values) {{ _e?.ResolveRef(tables); }}";
        }
        return string.Empty;
    }

    protected static string TableUnionMapTypeName(DefTable table, TType valueType)
    {
        var keyTypes = string.Join(", ", table.IndexList.Select(idx => CsharpTemplateExtension.DeclaringTypeName(idx.Type)));
        return $"System.Collections.Generic.Dictionary<({keyTypes}), {CsharpTemplateExtension.DeclaringTypeName(valueType)}>";
    }

    protected string TableKeyList(DefTable table, string varName)
    {
        return string.Join(", ", table.IndexList.Select(idx => $"{varName}.{CodeStyle.FormatProperty(idx.IndexField.Name)}"));
    }

    protected static string TableParamDefList(DefTable table)
    {
        return string.Join(", ", table.IndexList.Select(idx => $"{CsharpTemplateExtension.DeclaringTypeName(idx.Type)} {idx.IndexField.Name}"));
    }

    protected static string TableParamNameList(DefTable table)
    {
        return string.Join(", ", table.IndexList.Select(idx => idx.IndexField.Name));
    }

    protected static void AppendNamespaceBegin(StringBuilder sb, string ns)
    {
        if (!string.IsNullOrEmpty(ns))
        {
            sb.Append($"namespace {ns}\n{{\n");
        }
    }

    protected static void AppendNamespaceEnd(StringBuilder sb, string ns)
    {
        if (!string.IsNullOrEmpty(ns))
        {
            sb.Append("}\n");
        }
    }

    public override void GenerateEnum(GenerationContext ctx, DefEnum @enum, CodeWriter writer)
    {
        var sb = new StringBuilder();
        AppendNamespaceBegin(sb, @enum.NamespaceWithTopModule);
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
        AppendNamespaceEnd(sb, @enum.NamespaceWithTopModule);
        writer.Write(sb.ToString());
    }

    public override void GenerateTables(GenerationContext ctx, List<DefTable> tables, CodeWriter writer)
    {
        var sb = new StringBuilder();
        foreach (var u in TablesUsings)
        {
            sb.Append(u).Append('\n');
        }
        sb.Append('\n');
        AppendNamespaceBegin(sb, ctx.Target.TopModule);
        sb.Append($"public partial class {ctx.Target.Manager}\n");
        sb.Append("{\n");
        string versionParameter = ctx.DataVersion == null ? "" : ", string version";
        string versionArgument = ctx.DataVersion == null ? "" : ", version";
        string versionCheck = ctx.DataVersion == null ? "" : "if (version != DataVersion) throw new System.InvalidOperationException(\"Data version mismatch, expected \" + DataVersion);";
        if (ctx.DataVersion != null)
            sb.Append($"    public const string DataVersion = \"{ctx.DataVersion}\";\n");
        sb.Append($$"""
    private sealed class CacheEntry
    {
        public readonly object Table;
        public readonly System.Action<{{ctx.Target.Manager}}> Resolve;
        public readonly System.Collections.Generic.HashSet<string> Users = new System.Collections.Generic.HashSet<string>();

        public CacheEntry(object table, System.Action<{{ctx.Target.Manager}}> resolve)
        {
            Table = table;
            Resolve = resolve;
        }
    }

    private readonly System.Func<string, {{LoaderArgType}}> _loader;
    private readonly System.Collections.Generic.Dictionary<string, CacheEntry> _cache = new System.Collections.Generic.Dictionary<string, CacheEntry>();
    private readonly System.Collections.Generic.List<string> _pending = new System.Collections.Generic.List<string>();
    private string _owner;

    public {{ctx.Target.Manager}}(System.Func<string, {{LoaderArgType}}> loader{{versionParameter}}) : this(loader, false{{versionArgument}}) { }

    public {{ctx.Target.Manager}}(System.Func<string, {{LoaderArgType}}> loader, bool lazy{{versionParameter}})
    {
        {{versionCheck}}
        _loader = loader;
        if (!lazy) LoadAll();
    }

""");
        foreach (var table in tables)
        {
            string name = CodeStyle.FormatProperty(table.Name);
            if (!string.IsNullOrEmpty(table.Comment))
            {
                sb.Append($"    /// <summary>\n    /// {TypeTemplateExtension.EscapeComment(table.Comment)}\n    /// </summary>\n");
            }
            sb.Append($"    public {table.FullName} {name} => ({table.FullName})Load(nameof({name}));\n");
        }
        sb.Append("""

    private CacheEntry Create(string name)
    {
        switch (name)
        {

""");
        foreach (var table in tables)
        {
            sb.Append($$"""
            case nameof({{CodeStyle.FormatProperty(table.Name)}}):
            {
                var table = new {{table.FullName}}(_loader("{{table.OutputDataFile}}"));
                return new CacheEntry(table, table.ResolveRef);
            }

""");
        }
        sb.Append("""
            default: throw new System.ArgumentException("Unknown table: " + name, nameof(name));
        }
    }

    private CacheEntry Ensure(string name)
    {
        if (!_cache.TryGetValue(name, out var entry))
        {
            entry = Create(name);
            _cache.Add(name, entry);
            _pending.Add(name);
        }
        if (_owner != null) entry.Users.Add(_owner);
        return entry;
    }

    public bool IsLoaded(string name)
    {
        lock (_cache) return _cache.ContainsKey(name);
    }

    public object Load(string name)
    {
        lock (_cache)
        {
            if (_owner != null) return Ensure(name).Table;
            if (_cache.TryGetValue(name, out var entry)) return entry.Table;
            Populate(name);
            return _cache[name].Table;
        }
    }

    public void LoadAll()
    {
        lock (_cache) Populate(null);
    }

    private void Populate(string name)
    {
        try
        {
            if (name != null) Ensure(name);
            else
            {

""");
        foreach (var table in tables)
        {
            sb.Append($"                Ensure(nameof({CodeStyle.FormatProperty(table.Name)}));\n");
        }
        sb.Append("""
            }
            // Cache before resolving. References can append more tables or point back to existing ones.
            for (int i = 0; i < _pending.Count; ++i)
            {
                _owner = _pending[i];
                _cache[_owner].Resolve(this);
            }
        }
        catch
        {
            foreach (var key in _pending) _cache.Remove(key);
            foreach (var entry in _cache.Values) entry.Users.ExceptWith(_pending);
            throw;
        }
        finally
        {
            _owner = null;
            _pending.Clear();
        }
    }

    public bool Unload(string name)
    {
        lock (_cache)
        {
            if (!_cache.ContainsKey(name)) return false;
            var removed = new System.Collections.Generic.HashSet<string>();
            var queue = new System.Collections.Generic.Queue<string>();
            queue.Enqueue(name);
            while (queue.Count != 0)
            {
                string key = queue.Dequeue();
                if (!removed.Add(key)) continue;
                foreach (var user in _cache[key].Users) queue.Enqueue(user);
                _cache.Remove(key);
            }
            foreach (var entry in _cache.Values) entry.Users.ExceptWith(removed);
            return true;
        }
    }

    public void UnloadAll()
    {
        lock (_cache) _cache.Clear();
    }
}

""");
        AppendNamespaceEnd(sb, ctx.Target.TopModule);
        writer.Write(sb.ToString());
    }

    public override void GenerateBean(GenerationContext ctx, DefBean bean, CodeWriter writer)
    {
        var sb = new StringBuilder();
        foreach (var u in BeanUsings)
        {
            sb.Append(u).Append('\n');
        }
        sb.Append('\n');
        AppendNamespaceBegin(sb, bean.NamespaceWithTopModule);
        if (!string.IsNullOrEmpty(bean.Comment))
        {
            sb.Append("/// <summary>\n");
            sb.Append($"/// {TypeTemplateExtension.EscapeComment(bean.Comment)}\n");
            sb.Append("/// </summary>\n");
        }

        if (bean.IsValueType)
        {
            sb.Append($"public partial struct {bean.Name}\n");
        }
        else
        {
            string baseType = bean.ParentDefType != null ? bean.Parent : "Luban.BeanBase";
            sb.Append($"public {CsharpTemplateExtension.ClassModifier(bean)} partial class {bean.Name} : {baseType}\n");
        }
        sb.Append("{\n");
        string baseCtor = bean.ParentDefType != null ? " : base(_buf) " : string.Empty;
        sb.Append($"    public {bean.Name}({BeanCtorArgType} _buf) {baseCtor}\n");
        sb.Append("    {\n");
        WriteBeanCtorPreamble(sb);
        foreach (var field in bean.ExportFields)
        {
            string fieldName = CodeStyle.FormatProperty(field.Name);
            sb.Append($"        {FormatBeanFieldDeserialize(fieldName, field)}\n");
            if (TypeTemplateExtension.CanGenerateRef(field))
            {
                sb.Append($"        {GetRefName(field)} = null;\n");
            }
            if (TypeTemplateExtension.HasIndex(field))
            {
                sb.Append($"        foreach(var _v in {fieldName})\n");
                sb.Append("        {\n");
                sb.Append($"            {GetIndexVarName(field)}.Add(_v.{CodeStyle.FormatProperty(TypeTemplateExtension.GetIndexField(field).Name)}, _v);\n");
                sb.Append("        }\n");
            }
        }
        sb.Append("    }\n\n");

        sb.Append($"    public static {bean.Name} Deserialize{bean.Name}({BeanCtorArgType} _buf)\n");
        sb.Append("    {\n");
        if (bean.IsAbstractType)
        {
            WriteBeanAbstractSwitch(sb, bean);
        }
        else
        {
            sb.Append($"        return new {bean.FullName}(_buf);\n");
        }
        sb.Append("    }\n\n");

        foreach (var field in bean.ExportFields)
        {
            if (!string.IsNullOrEmpty(field.Comment))
            {
                sb.Append("    /// <summary>\n");
                sb.Append($"    /// {TypeTemplateExtension.EscapeComment(field.Comment)}\n");
                sb.Append("    /// </summary>\n");
            }
            sb.Append($"    public readonly {CsharpTemplateExtension.DeclaringTypeName(field.CType)} {CodeStyle.FormatProperty(field.Name)};\n");
            if (TypeTemplateExtension.CanGenerateRef(field))
            {
                sb.Append($"    public {CsharpTemplateExtension.DeclaringTypeName(TypeTemplateExtension.GetRefType(field))} {GetRefName(field)};\n");
            }
            else if (TypeTemplateExtension.CanGenerateCollectionRef(field))
            {
                sb.Append($"    public {CsharpTemplateExtension.DeclaringCollectionRefName(field.CType)} {GetRefName(field)};\n");
            }
            if (TypeTemplateExtension.HasIndex(field))
            {
                var indexMapType = TypeTemplateExtension.GetIndexMapType(field);
                string mapTypeName = CsharpTemplateExtension.DeclaringTypeName(indexMapType);
                sb.Append($"    public readonly {mapTypeName} {GetIndexVarName(field)} = new {mapTypeName}();\n");
            }
        }
        sb.Append('\n');

        if (!bean.IsAbstractType && !bean.IsValueType)
        {
            sb.Append($"    public const int __ID__ = {bean.Id};\n");
            sb.Append("    public override int GetTypeId() => __ID__;\n");
        }
        sb.Append('\n');

        sb.Append($"    public {CsharpTemplateExtension.MethodModifier(bean)} void ResolveRef({ctx.Target.Manager} tables)\n");
        sb.Append("    {\n");
        if (bean.ParentDefType != null)
        {
            sb.Append("        base.ResolveRef(tables);\n");
        }
        foreach (var field in bean.ExportFields)
        {
            string line = GenerateResolveFieldRef(field);
            if (!string.IsNullOrEmpty(line))
            {
                sb.Append($"        {line}\n");
            }
        }
        sb.Append("    }\n\n");

        sb.Append("    public override string ToString()\n");
        sb.Append("    {\n");
        sb.Append("        return \"{ \"\n");
        foreach (var field in bean.HierarchyExportFields)
        {
            sb.Append($"        + \"{CodeStyle.FormatField(field.Name)}:\" + {CsharpTemplateExtension.ToPrettyString(CodeStyle.FormatProperty(field.Name), field.CType)} + \",\"\n");
        }
        sb.Append("        + \"}\";\n");
        sb.Append("    }\n");
        sb.Append("}\n");
        AppendNamespaceEnd(sb, bean.NamespaceWithTopModule);
        writer.Write(sb.ToString());
    }

    public override void GenerateTable(GenerationContext ctx, DefTable table, CodeWriter writer)
    {
        var sb = new StringBuilder();
        foreach (var u in TableUsings)
        {
            sb.Append(u).Append('\n');
        }
        sb.Append('\n');
        AppendNamespaceBegin(sb, table.NamespaceWithTopModule);
        if (!string.IsNullOrEmpty(table.Comment))
        {
            sb.Append("/// <summary>\n");
            sb.Append($"/// {TypeTemplateExtension.EscapeComment(table.Comment)}\n");
            sb.Append("/// </summary>\n");
        }
        sb.Append($"public partial class {table.Name}\n");
        sb.Append("{\n");

        TType keyType = table.KeyTType;
        TBean valueType = table.ValueTType;
        string valueTypeName = CsharpTemplateExtension.DeclaringTypeName(valueType);

        if (table.IsMapTable)
        {
            string keyTypeName = CsharpTemplateExtension.DeclaringTypeName(keyType);
            sb.Append($"    private readonly System.Collections.Generic.Dictionary<{keyTypeName}, {valueTypeName}> _dataMap;\n");
            sb.Append($"    private readonly System.Collections.Generic.List<{valueTypeName}> _dataList;\n\n");
            sb.Append($"    public {table.Name}({TableCtorArgType} _buf)\n");
            sb.Append("    {\n");
            WriteTableMapCtorBody(sb, table, keyType, valueType);
            sb.Append("    }\n\n");

            sb.Append($"    public System.Collections.Generic.IReadOnlyDictionary<{keyTypeName}, {valueTypeName}> DataMap => _dataMap;\n");
            sb.Append($"    public System.Collections.Generic.IReadOnlyList<{valueTypeName}> DataList => _dataList;\n\n");

            if (valueType.IsDynamic)
            {
                sb.Append($"    public T GetOrDefaultAs<T>({keyTypeName} key) where T : {valueTypeName} => _dataMap.TryGetValue(key, out var v) ? (T)v : default;\n");
                sb.Append($"    public T GetAs<T>({keyTypeName} key) where T : {valueTypeName} => (T)_dataMap[key];\n");
            }
            sb.Append($"    public {valueTypeName} GetOrDefault({keyTypeName} key) => _dataMap.TryGetValue(key, out var v) ? v : default;\n");
            sb.Append($"    public {valueTypeName} Get({keyTypeName} key) => _dataMap[key];\n");
            sb.Append($"    public {valueTypeName} this[{keyTypeName} key] => _dataMap[key];\n\n");

            sb.Append($"    public void ResolveRef({ctx.Target.Manager} tables)\n");
            sb.Append("    {\n");
            if (TypeTemplateExtension.IsBeanNeedResolveRef(table.ValueTType))
            {
                sb.Append("        foreach(var _v in _dataList)\n");
                sb.Append("        {\n");
                sb.Append("            _v.ResolveRef(tables);\n");
                sb.Append("        }\n");
            }
            sb.Append("    }\n");
        }
        else if (table.IsListTable)
        {
            sb.Append($"    private readonly System.Collections.Generic.List<{valueTypeName}> _dataList;\n\n");
            if (table.IsUnionIndex)
            {
                sb.Append($"    private {TableUnionMapTypeName(table, valueType)} _dataMapUnion;\n");
            }
            else if (table.IndexList.Count > 0)
            {
                foreach (var idx in table.IndexList)
                {
                    sb.Append($"    private System.Collections.Generic.Dictionary<{CsharpTemplateExtension.DeclaringTypeName(idx.Type)}, {valueTypeName}> _dataMap_{idx.IndexField.Name};\n");
                }
            }
            sb.Append('\n');

            sb.Append($"    public {table.Name}({TableCtorArgType} _buf)\n");
            sb.Append("    {\n");
            WriteTableListCtorBody(sb, table, valueType);
            sb.Append("    }\n\n");

            sb.Append($"    public System.Collections.Generic.IReadOnlyList<{valueTypeName}> DataList => _dataList;\n\n");

            if (table.IsUnionIndex)
            {
                sb.Append($"    public {valueTypeName} Get({TableParamDefList(table)}) => _dataMapUnion.TryGetValue(({TableParamNameList(table)}), out {valueTypeName} __v) ? __v : default;\n");
            }
            else if (table.IndexList.Count > 0)
            {
                foreach (var idx in table.IndexList)
                {
                    sb.Append($"    public {valueTypeName} GetBy{CodeStyle.FormatProperty(idx.IndexField.Name)}({CsharpTemplateExtension.DeclaringTypeName(idx.Type)} key) => _dataMap_{idx.IndexField.Name}.TryGetValue(key, out {valueTypeName} __v) ? __v : default;\n");
                }
            }
            sb.Append('\n');
            sb.Append($"    public void ResolveRef({ctx.Target.Manager} tables)\n");
            sb.Append("    {\n");
            if (TypeTemplateExtension.IsBeanNeedResolveRef(table.ValueTType))
            {
                sb.Append("        foreach(var _v in _dataList)\n");
                sb.Append("        {\n");
                sb.Append("            _v.ResolveRef(tables);\n");
                sb.Append("        }\n");
            }
            sb.Append("    }\n");
        }
        else
        {
            sb.Append($"    private readonly {valueTypeName} _data;\n\n");
            sb.Append($"    public {valueTypeName} Data => _data;\n\n");
            sb.Append($"    public {table.Name}({TableCtorArgType} _buf)\n");
            sb.Append("    {\n");
            WriteTableOneCtorBody(sb, table, valueType);
            sb.Append("    }\n\n");

            foreach (var field in table.ValueTType.DefBean.HierarchyExportFields)
            {
                if (!string.IsNullOrEmpty(field.Comment))
                {
                    sb.Append("    /// <summary>\n");
                    sb.Append($"    /// {TypeTemplateExtension.EscapeComment(field.Comment)}\n");
                    sb.Append("    /// </summary>\n");
                }
                string propName = CodeStyle.FormatProperty(field.Name);
                sb.Append($"    public {CsharpTemplateExtension.DeclaringTypeName(field.CType)} {propName} => _data.{propName};\n");
            }
            sb.Append('\n');
            sb.Append($"    public void ResolveRef({ctx.Target.Manager} tables)\n");
            sb.Append("    {\n");
            if (TypeTemplateExtension.IsBeanNeedResolveRef(table.ValueTType))
            {
                sb.Append("        _data.ResolveRef(tables);\n");
            }
            sb.Append("    }\n");
        }

        sb.Append("}\n\n");
        AppendNamespaceEnd(sb, table.NamespaceWithTopModule);
        writer.Write(sb.ToString());
    }
}
