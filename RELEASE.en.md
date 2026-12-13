# Go AudioKit v0.1.0

December 13, 2026 · First release · [中文](RELEASE.md) · [Go API](README.en.md) · [CLI](demo/README.en.md)

Go AudioKit is a pure Go library for audio encoding, decoding, transcoding and resampling. Process frames with `github.com/lalmax-pro/go-audiokit/api` or convert files with the CLI. Builds require no CGO.

## Play the bundled sample

From the extracted directory containing `go.mod`, run these commands with Go 1.26.2 or later. The first build downloads Go modules unless they are already cached.

```sh
CGO_ENABLED=0 go build -trimpath -o go-audiokit ./demo
./go-audiokit -format aac -input testdata/he/tone48-v2.adts -outformat wav -output tone.wav
```

Open `tone.wav` in an audio player. The HE-AAC v2 sample decodes to stereo at 48 kHz with 149,504 samples per channel, or about 3.11 seconds.

## Format support

- Encode and decode AAC-LC. Decode dual-rate HE-AAC v1/v2 with SBR high-frequency reconstruction and parametric stereo for v2.
- Other formats include Opus, FLAC, ALAC, Ogg Vorbis, WAV/PCM, G.711 and G.726. MP3 supports decoding only. The [CLI guide](demo/README.en.md) lists input and output options by format.
- HE-AAC encoding, single-rate SBR, 960-sample AAC frames and inputs that require a PCE to specify channel layout are unsupported. When encoding AAC in chunks, call `Flush` and write the remaining bytes. Account for encoder delay and final frame padding when trimming.

## Verification and performance

Checks passed for 156 speech conversions, 26 channel probes and [nine HE-AAC reference streams](testdata/he/README.md). All 210 ffplay checks reached the end of playback using the SDL dummy audio driver. Automated checks cover decoding, waveforms, channels and duration. Assess listening quality on the target device.

The [benchmark CSV](https://github.com/lalmax-pro/go-audiokit/blob/v0.1.0/docs/benchmark-summary.csv) covers 67 cases with five runs each on an Apple M3 running macOS 15.5 and Go 1.26.2 with CGO disabled. The table shows median single-core times per frame for 48 kHz test tones. The CSV includes `GOMAXPROCS`, timings in nanoseconds, heap allocations and the raw data file for each case. Blank cells indicate unreported metrics.

| Operation | Samples per channel | Time |
|---|---:|---:|
| AAC-LC stereo encode | 1,024 | 43.60 µs |
| AAC-LC stereo decode | 1,024 | 32.19 µs |
| HE-AAC v1 decode | 2,048 | 192.06 µs |
| HE-AAC v2 decode | 2,048 | 205.22 µs |

Run `bash scripts/benchmarks.sh` to repeat the benchmarks. The full suite, `bash scripts/verify-release.sh`, requires Bash, FFmpeg, ffprobe, ffplay and a C toolchain for the Go race detector.

## Licensing

Original project code uses the [MIT license](LICENSE). Selected HE-AAC numerical tables use Apache-2.0. See the [third-party notices](THIRD_PARTY_NOTICES.md) for the origins, licenses and notices of dependencies and audio samples.
