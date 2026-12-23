// Copyright 2026 Code Philosophy

using System.Text;
using Luban.Defs;
using Luban.TemplateExtensions;

namespace Luban.CodeTarget;

// JS and TS use the same cache, resolution order and invalidation rules.
public static class ScriptTableManager
{
    public static void Append(StringBuilder sb, GenerationContext ctx, Func<DefTable, string> typeName, string loaderType = null)
    {
        bool ts = loaderType != null;
        string Typed(string type) => ts ? ": " + type : "";
        string manager = ctx.Target.Manager;
        string entryType = $"{{ table: {{ resolve(tables: {manager}): void }}, users: Set<string> }}";
        sb.Append($"export class {manager} {{\n");
        if (ts)
        {
            sb.Append($"    private readonly _loader: {loaderType}\n");
            sb.Append($"    private readonly _cache = new Map<string, {entryType}>()\n");
            sb.Append("    private readonly _pending: string[] = []\n    private _owner: string | undefined\n");
        }
        foreach (var table in ctx.ExportTables)
        {
            if (!string.IsNullOrEmpty(table.Comment))
            {
                sb.Append($"    /** {TypeTemplateExtension.EscapeComment(table.Comment)} */\n");
            }
            string type = typeName(table);
            sb.Append($"    get {table.Name}(){Typed(type)} {{ return this.load('{table.Name}'); }}\n");
        }
        if (loaderType == "ByteBufLoader")
        {
            sb.Append("    static getTableNames(): string[] {\n        return [");
            sb.AppendJoin(", ", ctx.ExportTables.Select(t => $"'{t.OutputDataFile}'"));
            sb.Append("];\n    }\n");
        }
        sb.Append($"    constructor(loader{Typed(loaderType)}, lazy = false) {{\n        this._loader = loader;\n");
        if (!ts)
        {
            sb.Append("        this._cache = new Map();\n        this._pending = [];\n");
        }
        string priv = ts ? "private " : "";
        string arg = "name" + Typed("string");
        sb.Append($$"""
        if (!lazy) this.loadAll();
    }

    {{priv}}_create({{arg}}) {
        switch (name) {

""");
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"            case '{table.Name}': return new {typeName(table)}(this._loader('{table.OutputDataFile}'));\n");
        }
        sb.Append($$"""
            default: throw new Error('Unknown table: ' + name);
        }
    }

    {{priv}}_ensure({{arg}}) {
        let entry = this._cache.get(name);
        if (!entry) {
            entry = { table: this._create(name), users: new Set{{(ts ? "<string>" : "")}}() };
            this._cache.set(name, entry);
            this._pending.push(name);
        }
        if (this._owner !== undefined) entry.users.add(this._owner);
        return entry.table;
    }

    isLoaded({{arg}}) { return this._cache.has(name); }

""");
        if (ts)
        {
            // Literal keys retain the same types as the corresponding table getters.
            foreach (var table in ctx.ExportTables)
            {
                sb.Append($"    load(name: '{table.Name}'): {typeName(table)};\n");
            }
            sb.Append($"    load(name: string): {{ resolve(tables: {manager}): void }};\n");
        }
        sb.Append($$"""
    load({{arg}}) {
        if (this._owner !== undefined) return this._ensure(name);
        if (!this._cache.has(name)) this._populate(name);
        return this._cache.get(name){{(ts ? "!" : "")}}.table;
    }

    loadAll() { this._populate(); }

    {{priv}}_populate({{(ts ? "name?: string" : "name")}}) {
        try {
            if (name !== undefined) this._ensure(name);
            else {

""");
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"                this._ensure('{table.Name}');\n");
        }
        string nonNull = ts ? "!" : "";
        sb.Append($$"""
            }
            // References can grow the queue. Cache first so cycles reuse the same instances.
            for (let i = 0; i < this._pending.length; ++i) {
                const key = this._pending[i];
                this._owner = key;
                this._cache.get(key){{nonNull}}.table.resolve(this);
            }
        } catch (error) {
            for (const key of this._pending) this._cache.delete(key);
            this._cache.forEach(entry => {
                for (const key of this._pending) entry.users.delete(key);
            });
            throw error;
        } finally {
            this._owner = undefined;
            this._pending.length = 0;
        }
    }

    unload({{arg}}) {
        if (!this._cache.has(name)) return false;
        const removed = new Set([name]);
        removed.forEach(key => {
            this._cache.get(key){{nonNull}}.users.forEach(user => removed.add(user));
            this._cache.delete(key);
        });
        this._cache.forEach(entry => removed.forEach(key => entry.users.delete(key)));
        return true;
    }

    unloadAll() { this._cache.clear(); }
}

""");
    }
}
