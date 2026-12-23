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

using Luban.Defs;
using Luban.Diagnostics;
using Luban.Utils;
using System.Text;

namespace Luban.DataTarget;

public abstract class DataTargetBase : IDataTarget
{
    public const string FamilyPrefix = "tableExporter";

    public abstract string Name { get; }

    public virtual Encoding FileEncoding
    {
        get
        {
            string encoding = EnvManager.Current.GetOptionOrDefault(Name, BuiltinOptionNames.FileEncoding, true, "");
            return string.IsNullOrEmpty(encoding) ? Encoding.UTF8 : System.Text.Encoding.GetEncoding(encoding);
        }
    }

    public virtual AggregationType AggregationType => AggregationType.Table;

    public virtual bool ExportAllRecords => false;

    protected abstract string DefaultOutputFileExt { get; }

    private string _outputFileExt;

    protected string OutputFileExt => _outputFileExt ??= ResolveOutputFileExt();

    protected DataTargetBase()
    {
    }

    private string ResolveOutputFileExt()
    {
        string ext = DefaultOutputFileExt;
        string namespaze = Name;
        if (string.IsNullOrEmpty(namespaze))
        {
            return ext;
        }

        var optionName = BuiltinOptionNames.OutputDataExtension;
        if (EnvManager.Current.TryGetOption(namespaze, optionName, false, out var optionExt))
        {
            if (!string.IsNullOrWhiteSpace(optionExt))
            {
                ext = optionExt.Trim().TrimStart('.');
                if (ext.Length == 0 || ext.IndexOfAny(['/', '\\', ':']) >= 0)
                {
                    throw new LubanException("error.cli.invalid_xargs", $"{namespaze}.{optionName}={optionExt}");
                }
            }
        }
        return ext;
    }

    public abstract OutputFile ExportTable(DefTable table, List<Record> records);

    public virtual OutputFile ExportTables(List<DefTable> tables)
    {
        throw new NotSupportedException();
    }

    public virtual OutputFile ExportRecord(DefTable table, Record record)
    {
        throw new NotSupportedException();
    }

    private static string GetLineEnding()
    {
        string endings = EnvManager.Current.GetOptionOrDefault("data", BuiltinOptionNames.LineEnding, true, "").ToLowerInvariant();
        return StringUtil.GetLineEnding(endings);
    }

    protected OutputFile CreateOutputFile(string path, string content)
    {
        string finalContent = content.ReplaceLineEndings(GetLineEnding());
        return new OutputFile() { File = path, Content = finalContent, Encoding = FileEncoding };
    }

    protected OutputFile CreateOutputFile(string path, byte[] content)
    {
        return new OutputFile() { File = path, Content = content, Encoding = FileEncoding };
    }
}
