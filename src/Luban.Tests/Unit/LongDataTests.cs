using Luban.Datas;
using Luban.Diagnostics;
using Xunit;

namespace Luban.Tests.Unit;

public class LongDataTests
{
    [Theory]
    [InlineData(-9007199254740991L)]
    [InlineData(0L)]
    [InlineData(9007199254740991L)]
    public void ReadsSafeInteger(long value) => Assert.Equal(value, DLong.ValueOf(value).Value);

    [Theory]
    [InlineData(long.MinValue)]
    [InlineData(-9007199254740992L)]
    [InlineData(9007199254740992L)]
    [InlineData(9007199254740993L)]
    [InlineData(long.MaxValue)]
    public void RejectsUnsafeInteger(long value) =>
        Assert.Throws<LubanException>(() => DLong.ValueOf(value));
}
