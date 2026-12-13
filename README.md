# Go AudioKit

[English](README.en.md) · [Go API](#作为-go-库使用) · [命令行示例](demo/README.md) · [Benchmark 结果](#benchmark) · [发布说明](RELEASE.md) · [基准汇总 CSV](docs/benchmark-summary.csv) · [与 v0.1.0 对比](docs/benchmark-v0.1.0.csv)

Go AudioKit 是一个 Go 音频转码、编解码与重采样库，无需 CGO。支持 AAC-LC 编解码、HE-AAC v1/v2 解码、Opus、FLAC、Ogg Vorbis、ALAC、WAV/PCM、G.711、G.726 和 MP3 解码。可以用 Go API 逐帧处理音频，也可以用命令行工具转换文件。

## AAC 加速与 Go 版本

最低版本保持 Go 1.26.2。常规构建自动选择下列实现，无需 CGO、额外编译参数或实验性 API。

| 架构 | AAC 加窗与折叠 | AAC、HE-AAC 和 Vorbis 共用的 FFT |
|---|---|---|
| ARM64 | NEON | NEON |
| AMD64 | SSE2 | 支持 AVX2 时自动选择 AVX2，否则使用 SSE2 |
| 其他架构 | Go | Go |

用 `go test -tags=purego ./...` 可验证本项目的通用 Go 路径。第三方库可能有各自的 SIMD 开关。用 `go test ./internal/mdct -run '^$' -bench BenchmarkCosine -benchmem -cpu 1 -count 5` 测量变换，再加 `-tags=purego` 重测，即可单独比较变换内核。

评估新工具链时，可在相同硬件和输入上用 [Go 1.27](https://go.dev/doc/go1.27) 复测。它扩展了 ARM64 SIMD 支持，`simd` 和 `simd/archsimd` 仍需 `GOEXPERIMENT=simd`。这里的加速使用 Go 汇编，升级工具链不会自动切换到这些实验性 API。

## Benchmark

2026-12-13 实测，Apple M3（8 核）、macOS 15.5（arm64）、Go 1.26.2，`CGO_ENABLED=0`，`GOMAXPROCS=1`。[原始数据](docs/benchmarks.txt)包含 44 项常规测试，加上后文的延迟、并发和参考流测试共 67 项，每项 5 轮。各列取中位数，耗时括号内为最小值至最大值。`B/op` 表示每次操作的累计堆分配量，不能由此推算常驻内存。 [v0.1.0 对比表](docs/benchmark-v0.1.0.csv)在同一台机器上重新测量两个版本，每轮交换运行顺序。耗时降幅为正表示处理更快。

部分 300 ms 测试波动较大，尤其是 HE-AAC v1 和 8 路并发解码。[AAC 延长复测](docs/aac-extended.csv)将单核和并发项目的计时分别延长至 500 ms 和 1 秒，两版各交替测量 5 轮。评估性能时可与完整结果一起查看。

Linux AMD64 在 Intel Xeon Platinum 8573C 上的原生实测见[发布说明](RELEASE.md)和 [5 轮对比数据](docs/aac-amd64.csv)。

### 单帧编码与解码

AAC、Opus 和 G.711 使用 16 位 PCM 测试信号，计时前已预热。AAC 每帧每声道 1,024 个样本，单声道 AAC 解码输出双声道。Opus 每包 20 ms，表中采样率指编码输入或解码输出的 PCM 采样率。G.711 每块 20 ms，混音重采样一项包含编码。G.726 使用仓库中的语音样本，每块 160 个样本。吞吐量按编码读入或解码输出的 PCM 字节数计算。

| 操作 | 采样率与声道 | µs/帧（范围） | PCM MB/s | B/op | allocs/op |
|---|---|---:|---:|---:|---:|
| AAC 编码 | 48 kHz 单声道 | 21.73 (16.03–31.00) | 94.25 | 176 | 1 |
| AAC 解码 | 48 kHz 单声道 | 19.00 (15.85–29.45) | 215.54 | 4,144 | 2 |
| AAC 编码 | 48 kHz 双声道 | 32.62 (32.55–63.95) | 125.58 | 288 | 1 |
| AAC 解码 | 48 kHz 双声道 | 26.08 (25.93–61.59) | 157.07 | 4,144 | 2 |
| Opus 编码 | 48 kHz 单声道 | 60.44 (54.48–121.22) | 31.77 | 200 | 2 |
| Opus 解码 | 48 kHz 单声道 | 28.74 (28.54–48.68) | 66.80 | 2,048 | 1 |
| Opus 编码 | 48 kHz 双声道 | 127.24 (114.07–232.36) | 30.18 | 377 | 2 |
| Opus 解码 | 48 kHz 双声道 | 39.06 (38.84–153.94) | 98.31 | 4,096 | 1 |
| PCMA 编码 | 8 kHz 单声道 | 0.343 (0.333–1.009) | 932.49 | 160 | 1 |
| PCMA 解码 | 8 kHz 单声道 | 0.326 (0.319–0.654) | 980.78 | 320 | 1 |
| PCMA 混音重采样编码 | 48 kHz 双声道 → 8 kHz 单声道 | 23.53 (23.35–53.17) | 163.17 | 160 | 1 |
| PCMU 编码 | 8 kHz 单声道 | 0.343 (0.334–0.671) | 932.86 | 160 | 1 |
| PCMU 解码 | 8 kHz 单声道 | 0.320 (0.318–0.463) | 1,001.27 | 320 | 1 |
| PCMU 混音重采样编码 | 48 kHz 双声道 → 8 kHz 单声道 | 23.43 (23.40–46.76) | 163.88 | 160 | 1 |
| G.726 解码 | 8 kHz 单声道，32 kbit/s | 9.77 (9.75–18.90) | 32.75 | 0 | 0 |

<details>
<summary>其他采样率下的 AAC 和 Opus（20 项）</summary>

| 操作 | 采样率与声道 | µs/帧（范围） | PCM MB/s | B/op | allocs/op |
|---|---|---:|---:|---:|---:|
| AAC 编码 | 32 kHz 单声道 | 23.70 (20.17–35.01) | 86.41 | 256 | 1 |
| AAC 解码 | 32 kHz 单声道 | 19.08 (18.37–38.27) | 214.70 | 4,144 | 2 |
| AAC 编码 | 32 kHz 双声道 | 40.79 (40.58–65.27) | 100.41 | 448 | 1 |
| AAC 解码 | 32 kHz 双声道 | 30.12 (29.55–43.62) | 136.00 | 4,144 | 2 |
| AAC 编码 | 44.1 kHz 单声道 | 17.37 (17.26–45.75) | 117.92 | 192 | 1 |
| AAC 解码 | 44.1 kHz 单声道 | 17.02 (16.78–63.06) | 240.65 | 4,144 | 2 |
| AAC 编码 | 44.1 kHz 双声道 | 35.77 (35.61–58.90) | 114.52 | 352 | 1 |
| AAC 解码 | 44.1 kHz 双声道 | 27.60 (27.31–41.59) | 148.39 | 4,144 | 2 |
| AAC 编码 | 96 kHz 单声道 | 10.54 (10.46–65.06) | 194.25 | 96 | 1 |
| AAC 解码 | 96 kHz 单声道 | 13.00 (12.02–33.50) | 314.98 | 4,144 | 2 |
| AAC 编码 | 96 kHz 双声道 | 22.06 (21.96–77.88) | 185.68 | 160 | 1 |
| AAC 解码 | 96 kHz 双声道 | 21.36 (20.52–77.73) | 191.79 | 4,144 | 2 |
| Opus 编码 | 16 kHz 单声道 | 111.06 (109.79–199.63) | 5.76 | 200 | 2 |
| Opus 解码 | 16 kHz 单声道 | 27.07 (26.19–47.39) | 23.64 | 640 | 1 |
| Opus 编码 | 16 kHz 双声道 | 181.71 (180.73–368.16) | 7.04 | 376 | 2 |
| Opus 解码 | 16 kHz 双声道 | 39.34 (39.20–55.34) | 32.54 | 1,280 | 1 |
| Opus 编码 | 24 kHz 单声道 | 109.72 (108.43–214.38) | 8.75 | 200 | 2 |
| Opus 解码 | 24 kHz 单声道 | 30.91 (27.10–55.90) | 31.06 | 1,024 | 1 |
| Opus 编码 | 24 kHz 双声道 | 180.86 (178.45–386.76) | 10.62 | 376 | 2 |
| Opus 解码 | 24 kHz 双声道 | 40.12 (39.77–85.35) | 47.86 | 2,048 | 1 |

</details>

### AAC-LC 编码器创建与关闭

每次操作创建并关闭一个 48 kHz 编码器，不处理音频帧。

| 声道数 | µs/次（范围） | B/op | allocs/op |
|---|---:|---:|---:|
| 1 | 5.20 (4.97–7.17) | 60,880 | 6 |
| 2 | 8.10 (7.96–9.92) | 103,888 | 6 |
| 6 | 30.93 (25.27–47.09) | 331,984 | 9 |

### FLAC 文件转换

使用仓库中约 0.85 秒的 48 kHz 双声道人声。预热系统文件缓存后，计时涵盖打开输入、编解码、写入临时文件和重命名提交。

| 转换 | ms/文件（范围） | B/op | allocs/op |
|---|---:|---:|---:|
| PCM → FLAC | 3.30 (3.21–6.65) | 704,384 | 75 |
| FLAC → PCM | 1.95 (1.94–5.83) | 136,271 | 33 |
| ADTS AAC → FLAC | 5.64 (5.49–21.29) | 837,944 | 107 |
| FLAC → ADTS AAC | 4.06 (3.78–7.92) | 231,248 | 60 |
| Ogg Opus → FLAC | 5.10 (4.80–9.71) | 2,162,135 | 194 |
| FLAC → Ogg Opus | 6.71 (6.61–10.89) | 715,592 | 147 |

### AAC 单条流的编码耗时

使用同一台机器，以 `GOMAXPROCS=1` 和 `4` 分别启动测试进程，预热后每项取 5 轮中位数。[原始数据](docs/aac-latency.txt)包含 48 kHz 测试音和仓库双声道人声。每帧音频长 21.33 ms。表中只计编码调用的耗时，不含等待输入、前瞻缓冲或播放器延迟。

| 输入与编码方式 | 1 个逻辑核（µs/帧） | 4 个逻辑核（µs/帧） |
|---|---:|---:|
| 双声道测试音，默认联合编码 | 32.66 | 32.72 |
| 双声道测试音，独立编码 | 32.19 | 30.08 |
| 双声道人声，默认联合编码 | 40.25 | 40.03 |
| 双声道人声，独立编码 | 55.90 | 40.52 |
| 5.1 测试音，默认设置 | 102.64 | 72.45 |

独立编码在左右声道之间平分码率，关闭中侧立体声编码。性能收益取决于输入和逻辑核数量。3～6 声道在多核条件下可并行处理各组声道。

```sh
for cpu in 1 4; do
  GOMAXPROCS="$cpu" CGO_ENABLED=0 go test ./api -run '^$' \
    -bench '^BenchmarkAACLatency$' -benchmem -benchtime=300ms -count 5 -cpu "$cpu"
done
```

### AAC-LC 多路并发与 HE-AAC 解码

[并发测试](docs/aac-parallel.txt)使用 8 个逻辑核，每路双声道流各用一个解码器，统计所有流的总吞吐量。[参考流测试](docs/reference.txt)使用单核。48 kHz 的 HE-AAC 每帧每声道输出 2,048 个样本，音频时长为 42.67 ms。

| 场景 | 中位数 | B/op | allocs/op |
|---|---:|---:|---:|
| AAC-LC × 1 | 32,352 帧/秒 | 4,144 | 2 |
| AAC-LC × 8 | 67,690 帧/秒 | 4,144 | 2 |
| AAC-LC × 32 | 96,402 帧/秒 | 4,144 | 2 |
| AAC-LC × 64 | 86,814 帧/秒 | 4,144 | 2 |
| HE-AAC v1 | 150.13 µs/帧 | 0 | 0 |
| HE-AAC v2 | 172.12 µs/帧 | 0 | 0 |

下表中 AAC 在预热后整段解码并丢弃输出。LC 输入为 41 帧语音，HE-AAC 为 73 帧测试音。ALAC 和 Vorbis 使用与 FLAC 文件测试相同的人声素材，包含文件读写。

| 输入与操作 | 毫秒/段 | B/op | allocs/op |
|---|---:|---:|---:|
| AAC-LC → PCM | 1.333 | 48 | 1 |
| HE-AAC v1 → PCM | 11.105 | 48 | 1 |
| HE-AAC v2 → PCM | 12.584 | 48 | 1 |
| PCM → ALAC | 1.373 | 46,440 | 59 |
| ALAC → PCM | 1.840 | 135,345 | 90 |
| PCM → Vorbis | 2.772 | 48,848 | 122 |
| Vorbis → PCM | 3.435 | 626,667 | 758 |

### 复现基准测试

运行 `bash scripts/benchmarks.sh` 复现全部 67 项测试，每项 5 轮。运行 `bash scripts/verify-release.sh` 还会检查格式、依赖、许可文件、样本校验值、竞态、模糊测试、音频转换和播放。后者需要支持竞态检测的 C 工具链和用于虚拟播放的 ffplay。两个脚本都打印新的结果目录，保留仓库中的基准数据。

## 从一个可听的例子开始

在仓库根目录运行。需要 Go 1.26.2 或更新版本；自动核验还需要 Bash、FFmpeg 和 ffprobe。手动试听或使用 `--player` 时还需 ffplay。

```sh
# 使用随仓库提供的短音频；验证结果写入新建的临时目录，不打开播放器
bash scripts/verify-audio-examples.sh

# 或者指定一个空目录保留结果。路径含空格时也请保持引号
OUT="$(mktemp -d)"
bash scripts/verify-audio-examples.sh --out "$OUT"
```

加上 `--player` 可让 ffplay 用 SDL 虚拟音频设备播放到结尾，本次共执行 210 次播放检查，系统扬声器不会出声。验证脚本逐声道比对人声波形，检查音量、尾部底噪与时长，并用不同频率标记各声道，覆盖双声道至 5.1。需要试听时可直接播放输出的 WAV，或使用 `PLAYBACK.txt` 中带参数的命令。

验证成功后，输出目录含 `input/`、`output/`、`bin/`、`logs/` 和可复制的 `PLAYBACK.txt`。脚本会运行 Go 测试并验证 156 条人声转换路径、26 项独立声道检查及 [9 组 HE-AAC 样本](testdata/he/README.md)。仅需重建样本时，运行 `bash scripts/generate-audio-samples.sh "$OUT"`，其中 `OUT` 必须是另一个空目录。

先试听 AAC 解码结果，可在仓库根目录运行以下命令。

```sh
OUT="$(mktemp -d)"
CGO_ENABLED=0 go build -trimpath -o "$OUT/go-audiokit" ./demo
"$OUT/go-audiokit" -format aac -aactransport adts \
  -input testdata/audio/voice-48k.adts.aac -outformat pcm -output "$OUT/decoded.s16le"
ffplay -nodisp -autoexit -f s16le -sample_rate 48000 -ch_layout stereo "$OUT/decoded.s16le"
```

[文件转换与试听手册](demo/README.md)列出了常用转换和播放命令。完整测试路径见[验证脚本](scripts/verify-audio-examples.sh)。[样本清单](testdata/audio/README.md)说明各个文件的来源和格式；[G.726 样本](g726/testdata/README.md)还包含逐样本比对的独立参考结果。

## 支持哪些转换？

下表是仓库里的**文件工具**，不表示任意两种格式都能直接互转。“—”表示没有对应的直接示例，不代表不能在应用内经 PCM 自行组合。

| 输入文件 | 裸 PCM | AAC-LC / ADTS | Ogg Opus | FLAC | WAV | Ogg Vorbis | ALAC | PCMA / PCMU | G.726 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PCM s16le | — | demo | demo | demo | demo | demo | demo | demo | demo² |
| PCM s24le | — | demo | demo | demo | demo | demo | demo | demo | — |
| G.711 A-law / µ-law | demo | demo | demo | demo | demo | demo | demo | demo¹ | demo² |
| G.726（AAL2 顺序） | demo | demo | demo | demo | demo | demo | demo | demo | — |
| AAC（ADTS、LOAS、裸 LATM） | demo | — | demo | demo | demo | demo | demo | demo | — |
| Ogg Opus | demo | demo | — | demo | demo | demo | demo | demo | — |
| FLAC | demo | demo | demo | — | demo | demo | demo | demo | demo² |
| WAV | demo | demo | demo | demo | — | demo | demo | demo | demo² |
| Ogg Vorbis | demo | demo | demo | demo | demo | — | demo | demo | demo² |
| ALAC（M4A） | demo | demo | demo | demo | demo | demo | — | demo | demo² |
| MP3 | demo | demo | demo | demo | demo | demo | demo | demo | — |

¹ `pcma` 和 `pcmu` 可以相互转换。各格式均拒绝相同的输入输出格式。G.711 默认保留源采样率和声道数。

² G.726 输出需要解码得到 **8 kHz 单声道 s16le**，样本数必须能打包成整字节。输入裸 G.726 必须指定 `-g726rate`，输出默认 `32k`。FFmpeg 7 和 8 播放 40 kbit/s 裸流可能音量偏低，建议用 `-format g726 -g726rate 40k -outformat wav` 生成试听文件。

裸 PCM 与 AAC 之间支持 1～6 声道。3～6 声道 PCM 按前左、前右、中置、可选低频、后方声道排列。4.0 的第四声道是后中置，5.1 的第四声道是低频。其他目标支持单声道或双声道，并受各编码器支持的采样率限制。

- **AAC** 文件输出为 ADTS 封装的 AAC-LC。解码可自动识别 ADTS 或 LOAS，裸 LATM AudioMuxElement 须显式指定 `-aactransport latm`。单声道 AAC 解码为双声道 PCM。ADTS 每帧支持一个原始数据块。Main 仅支持不使用预测的 LC 兼容子集。
- **Opus**：文件工具使用 Ogg Opus；底层 API 也接受或返回单个裸 Opus 包。示例输出编码为 48 kHz、每声道每包 960 个样本（20 ms）；必要时先重采样。不要将多个裸包直接拼成所谓的 `.ogg` 文件。
- **FLAC**：支持原生 FLAC 的 16 位和 24 位、单声道和双声道。FLAC 解为 PCM 时保留原始位深；转 AAC 或 Opus 时使用 16 位 PCM。
- **WAV 和 ALAC** 保存单声道或双声道的 16 位、24 位 PCM。ALAC 使用 MP4/M4A 封装。
- **Ogg Vorbis** 接受 16 位或 24 位单、双声道 PCM 编码，解码输出 s16le。命令行用 `vorbis` 和 `opus` 区分两种 Ogg 音频。
- **G.711 / G.726**：都是无头数据。PCMA 和 PCMU 不能混用；G.711 文件也不自带“8 kHz 单声道”的保证。G.726 示例按 8 kHz 单声道、16/24/32/40 kbit/s、最高有效位优先（AAL2）处理，不是 RFC 3551 的 G726 RTP 载荷顺序。
- **MP3**：只解码，不编码 MP3。MP3 解码器输出输入采样率下的双声道 PCM；MP3→PCMA/PCMU 示例不会自动变成电话网的 8 kHz 单声道。
- **裸 PCM**：使用有符号小端、按声道交织的样本。用 `-bitdepth 24` 指定 s24le。转 AAC、Opus、G.711 时取 24 位样本的高 16 位。播放时须知道实际采样率、声道数和位深。AAC 有编码延迟和整帧补齐；Ogg Opus 通过 pre-skip 和最终 granule position 表示有效样本区间。

## 作为 Go 库使用

```sh
go get github.com/lalmax-pro/go-audiokit/api@latest
```

用 `api.NewAACPCMDecoder` 从 `io.Reader` 读取 ADTS 或 LOAS。构造时会读到首个可解码的 PCM 帧，随后可用 `dec.Info()` 获取实际输出格式。持续读取到 EOF 即可取出尾部样本。输入和输出由调用方管理。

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

| 用途 | API / 包 |
|---|---|
| 解码一段完整的 AAC | `api.DecodeAAC` 或 `api.NewAACDecoder`。需要采样率、声道数等元数据时用 `api.AACDecoderDecodeAll` |
| 分块解码同一条 AAC 流 | `api.NewAACStreamDecoder`，逐块调用 `DecodeChunk`，输入结束时调用 `Flush` |
| 解码一个裸 Opus 包 | `api.DecodeOpusPacket`。同一条流的多个包复用 `api.NewOpusDecoder` 创建的解码器，每次传一个包 |
| 解码 Ogg Opus | 读 PCM 用 `api.NewOggOpusPCMDecoder`，逐块解码用 `api.NewOggOpusDecoder` |
| 内存中的 16 位 PCM → AAC | `api.NewPCMToAACEncoder`，编码结束时调用 `Flush` 取出缓存输出 |
| 内存中的 16 位 PCM → G.711 | 单次编码用 `api.EncodeG711`，分块编码用 `api.NewG711Encoder`，显式选择 `"alaw"` 或 `"ulaw"` |
| G.711、G.726、裸 Opus 包 → AAC | `api.NewG711ToAACEncoder`、`NewG726ToAACEncoder`、`NewOpusToAACEncoder` |
| PCM → Opus 裸包 | `api.NewPCMToOpusEncoder`；文件容器需另行封装 |
| PCM ↔ FLAC | `api.NewFLACEncoder`、`api.NewFLACDecoder`，或 `PCMToFLAC`、`FLACToPCM` |
| AAC / Ogg Opus ↔ FLAC | `api.AACToFLAC`、`api.OggOpusToFLAC`、`api.FLACToAAC`、`api.FLACToOggOpus` |
| PCM ↔ WAV | `api.NewWAVEncoder`、`api.NewWAVDecoder`、`api.PCMToWAV` |
| PCM ↔ Ogg Vorbis / ALAC | `api.NewOggVorbisDecoder`、`api.PCMToOggVorbis`、`api.NewALACDecoder`、`api.PCMToALAC` |
| MP3 → PCM | `api.NewMP3Decoder`、`api.MP3ToPCM`、`api.DecodeFile` |
| MP3 → AAC / PCMA / PCMU | `api.MP3ToAAC`、`api.MP3ToG711`、`api.MP3ToAACBytes`、`MP3ToPCMABytes`、`MP3ToPCMUBytes` |
| G.726 / G.711 原始码字 | [g726](g726)、[g711](g711) |

`api.TranscodeFileWithInfo` 返回编码前的 PCM 格式和每声道实际读取的样本数。文件转换会拒绝输入输出相同的路径或硬链接，先在目标目录写临时文件，成功后替换目标。对 G.726 输入或输出，用 `api.FileConfig{G726Bits: g726.Bits4}` 显式指定码宽。G.711 裸流输入的采样率和声道数放在 `FileConfig.PCM`，默认 8 kHz 单声道。

文件互转使用 `api.TranscodeFile` 和 `api.FileConfig`，例如 `api.TranscodeFile("input.m4a", "output.wav", api.FormatALAC, api.FormatWAV, api.FileConfig{})`。用默认设置将文件解码为裸 PCM 时，可以调用 `api.DecodeFile("input.aac", "output.pcm", api.FormatAAC)`。Ogg Vorbis 和 ALAC 的解码器接收可随机读取的输入及字节长度。WAV 和 ALAC 编码器使用可定位的输出，以便结束时写全容器信息。

用 `api.EncodeFile` 编码裸 PCM 文件，通过 `api.PCMConfig` 指定采样率、声道数和位深。默认位深是 16 位。例如 `api.EncodeFile("input.pcm", "output.aac", api.FormatAAC, api.PCMConfig{SampleRate: 48000, Channels: 2})`。输出 G.711 时用 `api.FormatPCMA` 或 `api.FormatPCMU`。使用 `TranscodeFile` 时，裸 PCM 输入的配置放在 `FileConfig.PCM`，AAC 输入的 `api.AACDecoderConfig` 放在 `FileConfig.AAC`。

读取 AAC、Ogg Opus、WAV、FLAC、MP3、Ogg Vorbis 和 ALAC 的 PCM 接口共用 `PCMDecoder` 和 `PCMInfo`。G.711 格式统一使用 `FormatPCMA` 和 `FormatPCMU`。

双声道实时编码可用 `api.NewPCMToAACEncoderWithOptions(48000, 2, 16, api.AACEncodeOptions{IndependentStereo: true})`。文件转码可设置 `FileConfig.AACOutput.IndependentStereo`，命令行使用 `-aac-independent-stereo`。默认使用联合立体声。处理完上次输出后，可调用 `enc.AppendEncode(dst[:0], input)` 复用输出空间，输入和输出不能共用底层内存。

每条 AAC 流使用独立的解码器，多条流可并发解码。已知输入为 8 kHz 等低采样率的 AAC-LC 时，可设置 `api.AACDecoderConfig{DisableImplicitSBR: true}` 保留原始采样率。不超过 24 kHz 的 LC 默认做两倍线性插值。双倍采样率的 HE-AAC v1/v2 使用实际 SBR 数据恢复高频，v2 还从单声道核心重建立体声。解码音频帧失败时，错误会包含帧序号和具体原因。

AAC 的 `DecodeResult.Samples` 与 Opus 的 `DecodeToPCM16` 返回值都按每声道计数。对于采样率和声道数固定的 s16le PCM，时长为每声道样本数除以采样率，字节数为每声道样本数乘以声道数再乘以 2。

G.726 转 AAC 时，`api.NewG726ToAACEncoder` 接收 `g726.BitsPerSample`。32 kbit/s 输入使用 `g726.Bits4`。G.711 转 AAC 时，`api.NewG711ToAACEncoder` 接收 `"alaw"` 或 `"ulaw"`。PCM 转 G.711 如需重采样或将立体声混为单声道，使用 `api.NewG711EncoderWithConfig` 和 `api.G711EncoderConfig`。

实时管线中，`PCMToOpusEncoder.EncodeTo` 逐包回调：包只在本次回调内有效，跨回调保存需复制，不能重入编码器。解码可用 `OpusDecoder.DecodeToPCM16` 写入可复用的交织 PCM 缓冲；若包长未知，预留配置采样率下每声道 120 ms 的容量。AAC 的 `DecodeChunkFunc` / `DecodeChunkToWriter` 避免拼接额外的输出副本；需要长久保存时用 `DecodeChunk`。

分块编码 AAC、裸 Opus、G.711 或分块解码 AAC 时，结束前调用 `Flush` 并写出返回的数据。G.711 重采样会在这一步输出剩余样本并检查 PCM 帧是否完整。裸 Opus 的 `Flush` 补齐最后一帧。自行封装 Ogg 时用 `FlushWithLookahead` 取回延迟的音频，按有效样本数裁剪。使用 `OggOpusWriter` 时由 `Close()` 处理这些步骤，记得检查返回的错误。

## 开发与验证

```sh
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=1 go test -race -count=1 ./...
bash scripts/verify-audio-examples.sh --player
```

竞态检测需要支持 `-race` 的平台和 C 工具链。库和音频验证脚本均可关闭 CGO 构建。[基准测试](#benchmark)请单独运行，避免播放器和竞态检测影响计时。

[命令行手册](demo/README.md) · [AAC 与 FFmpeg 对比](docs/aac-decode-to-pcm.md) · [转码器架构](encoder/ARCHITECTURE.md) · [MP3 API](encoder/MP3_SUPPORT.md) · [许可证](LICENSE)

项目原创代码采用 [MIT](LICENSE)。AAC 编解码逻辑由本项目实现，部分 [HE-AAC 数值表](docs/aac-parameters.md)另按 Apache-2.0 许可分发。组件许可、音频样本来源及 G.711、G.726 的实现依据见[第三方声明](THIRD_PARTY_NOTICES.md)。
