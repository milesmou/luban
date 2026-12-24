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

using System.Globalization;
using System.Text;

namespace NLog;

public enum LogLevel
{
    Trace = 0,
    Debug = 1,
    Info = 2,
    Warn = 3,
    Error = 4,
    Fatal = 5,
    Off = 6,
}

public interface ILogger
{
    void Trace(string message);
    void Trace(string message, params object[] args);
    void Debug(string message);
    void Debug(string message, params object[] args);
    void Info(string message);
    void Info(string message, params object[] args);
    void Warn(string message);
    void Warn(string message, params object[] args);
    void Warn(Exception exception, string message);
    void Warn(Exception exception, string message, params object[] args);
    void Error(string message);
    void Error(string message, params object[] args);
    void Error(Exception exception, string message);
    void Error(Exception exception, string message, params object[] args);
    void Fatal(string message);
    void Fatal(string message, params object[] args);
    void Fatal(Exception exception, string message);
    void Fatal(Exception exception, string message, params object[] args);
}

public sealed class Logger : ILogger
{
    internal static readonly Logger Shared = new();

    private static readonly object s_lock = new();

    public void Trace(string message) => Write(LogLevel.Trace, null, message, null);
    public void Trace(string message, params object[] args) => Write(LogLevel.Trace, null, message, args);

    public void Debug(string message) => Write(LogLevel.Debug, null, message, null);
    public void Debug(string message, params object[] args) => Write(LogLevel.Debug, null, message, args);

    public void Info(string message) => Write(LogLevel.Info, null, message, null);
    public void Info(string message, params object[] args) => Write(LogLevel.Info, null, message, args);

    public void Warn(string message) => Write(LogLevel.Warn, null, message, null);
    public void Warn(string message, params object[] args) => Write(LogLevel.Warn, null, message, args);
    public void Warn(Exception exception, string message) => Write(LogLevel.Warn, exception, message, null);
    public void Warn(Exception exception, string message, params object[] args) => Write(LogLevel.Warn, exception, message, args);

    public void Error(string message) => Write(LogLevel.Error, null, message, null);
    public void Error(string message, params object[] args) => Write(LogLevel.Error, null, message, args);
    public void Error(Exception exception, string message) => Write(LogLevel.Error, exception, message, null);
    public void Error(Exception exception, string message, params object[] args) => Write(LogLevel.Error, exception, message, args);

    public void Fatal(string message) => Write(LogLevel.Fatal, null, message, null);
    public void Fatal(string message, params object[] args) => Write(LogLevel.Fatal, null, message, args);
    public void Fatal(Exception exception, string message) => Write(LogLevel.Fatal, exception, message, null);
    public void Fatal(Exception exception, string message, params object[] args) => Write(LogLevel.Fatal, exception, message, args);

    private static void Write(LogLevel level, Exception exception, string message, object[] args)
    {
        if (level < LogManager.MinLevel)
        {
            return;
        }

        string formatted = FormatMessage(message, args);
        string levelName = level switch
        {
            LogLevel.Trace => "TRACE",
            LogLevel.Debug => "DEBUG",
            LogLevel.Info => "INFO",
            LogLevel.Warn => "WARN",
            LogLevel.Error => "ERROR",
            LogLevel.Fatal => "FATAL",
            _ => "INFO",
        };
        string line = $"{DateTime.Now.ToString("yyyy/MM/dd HH:mm:ss.fff", CultureInfo.InvariantCulture)}|{levelName}|{formatted}";
        if (exception != null)
        {
            line = $"{line}{Environment.NewLine}{exception}";
        }

        lock (s_lock)
        {
            bool useColor = !Console.IsErrorRedirected && level >= LogLevel.Warn;
            ConsoleColor prevFg = default;
            ConsoleColor prevBg = default;
            if (useColor)
            {
                prevFg = Console.ForegroundColor;
                prevBg = Console.BackgroundColor;
                if (level == LogLevel.Warn)
                {
                    Console.ForegroundColor = ConsoleColor.Yellow;
                }
                else if (level == LogLevel.Error)
                {
                    Console.ForegroundColor = ConsoleColor.Red;
                }
                else if (level == LogLevel.Fatal)
                {
                    Console.ForegroundColor = ConsoleColor.Red;
                    Console.BackgroundColor = ConsoleColor.White;
                }
            }

            try
            {
                Console.Error.WriteLine(line);
            }
            finally
            {
                if (useColor)
                {
                    Console.ForegroundColor = prevFg;
                    Console.BackgroundColor = prevBg;
                }
            }
        }
    }

    private static string FormatMessage(string template, object[] args)
    {
        if (string.IsNullOrEmpty(template) || args == null || args.Length == 0)
        {
            return template ?? string.Empty;
        }

        // Support NLog/SLF4J style `{}` or `{name}` and standard `{0}` placeholders.
        var sb = new StringBuilder(template.Length + args.Length * 16);
        int argIndex = 0;
        for (int i = 0; i < template.Length; i++)
        {
            char c = template[i];
            if (c == '{')
            {
                if (i + 1 < template.Length && template[i + 1] == '{')
                {
                    sb.Append('{');
                    i++;
                    continue;
                }

                int close = template.IndexOf('}', i + 1);
                if (close > i)
                {
                    ReadOnlySpan<char> token = template.AsSpan(i + 1, close - i - 1);
                    if (token.Length > 0 && int.TryParse(token, NumberStyles.Integer, CultureInfo.InvariantCulture, out int explicitIdx))
                    {
                        if ((uint)explicitIdx < (uint)args.Length)
                        {
                            sb.Append(FormatArg(args[explicitIdx]));
                        }
                        else
                        {
                            sb.Append(template, i, close - i + 1);
                        }
                    }
                    else if (argIndex < args.Length)
                    {
                        sb.Append(FormatArg(args[argIndex++]));
                    }
                    else
                    {
                        sb.Append(template, i, close - i + 1);
                    }
                    i = close;
                    continue;
                }
            }
            else if (c == '}' && i + 1 < template.Length && template[i + 1] == '}')
            {
                sb.Append('}');
                i++;
                continue;
            }

            sb.Append(c);
        }
        return sb.ToString();
    }

    private static string FormatArg(object value)
    {
        if (value == null)
        {
            return string.Empty;
        }
        if (value is IFormattable f)
        {
            return f.ToString(null, CultureInfo.InvariantCulture);
        }
        return value.ToString() ?? string.Empty;
    }
}

public static class LogManager
{
    public static LogLevel MinLevel { get; set; } = LogLevel.Info;

    public static Logger GetCurrentClassLogger() => Logger.Shared;

    public static void Flush() => Console.Error.Flush();
}
