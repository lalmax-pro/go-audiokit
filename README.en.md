# Go AudioKit

[Chinese version](README.md) · [Go API](#use-the-go-library) · [CLI examples](demo/README.en.md) · [Benchmark results](#benchmarks) · [Release notes](RELEASE.en.md) · [Benchmarks CSV](docs/benchmark-summary.csv) · [v0.1.0 comparison](docs/benchmark-v0.1.0.csv)

Go AudioKit is a Go library for audio transcoding, encoding, decoding and resampling. It supports AAC-LC encoding and decoding, HE-AAC v1/v2 decoding, Opus, FLAC, Ogg Vorbis, ALAC, WAV/PCM, G.711 and G.726, plus MP3 decoding. Use the Go APIs for streaming audio or the included command-line tools for files. The library builds with `CGO_ENABLED=0`.

## AAC acceleration and Go versions

The minimum version remains Go 1.26.2. The default build selects an implementation automatically. It requires no CGO, custom build flags or experimental APIs.

| Architecture | AAC window and fold | FFT shared by AAC, HE-AAC and Vorbis |
|---|---|---|
| ARM64 | NEON | NEON |
| AMD64 | SSE2 | AVX2 when available, otherwise SSE2 |
| Other | Go | Go |

Run `go test -tags=purego ./...` to exercise this project's generic Go paths. Third-party packages may have their own SIMD controls. To isolate the transform, run `go test ./internal/mdct -run '^$' -bench BenchmarkCosine -benchmem -cpu 1 -count 5` and repeat with `-tags=purego`.

To evaluate toolchain changes, repeat the benchmarks with [Go 1.27](https://go.dev/doc/go1.27) on the same hardware and inputs. It extends ARM64 SIMD support. The experimental `simd` and `simd/archsimd` APIs still require `GOEXPERIMENT=simd`. These kernels use Go assembly, so upgrading the toolchain does not automatically select those APIs.

## Benchmarks

Measured on December 13, 2026 on an 8-core Apple M3 running macOS 15.5 (arm64), Go 1.26.2, `CGO_ENABLED=0` and `GOMAXPROCS=1`. The [raw results](docs/benchmarks.txt) cover 44 general cases. Latency, parallel and reference tests bring the total to 67 cases, with five runs each. Each column reports its median. Timing ranges show the minimum and maximum. `B/op` measures cumulative heap bytes allocated per operation. Resident memory may differ. The [v0.1.0 comparison](docs/benchmark-v0.1.0.csv) uses fresh runs of both versions on the same machine, alternating execution order each round. Positive time reductions indicate faster processing.

Several 300 ms runs varied substantially, particularly HE-AAC v1 and eight-stream decoding. The [extended AAC comparison](docs/aac-extended.csv) uses 500 ms per single-core case and 1 s per concurrent case, with five alternating runs per version. Use these alongside the full results when evaluating performance.

Native Linux AMD64 results on an Intel Xeon Platinum 8573C are in the [release notes](RELEASE.en.md) and [five-run CSV](docs/aac-amd64.csv).

### Per-frame encoding and decoding

AAC, Opus and G.711 use 16-bit PCM test signals on warm streams. AAC uses 1,024 samples per channel per frame. Mono AAC decodes to stereo. Opus uses 20 ms packets at the listed PCM input rate for encoding or output rate for decoding. G.711 uses 20 ms blocks. The downmix and resampling cases include encoding. G.726 uses 160-sample speech blocks from the repository. Throughput counts PCM bytes consumed or produced.

| Operation | Rate and channels | µs/frame (range) | PCM MB/s | B/op | allocs/op |
|---|---|---:|---:|---:|---:|
| AAC encode | 48 kHz mono | 21.73 (16.03–31.00) | 94.25 | 176 | 1 |
| AAC decode | 48 kHz mono | 19.00 (15.85–29.45) | 215.54 | 4,144 | 2 |
| AAC encode | 48 kHz stereo | 32.62 (32.55–63.95) | 125.58 | 288 | 1 |
| AAC decode | 48 kHz stereo | 26.08 (25.93–61.59) | 157.07 | 4,144 | 2 |
| Opus encode | 48 kHz mono | 60.44 (54.48–121.22) | 31.77 | 200 | 2 |
| Opus decode | 48 kHz mono | 28.74 (28.54–48.68) | 66.80 | 2,048 | 1 |
| Opus encode | 48 kHz stereo | 127.24 (114.07–232.36) | 30.18 | 377 | 2 |
| Opus decode | 48 kHz stereo | 39.06 (38.84–153.94) | 98.31 | 4,096 | 1 |
| PCMA encode | 8 kHz mono | 0.343 (0.333–1.009) | 932.49 | 160 | 1 |
| PCMA decode | 8 kHz mono | 0.326 (0.319–0.654) | 980.78 | 320 | 1 |
| PCMA downmix, resample and encode | 48 kHz stereo → 8 kHz mono | 23.53 (23.35–53.17) | 163.17 | 160 | 1 |
| PCMU encode | 8 kHz mono | 0.343 (0.334–0.671) | 932.86 | 160 | 1 |
| PCMU decode | 8 kHz mono | 0.320 (0.318–0.463) | 1,001.27 | 320 | 1 |
| PCMU downmix, resample and encode | 48 kHz stereo → 8 kHz mono | 23.43 (23.40–46.76) | 163.88 | 160 | 1 |
| G.726 decode | 8 kHz mono, 32 kbit/s | 9.77 (9.75–18.90) | 32.75 | 0 | 0 |

<details>
<summary>AAC and Opus at other sample rates (20 cases)</summary>

| Operation | Rate and channels | µs/frame (range) | PCM MB/s | B/op | allocs/op |
|---|---|---:|---:|---:|---:|
| AAC encode | 32 kHz mono | 23.70 (20.17–35.01) | 86.41 | 256 | 1 |
| AAC decode | 32 kHz mono | 19.08 (18.37–38.27) | 214.70 | 4,144 | 2 |
| AAC encode | 32 kHz stereo | 40.79 (40.58–65.27) | 100.41 | 448 | 1 |
| AAC decode | 32 kHz stereo | 30.12 (29.55–43.62) | 136.00 | 4,144 | 2 |
| AAC encode | 44.1 kHz mono | 17.37 (17.26–45.75) | 117.92 | 192 | 1 |
| AAC decode | 44.1 kHz mono | 17.02 (16.78–63.06) | 240.65 | 4,144 | 2 |
| AAC encode | 44.1 kHz stereo | 35.77 (35.61–58.90) | 114.52 | 352 | 1 |
| AAC decode | 44.1 kHz stereo | 27.60 (27.31–41.59) | 148.39 | 4,144 | 2 |
| AAC encode | 96 kHz mono | 10.54 (10.46–65.06) | 194.25 | 96 | 1 |
| AAC decode | 96 kHz mono | 13.00 (12.02–33.50) | 314.98 | 4,144 | 2 |
| AAC encode | 96 kHz stereo | 22.06 (21.96–77.88) | 185.68 | 160 | 1 |
| AAC decode | 96 kHz stereo | 21.36 (20.52–77.73) | 191.79 | 4,144 | 2 |
| Opus encode | 16 kHz mono | 111.06 (109.79–199.63) | 5.76 | 200 | 2 |
| Opus decode | 16 kHz mono | 27.07 (26.19–47.39) | 23.64 | 640 | 1 |
| Opus encode | 16 kHz stereo | 181.71 (180.73–368.16) | 7.04 | 376 | 2 |
| Opus decode | 16 kHz stereo | 39.34 (39.20–55.34) | 32.54 | 1,280 | 1 |
| Opus encode | 24 kHz mono | 109.72 (108.43–214.38) | 8.75 | 200 | 2 |
| Opus decode | 24 kHz mono | 30.91 (27.10–55.90) | 31.06 | 1,024 | 1 |
| Opus encode | 24 kHz stereo | 180.86 (178.45–386.76) | 10.62 | 376 | 2 |
| Opus decode | 24 kHz stereo | 40.12 (39.77–85.35) | 47.86 | 2,048 | 1 |

</details>

### AAC-LC encoder creation and teardown

Each operation creates and closes one 48 kHz encoder without processing any audio frames.

| Channels | µs/op (range) | B/op | allocs/op |
|---|---:|---:|---:|
| 1 | 5.20 (4.97–7.17) | 60,880 | 6 |
| 2 | 8.10 (7.96–9.92) | 103,888 | 6 |
| 6 | 30.93 (25.27–47.09) | 331,984 | 9 |

### FLAC file conversions

The source is the included 48 kHz stereo speech clip of about 0.85 s. With the OS file cache warm, each operation opens the input, processes the audio, writes a temporary file and renames it to the destination.

| Conversion | ms/file (range) | B/op | allocs/op |
|---|---:|---:|---:|
| PCM → FLAC | 3.30 (3.21–6.65) | 704,384 | 75 |
| FLAC → PCM | 1.95 (1.94–5.83) | 136,271 | 33 |
| ADTS AAC → FLAC | 5.64 (5.49–21.29) | 837,944 | 107 |
| FLAC → ADTS AAC | 4.06 (3.78–7.92) | 231,248 | 60 |
| Ogg Opus → FLAC | 5.10 (4.80–9.71) | 2,162,135 | 194 |
| FLAC → Ogg Opus | 6.71 (6.61–10.89) | 715,592 | 147 |

### AAC time per frame for one stream

Two processes on the same machine use `GOMAXPROCS=1` and `4` respectively. Each cell reports the median of five runs after warm-up. [Raw results](docs/aac-latency.txt) cover 48 kHz tones and the included stereo speech. Each frame represents 21.33 ms of audio. The benchmark times the encoding call and excludes input buffering, lookahead delay and playback.

| Input and mode | 1 logical CPU (µs/frame) | 4 logical CPUs (µs/frame) |
|---|---:|---:|
| Stereo tones, joint (default) | 32.66 | 32.72 |
| Stereo tones, independent | 32.19 | 30.08 |
| Stereo speech, joint (default) | 40.25 | 40.03 |
| Stereo speech, independent | 55.90 | 40.52 |
| 5.1 tones, default | 102.64 | 72.45 |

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
| AAC-LC × 1 | 32,352 frames/s | 4,144 | 2 |
| AAC-LC × 8 | 67,690 frames/s | 4,144 | 2 |
| AAC-LC × 32 | 96,402 frames/s | 4,144 | 2 |
| AAC-LC × 64 | 86,814 frames/s | 4,144 | 2 |
| HE-AAC v1 | 150.13 µs/frame | 0 | 0 |
| HE-AAC v2 | 172.12 µs/frame | 0 | 0 |

Each AAC clip below is decoded on a warm stream to a discard writer. LC uses a 41-frame speech clip. HE-AAC uses 73-frame tones. ALAC and Vorbis use the same speech input as the FLAC file tests, including file I/O.

| Input and operation | ms/clip | B/op | allocs/op |
|---|---:|---:|---:|
| AAC-LC → PCM | 1.333 | 48 | 1 |
| HE-AAC v1 → PCM | 11.105 | 48 | 1 |
| HE-AAC v2 → PCM | 12.584 | 48 | 1 |
| PCM → ALAC | 1.373 | 46,440 | 59 |
| ALAC → PCM | 1.840 | 135,345 | 90 |
| PCM → Vorbis | 2.772 | 48,848 | 122 |
| Vorbis → PCM | 3.435 | 626,667 | 758 |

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

The race detector requires a supported platform and a C toolchain. The library and audio verification script build with CGO disabled. The [benchmarks](#benchmarks) run separately to keep playback and the race detector out of the timings.

[File conversions](demo/README.en.md) · [AAC comparison with FFmpeg](docs/aac-decode-to-pcm.en.md) · [Encoder architecture](encoder/ARCHITECTURE.md) · [MP3 API](encoder/MP3_SUPPORT.md) · [License](LICENSE)

Original project code uses [MIT](LICENSE). The project implements its AAC codec in Go. Some [HE-AAC numerical tables](docs/aac-parameters.md) are distributed under Apache-2.0. See [third-party notices](THIRD_PARTY_NOTICES.md) for component licenses, sample sources and the G.711 and G.726 specifications.
