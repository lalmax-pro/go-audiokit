# AAC 解码为 PCM：播放与 FFmpeg 对照

[English](aac-decode-to-pcm.en.md)

以下命令在仓库根目录执行。用有已知参数的**同一个输入**分别解码，先核对格式、时长和样本数，再看波形误差。不要把换容器、响度变化或编解码延迟误认为算法精度问题。

## 解码随仓库提供的三个 AAC 样本

```sh
S=testdata/audio
O="$(mktemp -d)"
CGO_ENABLED=0 go build -trimpath -o "$O/go-audiokit" ./demo
"$O/go-audiokit" -format aac -aactransport adts -input "$S/voice-48k.adts.aac" -output "$O/adts.s16le"
"$O/go-audiokit" -format aac -aactransport loas -input "$S/voice-48k.loas.latm" -output "$O/loas.s16le"
"$O/go-audiokit" -format aac -aactransport latm -input "$S/voice-48k.raw.latm" -output "$O/latm.s16le"
cmp "$O/loas.s16le" "$O/latm.s16le"
```

- **ADTS、LOAS** 有同步头，可以省略 `-aactransport` 或选 `auto`。
- **裸 LATM** 是移除了 LOAS 同步头的 AudioMuxElement，不是任意拼接的 AAC raw access units；需选 `latm`。这两个 LOAS/LATM 样本来自相同的编码数据，因此其解码输出应逐字节相等。
- M4A 中的 ALAC 音轨可以直接用 `-format alac` 读取。若 MP4/M4A 中是 AAC 音轨，请先在独立目录运行 `ffmpeg -i input.m4a -map 0:a:0 -c:a copy -f adts output.aac`，无须重新编码，再用 `-format aac` 读取。

## 播放无头 PCM

输出是按声道交织的 signed 16-bit little-endian。上述三个样本均输出 **48,000 Hz 双声道**；自己的文件以 demo 打印的 `Sample Rate` 和 `Channels` 为准。不要把 AAC 头里的 1 声道直接套到输出：单声道 LC 输出相同的左右声道，HE-AAC v2 还可用参数立体声恢复左右差异。

```sh
ffplay -nodisp -autoexit -f s16le -sample_rate 48000 -ch_layout stereo "$O/adts.s16le"
# 对这个双声道样本，也可以让 demo 直接生成 WAV。
"$O/go-audiokit" -format aac -input "$S/voice-48k.adts.aac" -outformat wav -output "$O/adts.wav"
```

3～6 声道请输出裸 PCM。前三个声道依次为左、右、中置。4.0 的第四声道是后中置，5.0 在前三个声道后依次接左后、右后，5.1 则在后方两声道之前插入低频声道。六声道试听时改用 `-ch_layout 5.1` 并填写实际采样率。

将 demo 输出的 `Samples per channel` 除以采样率即可得到 PCM 时长（秒），也可用文件字节数 ÷ 2 ÷ 声道数 ÷ 采样率计算。AAC-LC 每帧每声道 1024 个采样点。原始 ADTS 缺少通用的首尾裁剪信息，解码 PCM 和原始录音的样本数可能不同。

## 与 FFmpeg 解同一输入做对照

```sh
"$O/go-audiokit" compare-aac -input "$S/voice-48k.adts.aac" \
  -demo-output "$O/demo-reference.s16le" -ffmpeg-output "$O/ffmpeg-reference.s16le"
```

命令调用 PATH 中的 `ffmpeg`（可用 `-ffmpeg /path/to/ffmpeg` 替换）。优先用有同步头、双声道的 ADTS 样本；`-aactransport latm` 影响的是 Go 解码器，**不会**让 FFmpeg 自动认出无头 LATM。

输出包括 demo 解码的每声道样本数、两份 PCM 的总字节数、逐值相等比例、相关性、MAE、RMSE 和最大绝对误差。`Compared Samples` 统计实际参与误差比较的交织 PCM 样本，包含所有声道。

1. **比较区间取两份输出重叠的前缀。** 尾部多出的样本不会计入误差，命令也不会自动求最佳时间偏移。若文件长度不同，先检查 priming、尾帧、采样率和声道布局。
2. **不是通过/失败的质量认证。** `compare-aac` 成功退出表示命令完成，并不保证两份文件逐样本相等。如果用单声道输入，应先把两个解码结果处理为相同声道数和布局，再另作对比。
3. **区分验证目标。** 相同 payload 的 LOAS/裸 LATM 解码可用上面的 `cmp` 做严格对照；独立 AAC 解码器间更适合在对齐后结合相关性、误差和试听判断。不必为了追求字节相等修改有效音频。

[验证脚本](../scripts/verify-audio-examples.sh)对仓库中的双声道 ADTS 和 LOAS 样本分别检查。两种解码器输出的 PCM 字节数必须相等且大于 0，相关系数须大于 0.999。本次两个样本的实测结果相同，每个样本输出 167,936 字节，每声道 41,984 个样本，相关系数为 0.999150。

[所有格式的转换和播放命令](../demo/README.md) · [样本说明](../testdata/audio/README.md)


## HE-AAC v1 和 v2

双倍采样率 HE-AAC 每帧每声道输出 2,048 个样本，支持显式配置和帧内扩展。暂不支持单倍率 SBR 和 960 点 AAC 帧。编码输出为 AAC-LC。[参考样本测试](../testdata/he/README.md)检查声道分离、高频能量、相位，以及两种解码器逐声道的 PCM 一致性。
