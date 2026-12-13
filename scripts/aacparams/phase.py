"""Measure PS phase symbols with FFmpeg and optionally write a synthetic ADTS fixture."""
import array
import cmath
import math
from pathlib import Path
import subprocess
import sys


def bits(value, width):
    return f"{value:0{width}b}"


def pad(data):
    return data + "0" * (-len(data) % 8)


def count(n):
    return bits(n, 4) if n < 15 else "1111" + bits(n - 14, 8)


def core_frame():
    signal = "sine=frequency=70.3125:sample_rate=24000:duration=1"
    raw = subprocess.check_output([
        "ffmpeg", "-v", "error", "-f", "lavfi", "-i", signal, "-c:a", "aac",
        "-b:a", "64k", "-aac_pns", "0", "-f", "adts", "-"
    ])
    # Select a steady-state packet and remove its end marker and padding.
    for _ in range(10):
        header = raw[:7]
        length = (header[3] & 3) * 2048 + header[4] * 8 + (header[5] >> 5)
        payload, raw = raw[7:length], raw[length:]
    data = "".join(bits(v, 8) for v in payload).rstrip("0")
    assert data.endswith("111")
    return header, data[:-3]


def packet(core, symbols):
    header, audio = core
    extension = pad("001" + symbols + "0")
    stereo = pad("101100001001" + "0" * 11 + count(len(extension) // 8) + extension)
    # Dual-rate SBR with a fixed grid, one noise band and no added harmonics.
    config = "11011111011011000001100101101011"
    sbr = pad(config + "0" * 31 + "0101001" + count(len(stereo) // 8) + stereo)
    data = pad(audio + "110" + count(len(sbr) // 8) + sbr + "111")
    body = bytes(int(data[i:i+8], 2) for i in range(0, len(data), 8))
    h = bytearray(header)
    n = len(body) + 7
    h[3] = (h[3] & 252) + (n >> 11)
    h[4] = (n >> 3) & 255
    h[5] = ((n & 7) << 5) | 31
    return bytes(h) + body


def observe(core, frames):
    raw = b"".join(packet(core, f) for f in frames)
    pcm = subprocess.check_output([
        "ffmpeg", "-v", "error", "-xerror", "-f", "aac", "-i", "pipe:0",
        "-f", "s16le", "-ac", "2", "-"
    ], input=raw)
    samples = array.array("h", pcm)
    if sys.byteorder == "big":
        samples.byteswap()
    assert len(samples) == len(frames) * 4096

    def angle(n, channel):
        z = sum(samples[(n*2048+i)*2 + channel] * cmath.exp(-2j*math.pi*3*i/2048)
                for i in range(1450, 2048))
        return cmath.phase(z) * 4 / math.pi
    return [(angle(n, 0), angle(n, 1)) for n in range(len(frames))]


def main():
    core = core_frame()
    base = "011111011111"
    for mode in range(4):
        frames = []
        for i in range(64):
            word = str(mode % 2) + bits(i, 6) + "1" * 19
            if mode >= 2:
                word = "011111" + word
            repeat = "1" * 12 if mode % 2 else word
            frames.extend([base] * 5 + [word] + [repeat] * 5)
        observations = observe(core, frames)
        u, v = observations[4]
        symbols = [round((l-r)-(u-v) if mode < 2 else l-u) % 8
                   for l, r in observations[10::11]]
        print(mode, "".join(map(str, symbols)))
    if len(sys.argv) == 2:
        frames = ([base] * 7 + ["001101111011111"] * 11 +
                  ["001101111000111111"] * 7 + ["10010111110101111"] * 8)
        with Path(sys.argv[1]).open("xb") as out:
            for frame in frames:
                out.write(packet(core, frame))


if __name__ == "__main__":
    main()
