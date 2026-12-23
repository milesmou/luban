// Copyright 2026 Code Philosophy

namespace Luban.CodeTarget;

// Keep the wire format identical in both targets. Only field declarations and
// parameter types differ between the TypeScript and JavaScript readers.
public static class ScriptByteBuf
{
    public static string Generate(bool typescript)
    {
        string fields = typescript ? "    private readonly view: DataView;\n    private pos: number;\n" : "";
        string input = typescript ? ": ArrayBuffer | Uint8Array" : "";
        string number = typescript ? ": number" : "";
        string priv = typescript ? "private " : "";
        return $$"""

export class ByteBuf {
{{fields}}    constructor(data{{input}}) {
        this.view = ArrayBuffer.isView(data)
            ? new DataView(data.buffer, data.byteOffset, data.byteLength)
            : new DataView(data);
        this.pos = 0;
    }

    get size() { return this.view.byteLength - this.pos; }

    {{priv}}take(n{{number}}) {
        if (n < 0 || n > this.size) throw new RangeError('Truncated Luban data at ' + this.pos);
        const start = this.pos;
        this.pos += n;
        return start;
    }

    readByte() { return this.view.getUint8(this.take(1)); }
    readBool() { return this.readByte() !== 0; }
    readFloat() { return this.view.getFloat32(this.take(4), true); }
    readDouble() { return this.view.getFloat64(this.take(8), true); }

    readShort() {
        const h = this.readByte();
        if (h < 0x80) return h;
        if (h < 0xc0) return ((h & 0x3f) << 8) | this.readByte();
        if (h === 0xff) return this.view.getInt16(this.take(2));
        throw new RangeError('Invalid Luban short');
    }

    // Integer payloads are big-endian. The prefix selects the encoded width.
    {{priv}}readCompact(h{{number}}) {
        if (h < 0x80) return h;
        if (h < 0xc0) return ((h & 0x3f) << 8) | this.readByte();
        if (h < 0xe0) return ((h & 0x1f) << 16) | this.view.getUint16(this.take(2));
        return ((h & 0x0f) << 24) | (this.readByte() << 16) | this.view.getUint16(this.take(2));
    }

    readInt() {
        const h = this.readByte();
        return h < 0xf0 ? this.readCompact(h) : this.view.getInt32(this.take(4));
    }

    readSize() {
        const n = this.readInt();
        if (n < 0) throw new RangeError('Negative Luban size');
        return n;
    }

    readLongAsNumber() {
        const h = this.readByte();
        if (h < 0xf0) return this.readCompact(h);
        let high;
        if (h < 0xf8) high = h & 7;
        else if (h < 0xfc) high = ((h & 3) << 8) | this.readByte();
        else if (h < 0xfe) high = ((h & 1) << 16) | this.view.getUint16(this.take(2));
        else if (h === 0xfe) high = (this.readByte() << 16) | this.view.getUint16(this.take(2));
        else high = this.view.getInt32(this.take(4));
        return high * 0x100000000 + this.view.getUint32(this.take(4));
    }

    readString() {
        const length = this.readSize();
        let i = this.take(length);
        const end = i + length;
        const view = this.view;
        let result = '';
        while (i < end) {
            const first = view.getUint8(i++);
            if (first < 0x80) {
                result += String.fromCharCode(first);
                continue;
            }
            const count = first < 0xe0 ? 1 : first < 0xf0 ? 2 : 3;
            if (first < 0xc2 || first > 0xf4 || i + count > end)
                throw new RangeError('Invalid UTF-8 at ' + (i - 1));
            let cp = first & (0x3f >> count);
            for (let j = 0; j < count; ++j) {
                const b = view.getUint8(i++);
                if ((b & 0xc0) !== 0x80) throw new RangeError('Invalid UTF-8 at ' + (i - 1));
                cp = (cp << 6) | (b & 0x3f);
            }
            if ((count === 2 && cp < 0x800) || (count === 3 && cp < 0x10000) ||
                (cp >= 0xd800 && cp <= 0xdfff) || cp > 0x10ffff)
                throw new RangeError('Invalid UTF-8 at ' + (i - count - 1));
            if (cp < 0x10000) result += String.fromCharCode(cp);
            else {
                cp -= 0x10000;
                result += String.fromCharCode(0xd800 + (cp >> 10), 0xdc00 + (cp & 0x3ff));
            }
        }
        return result;
    }
}

""";
    }
}
