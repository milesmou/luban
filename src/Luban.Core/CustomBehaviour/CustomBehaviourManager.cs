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
using Luban.Pipeline;

namespace Luban.CustomBehaviour;

public sealed class CustomBehaviourManager
{
    public static CustomBehaviourManager Ins => PipelineScope.Current.CustomBehaviour;

    private readonly Dictionary<(Type, string), Delegate> _factories = new();

    public void Register<T>(string name, Func<T> factory) where T : class =>
        _factories.Add((typeof(T), name), factory);

    public T Create<T>(string name) where T : class =>
        TryCreate<T>(name, out var value) ? value : throw new LubanException("error.behaviour.not_exists", name, typeof(T));

    public bool TryCreate<T>(string name, out T value) where T : class
    {
        if (_factories.TryGetValue((typeof(T), name), out var factory))
        {
            value = ((Func<T>)factory)();
            return true;
        }
        value = null;
        return false;
    }
}
