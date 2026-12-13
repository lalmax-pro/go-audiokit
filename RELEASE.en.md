# Go AudioKit v0.2.0

December 13, 2026 · [中文](RELEASE.md) · [Go API](README.en.md) · [CLI](demo/README.en.md)

This release accelerates AAC-LC and HE-AAC with Go assembly while keeping the public Go API and the Go 1.26.2 minimum. Builds require no CGO or experimental flags.

```sh
go get github.com/lalmax-pro/go-audiokit/api@v0.2.0
```

## What changed

- ARM64 uses NEON for AAC windowing and the shared FFT. AMD64 uses SSE2 for windowing and selects AVX2 for the FFT when available, falling back to SSE2. Other architectures use Go. Use `-tags=purego` to select this project's generic kernels.
- The encoder reuses PCM buffers, skips silent bands and caches bit costs. The decoder combines long-window overlap operations and rotates the HE-AAC synthesis history.
- Integer downsampling to mono processes four outputs together. This benefits conversions such as 48 kHz stereo PCM to 8 kHz G.711.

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

### Apple M3 · macOS 15.5 · Go 1.26.2

The [extended AAC tests](docs/aac-extended.csv) alternate versions over five runs. Each row is the median time per 48 kHz stereo frame with one logical CPU, 500 ms per run and CGO disabled.

| Operation | v0.1.0 | v0.2.0 | Time saved |
|---|---:|---:|---:|
| AAC-LC encode | 43.64 µs | 32.39 µs | 25.77% |
| AAC-LC decode | 32.18 µs | 25.56 µs | 20.57% |
| HE-AAC v1 decode | 193.40 µs | 149.83 µs | 22.52% |
| HE-AAC v2 decode | 207.36 µs | 170.11 µs | 17.96% |

The [67-case comparison](docs/benchmark-v0.1.0.csv) includes individual timings. Eight-stream decoding was sensitive to the test duration. Throughput fell 15.65% over 300 ms and rose 56.76% over 1 s. Measure on your target host before sizing a deployment.

### Intel Xeon Platinum 8573C · Linux AMD64 · Go 1.26.2

[GitHub Actions](https://github.com/lalmax-pro/go-audiokit/actions/runs/49071025418) ran the native SSE2 and AVX2 tests and checked the portable fallback. The [AMD64 measurements](docs/aac-amd64.csv) use the default optimized build with AVX2, one logical CPU and five alternating 500 ms runs per version. Values are median times per frame.

| Operation | v0.1.0 | v0.2.0 | Time saved |
|---|---:|---:|---:|
| AAC-LC encode | 46.61 µs | 31.92 µs | 31.52% |
| AAC-LC decode | 36.83 µs | 25.73 µs | 30.13% |
| AAC-LC speech encode | 79.32 µs | 48.44 µs | 38.94% |
| HE-AAC v1 decode | 202.92 µs | 148.51 µs | 26.81% |
| HE-AAC v2 decode | 207.02 µs | 163.48 µs | 21.03% |

Run `bash scripts/benchmarks.sh` to repeat the benchmarks. The full suite, `bash scripts/verify-release.sh`, requires Bash, FFmpeg, ffprobe, ffplay and a C toolchain for the Go race detector.

## Licensing

Original project code uses the [MIT license](LICENSE). Selected HE-AAC numerical tables use Apache-2.0. See the [third-party notices](THIRD_PARTY_NOTICES.md) for the origins, licenses and notices of dependencies and audio samples.
