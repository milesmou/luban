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
        string dataType = loaderType == "ByteBufLoader" ? "ByteBuf" : "any";
        string asyncType = $"(file: string) => Promise<{dataType}>";
        string version = ctx.DataVersion == null ? "" : ", version" + Typed("string");
        if (ctx.DataVersion != null)
            sb.Append($"    static get dataVersion() {{ return '{ctx.DataVersion}'; }}\n");
        if (ts)
        {
            sb.Append($"    private _asyncLoader?: {asyncType}\n");
            sb.Append($"    private readonly _requests = new Map<string, Promise<{dataType}>>()\n");
            sb.Append($"    private readonly _ready = new Map<string, {dataType}>()\n");
            sb.Append("    private readonly _batches = new Set<Set<string>>()\n");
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
        sb.Append($"    constructor(loader{Typed(loaderType)}, lazy = false{version}) {{\n        this._loader = loader;\n");
        if (ctx.DataVersion != null)
            sb.Append($"        if (version !== {manager}.dataVersion) throw new Error('Data version mismatch, expected ' + {manager}.dataVersion);\n");
        if (!ts)
        {
            sb.Append("        this._requests = new Map();\n        this._ready = new Map();\n        this._batches = new Set();\n        this._cache = new Map();\n        this._pending = [];\n");
        }
        string priv = ts ? "private " : "";
        string arg = "name" + Typed("string");
        sb.Append($$"""
        if (!lazy) this.loadAll();
    }

    static createAsync(loader{{Typed(asyncType)}}{{version}}) {
        const tables = new {{manager}}(() => { throw new Error('Use loadAsync before accessing this table'); }, true{{(ctx.DataVersion == null ? "" : ", version")}});
        tables._asyncLoader = loader;
        return tables;
    }

    {{priv}}_source({{arg}}){{Typed("{ file: string, refs: string[] }")}} {
        switch (name) {

""");
        foreach (var table in ctx.ExportTables)
        {
            string refs = string.Join(", ", table.Dependencies().Where(ctx.ExportTables.Contains).Select(t => $"'{t.Name}'"));
            sb.Append($"            case '{table.Name}': return {{ file: '{table.OutputDataFile}', refs: [{refs}] }};\n");
        }
        sb.Append($$"""
            default: throw new Error('Unknown table: ' + name);
        }
    }

    async loadManyAsync(names{{Typed("readonly string[]")}}) {
        const keys = new Set(names);
        keys.forEach(key => this._source(key).refs.forEach(ref => keys.add(ref)));
        if (!this._asyncLoader) return names.map(key => this.load(key));
        const loader = this._asyncLoader;
        this._batches.add(keys);
        try {
            const missing = Array.from(keys).filter(key => !this.isLoaded(key));
            const values = await Promise.all(missing.map(key => {
                let request = this._requests.get(key);
                if (!request) {
                    request = Promise.resolve().then(() => loader(this._source(key).file));
                    this._requests.set(key, request);
                }
                return request;
            }));
            if (!this._batches.has(keys)) throw new Error('Table load cancelled');
            // A concurrent batch may already have consumed a shared ByteBuf.
            missing.forEach((key, i) => {
                if (!this.isLoaded(key)) this._ready.set(key, values[i]);
                this._requests.delete(key);
            });
            this._populate(Array.from(keys));
            return names.map(key => this.load(key));
        } finally {
            this._ready.clear();
            this._batches.delete(keys);
            keys.forEach(key => {
                if (!Array.from(this._batches).some(batch => batch.has(key))) this._requests.delete(key);
            });
        }
    }

""");
        if (ts)
        {
            foreach (string method in new[] { "loadAsync", "reloadAsync" })
            {
                foreach (var table in ctx.ExportTables)
                    sb.Append($"    {method}(name: '{table.Name}'): Promise<{typeName(table)}>;\n");
                sb.Append($"    {method}(name: string): Promise<{{ resolve(tables: {manager}): void }}>;\n");
                sb.Append(method == "loadAsync"
                    ? "    async loadAsync(name: string) { return (await this.loadManyAsync([name]))[0]; }\n"
                    : "    async reloadAsync(name: string) { this.unload(name); return this.loadAsync(name); }\n");
            }
        }
        else
        {
            sb.Append("""
    async loadAsync(name) { return (await this.loadManyAsync([name]))[0]; }
    async reloadAsync(name) { this.unload(name); return this.loadAsync(name); }
""");
        }
        sb.Append($$"""


    unloadMany(names{{Typed("readonly string[]")}}) {
        for (const name of names) this.unload(name);
    }

    {{priv}}_create({{arg}}) {
        const value = this._ready.has(name) ? this._ready.get(name){{(ts ? "!" : "")}} : this._loader(this._source(name).file);
        switch (name) {

""");
        foreach (var table in ctx.ExportTables)
        {
            sb.Append($"            case '{table.Name}': return new {typeName(table)}(value);\n");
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
        if (!this._cache.has(name)) this._populate([name]);
        return this._cache.get(name){{(ts ? "!" : "")}}.table;
    }

    loadAll() { this._populate(); }

    {{priv}}_populate({{(ts ? "names?: string[]" : "names")}}) {
        try {
            if (names !== undefined) names.forEach(key => this._ensure(key));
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
        this._batches.forEach(batch => { if (batch.has(name)) this._batches.delete(batch); });
        this._requests.delete(name);
        if (!this._cache.has(name)) return false;
        const removed = new Set([name]);
        removed.forEach(key => {
            this._cache.get(key){{nonNull}}.users.forEach(user => removed.add(user));
            this._cache.delete(key);
        });
        this._cache.forEach(entry => removed.forEach(key => entry.users.delete(key)));
        return true;
    }

    unloadAll() { this._batches.clear(); this._requests.clear(); this._cache.clear(); }
}

""");
    }
}
