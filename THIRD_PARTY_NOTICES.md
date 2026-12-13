# 第三方声明与来源

根目录 [MIT](LICENSE) 适用于本项目有权按该许可发布的原创部分。依赖、测试数据各有来源和许可。下表按 [go.mod](go.mod) 和 [go.sum](go.sum) 列出当前构建使用的模块。发布源码或二进制包时，请按实际包含的内容附上相应的版权、许可和免责条款。

## AAC 编解码

项目自行实现了 [AAC-LC 编解码](aac)、双倍采样率 SBR 和参数立体声处理。AAC-LC 码字和比例因子频带边界通过合成码流和解码器公开接口测量。方法、输入来源与复核命令见[参数说明](docs/aac-parameters.md)。

[HE-AAC 数值表](aac/extension_tables.go)单独适用 [Apache-2.0](LICENSES/libxaac-Apache-2.0.txt) 和 [NOTICE](LICENSES/libxaac-NOTICE.txt)。数值取自 Android Open Source Project 的 libxaac [编码端](https://android.googlesource.com/platform/external/libxaac/+/9884472f37e9822496bfdfd72fa3515686d998e7/encoder/ixheaace_sbr_rom.c)及[解码端](https://android.googlesource.com/platform/external/libxaac/+/9884472f37e9822496bfdfd72fa3515686d998e7/decoder/ixheaacd_sbr_rom.c)参数文件。Copyright (C) 2018, 2023 The Android Open Source Project. Originally developed and contributed by Ittiam Systems Pvt. Ltd, Bangalore. 本项目选取部分数字，调整顺序、数值缩放和码字表示，生成 Go 数组。运行时无需 libxaac。

软件版权许可与音频标准的专利许可应分别评估。用于产品分发时请结合使用方式和地区核对 [AAC 专利授权说明](https://www.via-la.com/licensing-programs/aac/)。

## Go 模块

| 模块 | 版本 | 随附声明 |
|---|---|---|
| [hajimehoshi/go-mp3](https://github.com/hajimehoshi/go-mp3/tree/v0.3.4) | v0.3.4 | [Apache-2.0](LICENSES/go-mp3-Apache-2.0.txt) |
| [jfreymuth/oggvorbis](https://github.com/jfreymuth/oggvorbis/tree/v1.0.6) | v1.0.6 | [MIT](LICENSES/oggvorbis-MIT.txt) |
| [mycophonic/saprobe-alac](https://github.com/mycophonic/saprobe-alac/tree/v1.0.0-rc3) | v1.0.0-rc3 | [Apache-2.0](LICENSES/saprobe-alac-Apache-2.0.txt) · [Mycophonic 和 Apple 的 NOTICE](LICENSES/saprobe-alac-NOTICE.txt) |
| [thesyncim/gopus](https://github.com/thesyncim/gopus/tree/v0.1.2) | v0.1.2 | [BSD-3-Clause](LICENSES/gopus-BSD-3-Clause.txt) |
| [tphakala/go-flac](https://github.com/tphakala/go-flac/tree/v1.1.0) | v1.1.0 | [MIT](LICENSES/go-flac-MIT.txt) · [上游说明](https://github.com/tphakala/go-flac/blob/v1.1.0/THIRD_PARTY.md) |
| [tphakala/go-wav](https://github.com/tphakala/go-wav/tree/v1.1.2) | v1.1.2 | [MIT](LICENSES/go-wav-MIT.txt) |
| [tphakala/simd](https://github.com/tphakala/simd/tree/v1.8.0) | v1.8.0 | [MIT](LICENSES/simd-MIT.txt) |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys@v0.49.0) | v0.49.0 | [BSD](LICENSES/x-sys-BSD.txt) · [PATENTS](LICENSES/x-sys-PATENTS.txt) |

## 测试音频

人声样本来自 Grendelkhan 以 CC0 1.0 发布的录音。派生文件、校验值和生成过程见[音频样本说明](testdata/audio/README.md)和 [G.726 测试向量说明](g726/testdata/README.md)。[HE-AAC 样本](testdata/he/README.md)由合成信号与上述人声生成。验证脚本通过命令行调用本机安装的 FFmpeg、ffprobe 和 ffplay。仓库未随附这些可执行文件。

## G.711 与 G.726 的实现依据

- [G.711](g711/g711.go) 按 [ITU-T G.711（1988）](https://www.itu.int/rec/T-REC-G.711-198811-I/en) 表 1～4 的分段规则和输出电平生成压扩与直接转换表。[穷举测试](g711/g711_test.go)使用 Python audioop 的编解码结果摘要及标准直接映射的校验值。
- [G.726](g726/g726.go) 按 [ITU-T G.726（1990）](https://www.itu.int/rec/T-REC-G.726-199012-I/en) 第 4.2 节设计。[量化器](g726/quantizer.go)采用表 7～14 和 FUNCTW、FUNCTF 的数值，[预测器](g726/predictor.go)按定点运算规则实现。接口读写有符号线性 PCM，码字按 AAL2 高位优先排列。
- [G.726 参考音频](g726/testdata/README.md)用于逐样本核对 16、24、32 和 40 kbit/s 解码及逐字节核对 40 kbit/s 编码。验证只读取测试数据。项目不包含 ITU-T G.191 C 源文件或标准 PDF。
