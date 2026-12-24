// Copyright 2026 Code Philosophy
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
using Luban.CSharp.CodeTarget;
using Luban.DataExporter.Builtin.Binary;
using Luban.DataExporter.Builtin.Json;
using Luban.DataLoader;
using Luban.DataLoader.Builtin.Excel;
using Luban.DataTarget;
using Luban.DataValidator.Builtin.Collection;
using Luban.DataValidator.Builtin.Misc;
using Luban.DataValidator.Builtin.Path;
using Luban.DataValidator.Builtin.Range;
using Luban.DataValidator.Builtin.Ref;
using Luban.DataValidator.Builtin.Set;
using Luban.DataValidator.Builtin.Str;
using Luban.Gdscript.CodeTarget;
using Luban.Javascript.CodeTarget;
using Luban.Pipeline;
using Luban.Schema;
using Luban.Schema.Builtin;
using Luban.Typescript.CodeTarget;
using Luban.Validator;

namespace Luban;

public static class BuiltinPluginRegistry
{
    public static void RegisterScope(PipelineScope scope)
    {
        var cb = scope.CustomBehaviour;
        var schema = scope.Schema;

        // Schema (xlsx + csv only, no XML schema)
        cb.Register<ISchemaCollector>("default", () => new DefaultSchemaCollector());
        cb.Register<IBeanSchemaLoader>("default", () => new BeanSchemaFromExcelHeaderLoader());
        cb.Register<ITableImporter>("default", () => new DefaultTableImporter());

        string[] schemaExts = ["xlsx", "csv"];
        schema.RegisterSchemaLoaderCreator("table", schemaExts, () => new ExcelSchemaLoader());
        schema.RegisterSchemaLoaderCreator("bean", schemaExts, () => new ExcelSchemaLoader());
        schema.RegisterSchemaLoaderCreator("enum", schemaExts, () => new ExcelSchemaLoader());

        // Data loaders (xlsx + UTF-8 csv only)
        cb.Register<IDataLoader>("xlsx", () => new ExcelRowColumnDataSource());
        cb.Register<IDataLoader>("csv", () => new ExcelRowColumnDataSource());

        // Data targets
        cb.Register<DataTargetBase>("bin", () => new BinaryDataTarget());
        cb.Register<DataTargetBase>("json", () => new JsonDataTarget());

        // Validators
        cb.Register<IDataValidator>("index", () => new IndexValidator());
        cb.Register<IDataValidator>("size", () => new SizeValidator());
        cb.Register<IDataValidator>("not-default", () => new NotDefaultValueValidator());
        cb.Register<IDataValidator>("path", () => new PathValidator());
        cb.Register<IDataValidator>("range", () => new RangeValidator());
        cb.Register<IDataValidator>("ref", () => new RefValidator());
        cb.Register<IDataValidator>("set", () => new SetValidator());
        cb.Register<IDataValidator>("regex", () => new RegexValidator());

        // Code targets (C# + TypeScript + JavaScript + GDScript)
        cb.Register<ICodeTarget>("cs-bin", () => new CsharpBinCodeTarget());
        cb.Register<ICodeTarget>("cs-simple-json", () => new CsharpSimpleJsonCodeTarget());
        cb.Register<ICodeTarget>("cs-dotnet-json", () => new CsharpDotnetJsonCodeTarget());

        cb.Register<ICodeTarget>("typescript-bin", () => new Typescript.CodeTarget.TypescriptBinCodeTarget());
        cb.Register<ICodeTarget>("typescript-json", () => new TypescriptJsonCodeTarget());

        cb.Register<ICodeTarget>("javascript-bin", () => new Javascript.CodeTarget.TypescriptBinCodeTarget());
        cb.Register<ICodeTarget>("javascript-json", () => new JavascriptJsonCodeTarget());

        cb.Register<ICodeTarget>("gdscript-json", () => new GdscriptJsonCodeTarget());
    }
}
