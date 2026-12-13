# AAC parameter provenance and verification

The Go codec implements the bitstream and filter operations described in [ISO/IEC 14496-3](https://www.iso.org/standard/76383.html). Building and consuming the module requires only Go. The optional measurement utilities below need Python 3 and, for the LC probe, a C compiler and the public libavcodec and libavutil development packages. No C code is linked into the Go codec.

## AAC-LC

[probe.c](../scripts/aacparams/probe.c) constructs mono access units with a single coded band. A candidate prefix is followed by sign and escape bits as needed, an ancillary data element and an end marker. The public decoder returns PCM. Projecting the output and its overlap onto windowed cosine basis functions recovers spectral coefficients. Inverting the power law and checking tuple width, signs, escapes and a second window reject false matches. A known nonzero tuple then measures scalefactor deltas.

[bands.c](../scripts/aacparams/bands.c) increases the last coded band for each rate and window size. Two different payloads must place the ancillary element at the same boundary. [tables.py](../scripts/aacparams/tables.py) orders the measured words by tuple and prepends a bit to retain leading zeroes. The checked-in [result](../aac/tables.go) contains 1,362 entries in 12 books and band edges for 13 rate indices at both window sizes. Tests check prefix decoding, lengths, completeness and band alignment.

Run from the repository root with libavcodec 62.11.100 and the corresponding libavutil.

```sh
work=$(mktemp -d)
for name in probe bands; do
  cc -O2 "scripts/aacparams/$name.c" -o "$work/$name" \
    $(pkg-config --cflags --libs libavcodec libavutil) -lm
done
"$work/probe" > "$work/words"
"$work/bands" > "$work/offsets"
python3 scripts/aacparams/tables.py "$work" | gofmt | cmp - aac/tables.go
go test ./aac -run 'TestWireParameters|TestSBRPartitions'
```

| Output | SHA-256 |
|---|---|
| words | `f206a41917f350603a0871e4e8356d2f9e394ca4c755f5db90ca599de50afbd4` |
| offsets | `4af0abe70227f3ce734c20ec5f66ebfa16bf5b121e71c1cd48daf334219e6478` |

## HE-AAC

The [generated extension tables](../aac/extension_tables.go) carry Apache-2.0 terms. See [the notices](../THIRD_PARTY_NOTICES.md) for the copyright holders and source files. The [conversion script](../scripts/aacparams/extensions.py) checks both source digests before extracting the SBR and stereo codewords, prototype window, noise phases and hybrid filters. It repacks code lengths as leading bits, restores the QMF scale, splits signed noise pairs and converts the fine-resolution IID tree to codewords.

```sh
work=$(mktemp -d)
base=https://android.googlesource.com/platform/external/libxaac/+/9884472f37e9822496bfdfd72fa3515686d998e7
for source in encoder/ixheaace_sbr_rom.c decoder/ixheaacd_sbr_rom.c; do
  curl -fsSL "$base/$source?format=TEXT" | python3 -m base64 -d > "$work/$(basename "$source")"
done
python3 scripts/aacparams/extensions.py "$work" | gofmt | cmp - aac/extension_tables.go
```

The four phase codebooks in [ps_read.go](../aac/ps_read.go) were measured separately. A mono 70.3125 Hz sinusoid at a 24 kHz core rate gives exactly three cycles per frame. For each frequency or time delta, vary a six-bit prefix for the first stereo band and measure phase in the settled output. Left phase determines the overall phase difference, and the difference between left and right determines the inter-channel phase difference. Round to eighth-turns and group identical adjacent observations by prefix. [Phase probes](../scripts/aacparams/phase.py) and the [reference streams](../testdata/he/README.md) exercise both modes.

These probes check interoperability with an independent decoder. They do not constitute certification of an AAC profile or a patent grant.
