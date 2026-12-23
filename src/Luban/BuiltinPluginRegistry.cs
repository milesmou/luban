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
using Luban.DataExporter.Builtin;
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
    public static void RegisterAll()
    {
        PipelineScope.RegisterModuleRegistrar(RegisterScope);
    }

    public static void RegisterScope(PipelineScope scope)
    {
        var cb = scope.CustomBehaviour;
        var schema = scope.Schema;

        // Schema (xlsx + csv only, no XML schema)
        cb.RegisterBehaviour<SchemaCollectorAttribute>("default", () => new DefaultSchemaCollector());
        cb.RegisterBehaviour<BeanSchemaLoaderAttribute>("default", () => new BeanSchemaFromExcelHeaderLoader());
        cb.RegisterBehaviour<TableImporterAttribute>("default", () => new DefaultTableImporter());

        string[] schemaExts = ["xlsx", "csv"];
        schema.RegisterSchemaLoaderCreator("table", schemaExts, () => new ExcelSchemaLoader());
        schema.RegisterSchemaLoaderCreator("bean", schemaExts, () => new ExcelSchemaLoader());
        schema.RegisterSchemaLoaderCreator("enum", schemaExts, () => new ExcelSchemaLoader());

        // Data loaders (xlsx + UTF-8 csv only)
        cb.RegisterBehaviour<DataLoaderAttribute>("xlsx", () => new ExcelRowColumnDataSource());
        cb.RegisterBehaviour<DataLoaderAttribute>("csv", () => new ExcelRowColumnDataSource());

        // Data exporters & targets (Bin + JSON only)
        cb.RegisterBehaviour<DataExporterAttribute>("default", () => new DefaultDataExporter());
        cb.RegisterBehaviour<DataExporterAttribute>("null", () => new NullDataExporter());

        cb.RegisterBehaviour<DataTargetAttribute>("bin", () => new BinaryDataTarget());
        cb.RegisterBehaviour<DataTargetAttribute>("bin-offset", () => new BinaryRecordOffsetDataTarget());
        cb.RegisterBehaviour<DataTargetAttribute>("json", () => new JsonDataTarget());
        cb.RegisterBehaviour<DataTargetAttribute>("json2", () => new Json2DataTarget());
        cb.RegisterBehaviour<DataTargetAttribute>("json-convert", () => new JsonConvertTarget());

        // Validators
        cb.RegisterBehaviour<ValidatorAttribute>("index", () => new IndexValidator());
        cb.RegisterBehaviour<ValidatorAttribute>("size", () => new SizeValidator());
        cb.RegisterBehaviour<ValidatorAttribute>("not-default", () => new NotDefaultValueValidator());
        cb.RegisterBehaviour<ValidatorAttribute>("path", () => new PathValidator());
        cb.RegisterBehaviour<ValidatorAttribute>("range", () => new RangeValidator());
        cb.RegisterBehaviour<ValidatorAttribute>("ref", () => new RefValidator());
        cb.RegisterBehaviour<ValidatorAttribute>("set", () => new SetValidator());
        cb.RegisterBehaviour<ValidatorAttribute>("regex", () => new RegexValidator());

        // Code targets (C# + TypeScript + JavaScript + GDScript)
        cb.RegisterBehaviour<CodeTargetAttribute>("cs-bin", () => new CsharpBinCodeTarget());
        cb.RegisterBehaviour<CodeTargetAttribute>("cs-simple-json", () => new CsharpSimpleJsonCodeTarget());
        cb.RegisterBehaviour<CodeTargetAttribute>("cs-dotnet-json", () => new CsharpDotnetJsonCodeTarget());
        cb.RegisterBehaviour<CodeTargetAttribute>("cs-newtonsoft-json", () => new CsharpNewtonSoftJsonCodeTarget());
        cb.RegisterBehaviour<CodeTargetAttribute>("cs-editor-json", () => new CsharpEditorJsonCodeTarget());

        cb.RegisterBehaviour<CodeTargetAttribute>("typescript-bin", () => new Typescript.CodeTarget.TypescriptBinCodeTarget());
        cb.RegisterBehaviour<CodeTargetAttribute>("typescript-json", () => new TypescriptJsonCodeTarget());

        cb.RegisterBehaviour<CodeTargetAttribute>("javascript-bin", () => new Javascript.CodeTarget.TypescriptBinCodeTarget());
        cb.RegisterBehaviour<CodeTargetAttribute>("javascript-json", () => new JavascriptJsonCodeTarget());

        cb.RegisterBehaviour<CodeTargetAttribute>("gdscript-json", () => new GdscriptJsonCodeTarget());
    }
}
