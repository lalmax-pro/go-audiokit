# Go AudioKit

[Chinese version](README.md) · [Go API](#use-the-go-library) · [CLI examples](demo/README.en.md) · [Benchmark results](#benchmarks) · [Release notes](RELEASE.en.md) · [Benchmarks CSV](docs/benchmark-summary.csv)

Go AudioKit is a pure Go library for audio transcoding, encoding, decoding and resampling. It supports AAC-LC encoding and decoding, HE-AAC v1/v2 decoding, Opus, FLAC, Ogg Vorbis, ALAC, WAV/PCM, G.711 and G.726, plus MP3 decoding. Use the Go APIs for streaming audio or the included command-line tools for files. The library builds with `CGO_ENABLED=0`.

## Benchmarks

Measured on December 13, 2026 on an 8-core Apple M3 running macOS 15.5 (arm64), Go 1.26.2, `CGO_ENABLED=0` and `GOMAXPROCS=1`. The [raw results](docs/benchmarks.txt) cover 44 general cases. Latency, parallel and reference tests bring the total to 67 cases, with five runs each. Each column reports its median. Timing ranges show the minimum and maximum. `B/op` measures cumulative heap bytes allocated per operation. Resident memory may differ.

### Per-frame encoding and decoding

AAC, Opus and G.711 use 16-bit PCM test signals on warm streams. AAC uses 1,024 samples per channel per frame. Mono AAC decodes to stereo. Opus uses 20 ms packets at the listed PCM input rate for encoding or output rate for decoding. G.711 uses 20 ms blocks. The downmix and resampling cases include encoding. G.726 uses 160-sample speech blocks from the repository. Throughput counts PCM bytes consumed or produced.

| Operation | Rate and channels | µs/frame (range) | PCM MB/s | B/op | allocs/op |
|---|---|---:|---:|---:|---:|
| AAC encode | 48 kHz mono | 21.15 (21.14–21.30) | 96.83 | 176 | 1 |
| AAC decode | 48 kHz mono | 18.82 (18.78–18.98) | 217.65 | 4,144 | 2 |
| AAC encode | 48 kHz stereo | 43.60 (43.50–44.31) | 93.95 | 288 | 1 |
| AAC decode | 48 kHz stereo | 32.19 (32.14–32.77) | 127.24 | 4,144 | 2 |
| Opus encode | 48 kHz mono | 53.99 (53.76–54.38) | 35.56 | 200 | 2 |
| Opus decode | 48 kHz mono | 28.30 (28.23–28.44) | 67.84 | 2,048 | 1 |
| Opus encode | 48 kHz stereo | 113.00 (112.87–113.48) | 33.98 | 376 | 2 |
| Opus decode | 48 kHz stereo | 38.10 (38.04–38.26) | 100.79 | 4,096 | 1 |
| PCMA encode | 8 kHz mono | 0.336 (0.334–0.338) | 952.68 | 160 | 1 |
| PCMA decode | 8 kHz mono | 0.313 (0.312–0.314) | 1022.87 | 320 | 1 |
| PCMA downmix, resample and encode | 48 kHz stereo → 8 kHz mono | 77.81 (77.71–78.07) | 49.35 | 160 | 1 |
| PCMU encode | 8 kHz mono | 0.334 (0.333–0.336) | 956.99 | 160 | 1 |
| PCMU decode | 8 kHz mono | 0.312 (0.311–0.313) | 1026.14 | 320 | 1 |
| PCMU downmix, resample and encode | 48 kHz stereo → 8 kHz mono | 77.78 (77.71–77.99) | 49.37 | 160 | 1 |
| G.726 decode | 8 kHz mono, 32 kbit/s | 9.76 (9.70–9.85) | 32.78 | 0 | 0 |

<details>
<summary>AAC and Opus at other sample rates (20 cases)</summary>

| Operation | Rate and channels | µs/frame (range) | PCM MB/s | B/op | allocs/op |
|---|---|---:|---:|---:|---:|
| AAC encode | 32 kHz mono | 25.29 (25.28–25.33) | 80.98 | 256 | 1 |
| AAC decode | 32 kHz mono | 21.39 (21.37–21.43) | 191.46 | 4,144 | 2 |
| AAC encode | 32 kHz stereo | 51.88 (51.74–52.67) | 78.95 | 448 | 1 |
| AAC decode | 32 kHz stereo | 36.31 (35.80–36.98) | 112.82 | 4,144 | 2 |
| AAC encode | 44.1 kHz mono | 22.66 (22.55–22.82) | 90.38 | 192 | 1 |
| AAC decode | 44.1 kHz mono | 19.73 (19.63–20.01) | 207.62 | 4,144 | 2 |
| AAC encode | 44.1 kHz stereo | 46.97 (46.90–47.15) | 87.21 | 352 | 1 |
| AAC decode | 44.1 kHz stereo | 33.72 (33.55–33.83) | 121.48 | 4,144 | 2 |
| AAC encode | 96 kHz mono | 14.80 (14.64–21.36) | 138.35 | 96 | 1 |
| AAC decode | 96 kHz mono | 15.06 (15.00–20.80) | 272.01 | 4,144 | 2 |
| AAC encode | 96 kHz stereo | 31.64 (31.60–31.67) | 129.45 | 160 | 1 |
| AAC decode | 96 kHz stereo | 26.81 (26.60–27.01) | 152.80 | 4,144 | 2 |
| Opus encode | 16 kHz mono | 109.20 (108.94–112.07) | 5.86 | 200 | 2 |
| Opus decode | 16 kHz mono | 26.08 (26.01–26.14) | 24.54 | 640 | 1 |
| Opus encode | 16 kHz stereo | 179.72 (179.43–180.22) | 7.12 | 376 | 2 |
| Opus decode | 16 kHz stereo | 38.86 (38.74–38.95) | 32.94 | 1,280 | 1 |
| Opus encode | 24 kHz mono | 108.74 (108.39–108.92) | 8.83 | 200 | 2 |
| Opus decode | 24 kHz mono | 26.94 (26.85–26.96) | 35.64 | 1,024 | 1 |
| Opus encode | 24 kHz stereo | 178.42 (178.12–178.62) | 10.76 | 376 | 2 |
| Opus decode | 24 kHz stereo | 39.42 (39.26–39.49) | 48.71 | 2,048 | 1 |

</details>

### AAC-LC encoder creation and teardown

Each operation creates and closes one 48 kHz encoder without processing any audio frames.

| Channels | µs/op (range) | B/op | allocs/op |
|---|---:|---:|---:|
| 1 | 7.10 (7.01–7.19) | 78,672 | 6 |
| 2 | 9.92 (9.75–10.24) | 121,680 | 6 |
| 6 | 32.87 (32.67–33.38) | 397,520 | 9 |

### FLAC file conversions

The source is the included 48 kHz stereo speech clip of about 0.85 s. With the OS file cache warm, each operation opens the input, processes the audio, writes a temporary file and renames it to the destination.

| Conversion | ms/file (range) | B/op | allocs/op |
|---|---:|---:|---:|
| PCM → FLAC | 3.17 (3.17–3.17) | 704,383 | 75 |
| FLAC → PCM | 1.91 (1.90–1.92) | 136,299 | 33 |
| ADTS AAC → FLAC | 5.71 (5.66–5.80) | 837,941 | 107 |
| FLAC → ADTS AAC | 4.65 (4.64–4.68) | 249,039 | 60 |
| Ogg Opus → FLAC | 4.79 (4.78–4.83) | 2,162,135 | 194 |
| FLAC → Ogg Opus | 6.40 (6.32–6.49) | 715,592 | 147 |

### AAC time per frame for one stream

Two processes on the same machine use `GOMAXPROCS=1` and `4` respectively. Each cell reports the median of five runs after warm-up. [Raw results](docs/aac-latency.txt) cover 48 kHz tones and the included stereo speech. Each frame represents 21.33 ms of audio. The benchmark times the encoding call and excludes input buffering, lookahead delay and playback.

| Input and mode | 1 logical CPU (µs/frame) | 4 logical CPUs (µs/frame) |
|---|---:|---:|
| Stereo tones, joint (default) | 43.56 | 43.71 |
| Stereo tones, independent | 43.30 | 36.77 |
| Stereo speech, joint (default) | 64.11 | 64.26 |
| Stereo speech, independent | 85.95 | 57.80 |
| 5.1 tones, default | 134.54 | 81.90 |

Independent coding divides the bitrate between the two channels and disables mid/side coding. Its effect depends on the input and available CPU cores. Three to six channels use parallel element processing when multiple logical CPUs are available.

```sh
for cpu in 1 4; do
  GOMAXPROCS="$cpu" CGO_ENABLED=0 go test ./api -run '^$' \
    -bench '^BenchmarkAACLatency$' -benchmem -benchtime=300ms -count 5 -cpu "$cpu"
done
```

### Parallel AAC-LC and HE-AAC decoding

The [parallel test](docs/aac-parallel.txt) runs a decoder per stereo stream, with eight logical CPUs. Throughput covers all streams combined. The [reference test](docs/reference.txt) measures a single core. HE-AAC frames contain 2,048 output samples per channel at 48 kHz, or 42.67 ms.

| Workload | Median | B/op | allocs/op |
|---|---:|---:|---:|
| AAC-LC × 1 | 31,373 frames/s | 4,144 | 2 |
| AAC-LC × 8 | 95,920 frames/s | 4,144 | 2 |
| AAC-LC × 32 | 90,645 frames/s | 4,144 | 2 |
| AAC-LC × 64 | 91,853 frames/s | 4,144 | 2 |
| HE-AAC v1 | 192.06 µs/frame | 0 | 0 |
| HE-AAC v2 | 205.22 µs/frame | 0 | 0 |

Each AAC clip below is decoded on a warm stream to a discard writer. LC uses a 41-frame speech clip. HE-AAC uses 73-frame tones. ALAC and Vorbis use the same speech input as the FLAC file tests, including file I/O.

| Input and operation | ms/clip | B/op | allocs/op |
|---|---:|---:|---:|
| AAC-LC → PCM | 1.490 | 48 | 1 |
| HE-AAC v1 → PCM | 14.116 | 48 | 1 |
| HE-AAC v2 → PCM | 14.990 | 48 | 1 |
| PCM → ALAC | 1.326 | 46,440 | 59 |
| ALAC → PCM | 1.733 | 135,371 | 90 |
| PCM → Vorbis | 2.498 | 48,848 | 122 |
| Vorbis → PCM | 3.279 | 626,667 | 758 |

### Reproduce the results

Run `bash scripts/benchmarks.sh` for all 67 cases, five times per case. To include the format, module, license, sample, race, fuzz, audio and player checks, run `bash scripts/verify-release.sh`. The latter also needs a C toolchain for the Go race detector and ffplay for virtual playback. Each script prints a new output directory. Neither overwrites the published results.

## Try the included speech samples

Run the commands from the repository root with Go 1.26.2 or later. The verification script also uses Bash, FFmpeg and ffprobe. The playback example uses ffplay.

```sh
# Verify conversions with the shipped samples in a temporary directory.
bash scripts/verify-audio-examples.sh

# Keep the results in an empty directory of your choice.
OUT="$(mktemp -d)"
bash scripts/verify-audio-examples.sh --out "$OUT"
```

Add `--player` to play through each result with ffplay and the SDL dummy audio device. The current suite runs 210 playback checks with the speakers silent. The verifier aligns speech waveforms per channel, checks levels, quiet-tail noise and duration, and probes speaker order from stereo to 5.1 with separate tones. For listening, open an output WAV or use the commands in `PLAYBACK.txt`.

The script runs the Go tests and verifies 156 speech conversions, 26 channel checks and [9 HE-AAC vectors](testdata/he/README.md). The results directory contains `input/`, `output/`, `bin/`, `logs/` and a `PLAYBACK.txt` file with commands you can copy. To regenerate the input audio, run `bash scripts/generate-audio-samples.sh "$OUT"` with a separate empty output directory.

Decode and play the included ADTS AAC file.

```sh
OUT="$(mktemp -d)"
CGO_ENABLED=0 go build -trimpath -o "$OUT/go-audiokit" ./demo
"$OUT/go-audiokit" -format aac -aactransport adts \
  -input testdata/audio/voice-48k.adts.aac -outformat pcm -output "$OUT/decoded.s16le"
ffplay -nodisp -autoexit -f s16le -sample_rate 48000 -ch_layout stereo "$OUT/decoded.s16le"
```

[Conversion and playback guide](demo/README.en.md) · [Verification script](scripts/verify-audio-examples.sh) · [Audio samples and provenance](testdata/audio/README.en.md) · [G.726 reference fixtures](g726/testdata/README.md)

## Supported file conversions

Each cell names the command-line tool for that input and output. A dash indicates that the repository has no direct file command for the pair.

| Input | Raw PCM | AAC-LC / ADTS | Ogg Opus | FLAC | WAV | Ogg Vorbis | ALAC | PCMA / PCMU | G.726 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PCM s16le | — | demo | demo | demo | demo | demo | demo | demo | demo² |
| PCM s24le | — | demo | demo | demo | demo | demo | demo | demo | — |
| G.711 A-law / µ-law | demo | demo | demo | demo | demo | demo | demo | demo¹ | demo² |
| G.726 (AAL2) | demo | demo | demo | demo | demo | demo | demo | demo | — |
| AAC (ADTS, LOAS, raw LATM) | demo | — | demo | demo | demo | demo | demo | demo | — |
| Ogg Opus | demo | demo | — | demo | demo | demo | demo | demo | — |
| FLAC | demo | demo | demo | — | demo | demo | demo | demo | demo² |
| WAV | demo | demo | demo | demo | — | demo | demo | demo | demo² |
| Ogg Vorbis | demo | demo | demo | demo | demo | — | demo | demo | demo² |
| ALAC (M4A) | demo | demo | demo | demo | demo | demo | — | demo | demo² |
| MP3 | demo | demo | demo | demo | demo | demo | demo | demo | — |

¹ `pcma` and `pcmu` can be converted to each other. Identical input and output formats are rejected. G.711 output keeps the decoded sample rate and channel count.

² G.726 output requires **8 kHz mono s16le** and a whole number of packed bytes. Raw G.726 input requires `-g726rate`. The CLI defaults to `32k` on output. FFmpeg 7 and 8 can attenuate raw 40 kbit/s streams. Use `-format g726 -g726rate 40k -outformat wav` for a listening copy.

Raw PCM and AAC support 1–6 channels. For 3–6 channels, PCM speaker order is front left, front right, center, optional LFE, then rear speakers. The fourth channel is back center for 4.0 and LFE for 5.1. Other destinations support mono or stereo within each codec’s rate limits.

- **AAC** file output uses AAC-LC in ADTS. The decoder detects ADTS and LOAS. Set `-aactransport latm` for raw LATM AudioMuxElements. Mono AAC decodes to stereo PCM. ADTS supports one raw block per frame. Main streams are limited to the LC tool subset without prediction.
- **Opus** uses Ogg for files. The Go API also supports individual raw Opus packets. The demo encodes at 48 kHz with 960 samples per channel per packet (20 ms) and resamples when needed.
- **FLAC** supports native mono and stereo streams at 16 and 24 bits. The PCM output preserves the bit depth. Conversion from FLAC to AAC or Opus uses 16-bit PCM.
- **WAV and ALAC** preserve 16- or 24-bit mono or stereo PCM. ALAC files use the MP4/M4A container.
- **Ogg Vorbis** encodes from 16- or 24-bit mono or stereo PCM and decodes to signed 16-bit PCM. The CLI names for the two Ogg codecs are `vorbis` and `opus`.
- **G.711 and G.726** use raw codewords. Select A-law or µ-law to match the input parameters. The G.726 examples use 8 kHz mono, 16, 24, 32 or 40 kbit/s, and AAL2 most-significant-bit-first packing. RTP G726 uses a different packing order.
- **MP3** is an input format. The decoder produces stereo PCM at the input sample rate. MP3 to PCMA or PCMU preserves that rate and stereo layout.
- **Raw PCM** uses signed little-endian samples interleaved by channel. Pass `-bitdepth 24` for s24le input. AAC, Opus and G.711 use the high 16 bits of 24-bit input samples. For playback, specify the actual sample rate, channel layout and bit depth. AAC can include encoder delay and whole-frame padding. Ogg Opus signals the valid sample range through pre-skip and the final granule position.

## Use the Go library

```sh
go get github.com/lalmax-pro/go-audiokit/api@latest
```

Use `api.NewAACPCMDecoder` to read ADTS or LOAS from an `io.Reader`. The constructor reads through the first decoded frame so `dec.Info()` can report the PCM layout. Read through EOF to collect the final samples. The caller owns the source and destination.

```go
import (
    "io"

    "github.com/lalmax-pro/go-audiokit/api"
)

func decodeAAC(src io.Reader, dst io.Writer) error {
    dec, err := api.NewAACPCMDecoder(src, api.AACDecoderConfig{Transport: api.AACTransportAuto})
    if err != nil {
        return err
    }
    defer dec.Close()
    _, err = io.Copy(dst, dec)
    return err
}
```

| Task | API or package |
|---|---|
| Decode a complete AAC stream | `api.DecodeAAC` or `api.NewAACDecoder`. Use `api.AACDecoderDecodeAll` for PCM and metadata |
| Decode AAC in successive chunks | `api.NewAACStreamDecoder`. Call `DecodeChunk` as bytes arrive and `Flush` at the end |
| Decode a raw Opus packet | `api.DecodeOpusPacket`. For consecutive packets in the same stream, reuse a decoder created with `api.NewOpusDecoder` and pass one packet per call |
| Decode Ogg Opus | `api.NewOggOpusPCMDecoder` for a PCM reader or `api.NewOggOpusDecoder` for chunks |
| In-memory 16-bit PCM to AAC | `api.NewPCMToAACEncoder`. Call `Flush` at the end to collect buffered output |
| In-memory 16-bit PCM to G.711 | `api.EncodeG711` for one call or `api.NewG711Encoder` for chunks. Choose `"alaw"` or `"ulaw"` |
| G.711, G.726 or raw Opus packets to AAC | `api.NewG711ToAACEncoder`, `NewG726ToAACEncoder`, `NewOpusToAACEncoder` |
| PCM to raw Opus packets | `api.NewPCMToOpusEncoder` |
| PCM to and from FLAC | `api.NewFLACEncoder`, `api.NewFLACDecoder`, `api.PCMToFLAC`, `api.FLACToPCM` |
| AAC or Ogg Opus to and from FLAC | `api.AACToFLAC`, `api.OggOpusToFLAC`, `api.FLACToAAC`, `api.FLACToOggOpus` |
| PCM to and from WAV | `api.NewWAVEncoder`, `api.NewWAVDecoder`, `api.PCMToWAV` |
| PCM to and from Ogg Vorbis or ALAC | `api.NewOggVorbisDecoder`, `api.PCMToOggVorbis`, `api.NewALACDecoder`, `api.PCMToALAC` |
| MP3 to PCM | `api.NewMP3Decoder`, `api.MP3ToPCM`, `api.DecodeFile` |
| MP3 to AAC, PCMA or PCMU | `api.MP3ToAAC`, `api.MP3ToG711`, `api.MP3ToAACBytes`, `MP3ToPCMABytes`, `MP3ToPCMUBytes` |
| Raw G.726 and G.711 codewords | [g726](g726), [g711](g711) |

`api.TranscodeFileWithInfo` reports the decoded PCM layout and actual input frames per channel before encoding. File conversions reject identical files and hard links. They stage output beside the destination and replace it on success. For G.726 input or output, set a codeword width, for example `api.FileConfig{G726Bits: g726.Bits4}`. For headerless G.711 input, pass the rate and channels in `FileConfig.PCM`. The default is 8 kHz mono.

Use `api.TranscodeFile` with `api.FileConfig` for file-to-file conversions. For example, call `api.TranscodeFile("input.m4a", "output.wav", api.FormatALAC, api.FormatWAV, api.FileConfig{})`. To decode a file to raw PCM with default settings, call `api.DecodeFile("input.aac", "output.pcm", api.FormatAAC)`. The Ogg Vorbis and ALAC readers accept a random-access source and its byte length. WAV and ALAC writers need a seekable output to finalize the container.

Use `api.EncodeFile` for raw PCM files. Set the sample rate, channel count, and bit depth with `api.PCMConfig`. The bit depth defaults to 16. For example, call `api.EncodeFile("input.pcm", "output.aac", api.FormatAAC, api.PCMConfig{SampleRate: 48000, Channels: 2})`. For G.711 output, select `api.FormatPCMA` or `api.FormatPCMU`. With `TranscodeFile`, pass raw PCM options in `FileConfig.PCM` and AAC input options in `FileConfig.AAC`.

The PCM readers for AAC, Ogg Opus, WAV, FLAC, MP3, Ogg Vorbis, and ALAC share `PCMDecoder` and `PCMInfo`. Use `FormatPCMA` and `FormatPCMU` for G.711.

For independent stereo use `api.NewPCMToAACEncoderWithOptions(48000, 2, 16, api.AACEncodeOptions{IndependentStereo: true})`. File conversions use `FileConfig.AACOutput.IndependentStereo`. The CLI accepts `-aac-independent-stereo`. The default is joint stereo. To reuse output storage after consuming its contents, call `enc.AppendEncode(dst[:0], input)` with separate input and output buffers.

Use one decoder per AAC stream. Independent streams can decode concurrently. For known low-rate AAC-LC, such as 8 kHz audio, set `api.AACDecoderConfig{DisableImplicitSBR: true}` to preserve the original rate. LC up to 24 kHz defaults to linear 2× interpolation. Dual-rate HE-AAC v1/v2 uses SBR to restore high frequencies. Version 2 also reconstructs stereo from the mono core. Decode failures include the frame index and the error returned for that call.

AAC `DecodeResult.Samples` and the count returned by Opus `DecodeToPCM16` both report samples per channel. For s16le PCM with a fixed sample rate and channel count, divide that count by the sample rate to get the duration in seconds. Multiply it by the channel count and by two to get the byte length.

For G.726 to AAC, `api.NewG726ToAACEncoder` takes a `g726.BitsPerSample` value. Use `g726.Bits4` for 32 kbit/s input. For G.711 to AAC, pass `"alaw"` or `"ulaw"` to `api.NewG711ToAACEncoder`. Use `api.NewG711EncoderWithConfig` and `api.G711EncoderConfig` to resample or downmix stereo to mono when encoding PCM to G.711.

`PCMToOpusEncoder.EncodeTo` calls back once per packet. The packet is valid during the callback. Copy it to retain it, and avoid reentering the encoder from the callback. `OpusDecoder.DecodeToPCM16` writes interleaved PCM into a reusable buffer. If the packet duration is unknown, reserve 120 ms per channel at the configured sample rate. For AAC, `DecodeChunkFunc` and `DecodeChunkToWriter` avoid an extra output copy. Use `DecodeChunk` when you need an owned result.

Call `Flush` and write its result after streaming AAC, raw Opus or G.711 encoding or a chunked AAC decode. For G.711 this collects pending resampled audio and detects partial PCM frames. Raw Opus `Flush` pads the final frame. When muxing Ogg yourself, use `FlushWithLookahead` and trim to the valid sample count. `OggOpusWriter.Close()` handles both steps. Check its return value.

## Development and verification

```sh
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=1 go test -race -count=1 ./...
bash scripts/verify-audio-examples.sh --player
```

The race detector requires a supported platform and a C toolchain. Library builds and the audio verification script use pure Go. The [benchmarks](#benchmarks) run separately to keep playback and the race detector out of the timings.

[File conversions](demo/README.en.md) · [AAC comparison with FFmpeg](docs/aac-decode-to-pcm.en.md) · [Encoder architecture](encoder/ARCHITECTURE.md) · [MP3 API](encoder/MP3_SUPPORT.md) · [License](LICENSE)

Original project code uses [MIT](LICENSE). The project implements its AAC codec in Go. Some [HE-AAC numerical tables](docs/aac-parameters.md) are distributed under Apache-2.0. See [third-party notices](THIRD_PARTY_NOTICES.md) for component licenses, sample sources and the G.711 and G.726 specifications.
