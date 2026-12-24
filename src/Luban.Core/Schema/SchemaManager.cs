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

using Luban.Diagnostics;
using Luban.CustomBehaviour;
using Luban.Pipeline;

namespace Luban.Schema;

public class SchemaManager
{
    public static SchemaManager Ins => PipelineScope.Current.Schema;

    private readonly Dictionary<(string, string), Func<ISchemaLoader>> _schemaLoaders = new();

    public void RegisterSchemaLoaderCreator(string type, IEnumerable<string> extensions, Func<ISchemaLoader> creator)
    {
        foreach (var ext in extensions) _schemaLoaders.Add((ext, type), creator);
    }

    public ISchemaCollector CreateSchemaCollector(string name)
    {
        return CustomBehaviourManager.Ins.Create<ISchemaCollector>(name);
    }

    public ISchemaLoader CreateSchemaLoader(string extName, string type, ISchemaCollector collector)
    {
        if (!_schemaLoaders.TryGetValue((extName, type), out var loader))
        {
            throw new LubanException("error.schema.loader_not_found", type, extName);
        }

        ISchemaLoader schemaLoader = loader();
        schemaLoader.Type = type;
        schemaLoader.Collector = collector;
        return schemaLoader;
    }

    public IBeanSchemaLoader CreateBeanSchemaLoader(string type)
    {
        return CustomBehaviourManager.Ins.Create<IBeanSchemaLoader>(type);
    }

    public ITableImporter CreateTableImporter(string type)
    {
        return CustomBehaviourManager.Ins.Create<ITableImporter>(type);
    }
}
