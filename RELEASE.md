# Go AudioKit v0.2.0

2026-12-13 · [English](RELEASE.en.md) · [Go API](README.md) · [命令行](demo/README.md)

本版通过 Go 汇编加速 AAC-LC 和 HE-AAC，公开 Go API 保持兼容。最低版本仍为 Go 1.26.2，无需 CGO 或实验性编译选项。

```sh
go get github.com/lalmax-pro/go-audiokit/api@v0.2.0
```

## 主要变化

- ARM64 使用 NEON 加速 AAC 加窗和共用 FFT。AMD64 使用 SSE2 加窗，FFT 在支持 AVX2 时自动启用 AVX2，其余情况使用 SSE2。其他架构使用 Go 实现。加上 `-tags=purego` 可切换到本项目的通用实现。
- 编码端复用 PCM 缓冲区，跳过静音频带并缓存编码位数。解码端合并长窗重叠计算，循环复用 HE-AAC 合成滤波器的历史数据。
- 单声道整数倍降采样一次计算四个输出样本，适用于 48 kHz 双声道 PCM 转 8 kHz G.711 等场景。

## 用随包样本试播

解压后，在包含 `go.mod` 的目录用 Go 1.26.2 或更高版本运行下列命令。首次构建需要下载 Go 模块，已有依赖缓存时可以离线构建。

```sh
CGO_ENABLED=0 go build -trimpath -o go-audiokit ./demo
./go-audiokit -format aac -input testdata/he/tone48-v2.adts -outformat wav -output tone.wav
```

用播放器打开 `tone.wav`。这个 HE-AAC v2 样本解码后为 48 kHz 双声道，每声道 149,504 个样本，约 3.11 秒。

## 支持范围

- AAC-LC 支持编码和解码。双倍采样率 HE-AAC v1/v2 支持解码，包括 SBR 高频重建和 v2 参数立体声。
- 还可处理 Opus、FLAC、ALAC、Ogg Vorbis、WAV/PCM、G.711 和 G.726。MP3 仅支持解码。各格式的输入和输出选项见[命令行说明](demo/README.md)。
- 暂不支持 HE-AAC 编码、单倍采样率 SBR、960 样本的 AAC 帧，以及依靠 PCE 指定声道布局的输入。分块编码 AAC 时，结束前请调用 `Flush` 并写出剩余数据。精确裁剪时需计入编码延迟和末帧填充。

## 验证与性能

已通过 156 条人声转换路径、26 项声道检查和 [9 组 HE-AAC 参考样本](testdata/he/README.md)验证。210 次 ffplay 检查均在 SDL 虚拟音频设备上播放至结束。自动检查覆盖解码、波形、声道和时长。实际听感需要在目标设备上试听。

### Apple M3 · macOS 15.5 · Go 1.26.2

[AAC 延长复测](docs/aac-extended.csv)使用 48 kHz 双声道测试音，单个逻辑核，关闭 CGO。两版交替测试 5 轮，每项计时 500 ms，下表列出每帧耗时的中位数。

| 操作 | v0.1.0 | v0.2.0 | 耗时降低 |
|---|---:|---:|---:|
| AAC-LC 编码 | 43.64 µs | 32.39 µs | 25.77% |
| AAC-LC 解码 | 32.18 µs | 25.56 µs | 20.57% |
| HE-AAC v1 解码 | 193.40 µs | 149.83 µs | 22.52% |
| HE-AAC v2 解码 | 207.36 µs | 170.11 µs | 17.96% |

[67 项基准对比](docs/benchmark-v0.1.0.csv)包含每轮的耗时。8 路并发解码的吞吐量波动较大，在 300 ms 测试中降低 15.65%，在 1 秒复测中提高 56.76%。建议在目标机器上复测后再评估并发容量。

### Intel Xeon Platinum 8573C · Linux AMD64 · Go 1.26.2

[GitHub Actions](https://github.com/lalmax-pro/go-audiokit/actions/runs/49071025418) 在原生 AMD64 上验证了 SSE2、AVX2 和通用 Go 实现。[AMD64 基准](docs/aac-amd64.csv)使用默认构建，FFT 自动选择 AVX2。单个逻辑核，两版交替运行 5 轮，每项 500 ms，下表为每帧耗时中位数。

| 操作 | v0.1.0 | v0.2.0 | 耗时降低 |
|---|---:|---:|---:|
| AAC-LC 编码 | 46.61 µs | 31.92 µs | 31.52% |
| AAC-LC 解码 | 36.83 µs | 25.73 µs | 30.13% |
| AAC-LC 人声编码 | 79.32 µs | 48.44 µs | 38.94% |
| HE-AAC v1 解码 | 202.92 µs | 148.51 µs | 26.81% |
| HE-AAC v2 解码 | 207.02 µs | 163.48 µs | 21.03% |

用 `bash scripts/benchmarks.sh` 可单独复测性能。完整检查运行 `bash scripts/verify-release.sh`，需要 Bash、FFmpeg、ffprobe、ffplay 和支持 Go 竞态检测的 C 工具链。

## 许可

项目原创代码采用 [MIT](LICENSE)。部分 HE-AAC 数值表按 Apache-2.0 分发。依赖与测试音频的来源、许可和随附声明见[第三方声明](THIRD_PARTY_NOTICES.md)。
