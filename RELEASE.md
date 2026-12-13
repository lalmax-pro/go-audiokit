# Go AudioKit v0.1.0

2026-12-13 · 首个正式版本 · [English](RELEASE.en.md) · [Go API](README.md) · [命令行](demo/README.md)

Go AudioKit 提供纯 Go 的音频编解码、转码与重采样功能。可以用 `github.com/lalmax-pro/go-audiokit/api` 逐帧处理音频，也可以直接用命令行转换文件。构建无需 CGO。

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

[基准汇总 CSV](https://github.com/lalmax-pro/go-audiokit/blob/v0.1.0/docs/benchmark-summary.csv) 收录 67 项测试，每项 5 轮。测试环境为 Apple M3、macOS 15.5、Go 1.26.2，关闭 CGO。下表为单核 48 kHz 测试音的每帧耗时中位数。CSV 按项列出 `GOMAXPROCS`、纳秒耗时、堆分配和原始文件名。空白表示该项未报告相应指标。

| 操作 | 每声道样本数 | 耗时 |
|---|---:|---:|
| AAC-LC 双声道编码 | 1,024 | 43.60 µs |
| AAC-LC 双声道解码 | 1,024 | 32.19 µs |
| HE-AAC v1 解码 | 2,048 | 192.06 µs |
| HE-AAC v2 解码 | 2,048 | 205.22 µs |

用 `bash scripts/benchmarks.sh` 可单独复测性能。完整检查运行 `bash scripts/verify-release.sh`，需要 Bash、FFmpeg、ffprobe、ffplay 和支持 Go 竞态检测的 C 工具链。

## 许可

项目原创代码采用 [MIT](LICENSE)。部分 HE-AAC 数值表按 Apache-2.0 分发。依赖与测试音频的来源、许可和随附声明见[第三方声明](THIRD_PARTY_NOTICES.md)。
