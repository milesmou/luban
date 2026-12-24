using Luban.Types;

namespace Luban.Defs;

public interface ITableReferences
{
    IEnumerable<DefTable> References { get; }
}

public static class TableDependencies
{
    public static IEnumerable<DefTable> Dependencies(this DefTable table)
    {
        var seen = new HashSet<DefBean>();
        var result = new HashSet<DefTable>();
        void Visit(TType type)
        {
            foreach (var validator in type.Validators.OfType<ITableReferences>())
                result.UnionWith(validator.References);
            if (type is TMap map) Visit(map.KeyType);
            if (type.ElementType != null) Visit(type.ElementType);
            if (type is TBean bean) VisitBean(bean.DefBean);
        }
        void VisitBean(DefBean bean)
        {
            if (!seen.Add(bean)) return;
            foreach (var field in bean.HierarchyExportFields) Visit(field.CType);
            if (bean.Children != null) foreach (var child in bean.Children) VisitBean(child);
        }
        Visit(table.ValueTType);
        return result.OrderBy(t => t.FullName, StringComparer.Ordinal);
    }
}
