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

using Luban.Datas;
using Luban.Defs;
using Luban.Types;

namespace Luban.Validator;

public abstract class DataValidatorBase : IDataValidator
{
    protected void ReportFailure(string code, params object[] args)
    {
        var visitor = DataValidatorContext.CurrentVisitor;
        var record = visitor.CurrentValidateRecord;
        var (row, column) = visitor.Position;
        string message = Diagnostics.MessageCatalog.Format(code, args);
        NLog.LogManager.GetCurrentClassLogger().Error(message);
        GenerationContext.Current.LogValidatorFail(this, new Diagnostics.DiagnosticItem
        {
            Category = "validation", Code = code, Message = message, File = record.File ?? Source,
            Sheet = record.Sheet, Row = row > 0 ? row : null, Column = column > 0 ? column : null,
            Field = visitor.Field, FieldPath = RecordPath,
            Value = args[1] is DString text ? text.Value : args[1]?.ToString(),
            Target = code == "error.validator.ref.not_found" ? args[3]?.ToString() : null,
        });
    }

    public string Args { get; set; }

    public abstract void Compile(DefField field, TType type);

    public abstract void Validate(DataValidatorContext ctx, TType type, DType data);

    protected static string Source => DataValidatorContext.CurrentVisitor.CurrentValidateRecord.Source;

    protected static string RecordPath => DataValidatorContext.CurrentRecordPath;
}
