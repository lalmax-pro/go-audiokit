# 可直接使用的测试音频

[English](README.en.md)

这些样本使用同一段约 0.85 秒的人声。默认验证脚本直接使用已提交的文件，不需要重新编码或下载素材：

```bash
bash scripts/verify-audio-examples.sh
```

| 样本 | 真实格式和参数 |
|---|---|
| `voice-source.wav` | 原始人声，48 kHz、单声道 WAV |
| `voice-8k-mono.s16le` | 8 kHz、单声道、signed 16-bit little-endian，无文件头，6,760 个样本 |
| `voice-48k-stereo.s16le` | 48 kHz、双声道、交织 signed 16-bit little-endian，无文件头 |
| `voice-48k.flac` | 48 kHz、16 位、双声道原生 FLAC，解码后与 `voice-48k-stereo.s16le` 逐字节一致 |
| `voice-8k.alaw` / `voice-8k.mulaw` | 无文件头的 8 kHz 单声道 PCMA / PCMU |
| `voice-48k.adts.aac` | 48 kHz 双声道 AAC-LC，ADTS 封装 |
| `voice-48k.loas.latm` | 48 kHz 双声道 AAC-LC，带 LOAS 帧头的 LATM |
| `voice-48k.raw.latm` | 上一文件去掉 LOAS 帧头后的 AudioMuxElement；ffplay 不可直接播放 |
| `voice-48k.opus.ogg` | 48 kHz 双声道 Ogg Opus，不是裸 packet |
| `voice-48k.vorbis.ogg` | 48 kHz 双声道 Ogg Vorbis，使用 libvorbis 编码 |
| `voice-48k.alac.m4a` | M4A 封装的 48 kHz、16 位、双声道 ALAC，解码后与 `voice-48k-stereo.s16le` 逐字节一致 |
| `voice-44k.mp3` | 44.1 kHz 双声道 MPEG-1 Layer III |

G.726 的四档码率单声道 AAL2 输入与独立 ITU 参考 PCM 在
[`g726/testdata/`](../../g726/testdata/README.md)；没有重复提交。

## 验证时额外生成的测试信号

[验证脚本](../../scripts/verify-audio-examples.sh)从源 WAV 生成 44.1 kHz 双声道 s24le，对 24 位 FLAC、WAV、ALAC 做逐字节往返校验。仓库双声道人声的左右声道来自同一段录音，交换声道很难察觉。脚本还会按声道生成不同频率的 3 秒测试音，检查双声道至 5.1 的声道顺序和串音。

[checkaudio](../../scripts/checkaudio/main.go)在 8 kHz 下分析解码 PCM。人声按声道对齐后检查时长，要求相关系数 ≥ 0.95、音量变化绝对值 < 5 dB、安静尾段电平 ≤ −60 dBFS。测试音去掉首尾后每 100 ms 检查一次，要求目标频率电平高于 −18 且低于 −7 dBFS，与其他测试频率的分离度大于 20 dB。这些阈值针对本组样本。

## 来源、许可与重新生成

人声为 [LL-Q1860 (eng)-Grendelkhan-speaking.wav](https://commons.wikimedia.org/wiki/File:LL-Q1860_(eng)-Grendelkhan-speaking.wav)，由 Grendelkhan 录音，[CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/)。
双声道文件由同一素材转成双声道。派生样本由 FFmpeg 8.0.1 生成，其中 FLAC 以双声道 PCM 为输入。
自行重建时，FFmpeg 需提供 `libopus`、`libvorbis`、`libmp3lame` 和 ALAC 编码器。

```bash
bash scripts/generate-audio-samples.sh /tmp/rebuilt-audio
```

以新建或空目录作为输出。脚本从原始 WAV 生成派生文件。
FFmpeg 或编码库版本不同，重建的压缩文件未必逐字节相同。

## SHA-256

```
f10673c87dc437e9dfd27517fd42d375acb55b765d2448fa5ca1c31e04c35cb0  voice-44k.mp3
840e3b355240f44b0ddce354c7e47e5540c8913673c611f2367de1ff641a2ee8  voice-48k-stereo.s16le
a95f70114b986216cbf125f272a54cb4c93d35a69510a026e1253ced153e503e  voice-48k.adts.aac
fca9fe1f7456e28774c88c51797586f80c2761664e4a8d54f8044d27d56381d8  voice-48k.alac.m4a
4ecc76150342037d4c4724db91aa7b0f13d60f576fc29530ad8987bb34aef2ca  voice-48k.loas.latm
f93e305d38a9a997ef1ae7670ee04938cb9440afc468ac180bc15a81732e44ff  voice-48k.flac
bb134cfd700df214fdcf85256765c6584428cc91c56e8ac0da376e4ec9f28517  voice-48k.opus.ogg
54d23f0f38196c0dbc9e982987cca3fdb69727c77b8e03520af160ec24703791  voice-48k.raw.latm
67bab8c4ad5a2fd30fd123eb3a4018a8cb706efb215cd570a4291bcc2586d67f  voice-48k.vorbis.ogg
86106b5470e4a1318b01579136507dbf343a0b21bf1c0756a24a8c9915e8408e  voice-8k-mono.s16le
a446cf770fda20cab7da0d1c811ecd6499e6ac8370dd709a8a4e2022ffc3025d  voice-8k.alaw
595e9da822f954007a8635ebd734fa64489d0325faf39af9fbe7b69f34156f0a  voice-8k.mulaw
07788e4e92c4f38c33a2dacf1c7707fb9d3684be16528e5e6e6b7550c94684a2  voice-source.wav
```
