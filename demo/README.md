# Go AudioKit 文件转换与试听手册

[English](README.en.md)

以下命令在**仓库根目录**执行。最短路径是 `bash scripts/verify-audio-examples.sh`：使用已提交的样本验证转换，打印结果目录，不打开播放器。要保留到指定位置，用 `bash scripts/verify-audio-examples.sh --out "$OUT"`，其中 `OUT` 应为新目录或空目录。下面展示如何逐条运行，以及怎样正确播放无头文件。

## 准备

```sh
S=testdata/audio
O="$(mktemp -d)"
export CGO_ENABLED=0
go build -trimpath -o "$O/go-audiokit" ./demo
go build -trimpath -o "$O/go-audiokit-raw" ./examples/audio-raw
go build -trimpath -o "$O/go-audiokit-mp3" ./examples
D="$O/go-audiokit"; R="$O/go-audiokit-raw"; M="$O/go-audiokit-mp3"
"$D" -help
```

输入输出必须指向不同文件。转换成功后才会替换旧目标。`go-audiokit` 使用 `-format` 和 `-outformat`，其余两个示例使用位置参数。自动检查播放器时，可运行 `bash scripts/verify-audio-examples.sh --player`，通过虚拟音频设备播放。

裸 PCM 输入默认是 44.1 kHz 双声道 s16le，裸 G.711 默认是 8 kHz 单声道。请按文件实际参数设置 `-samplerate` 和 `-channels`。命令行打印的格式和每声道样本数取自编码前的 PCM，输出端重采样、补帧或裁剪都可能改变播放样本数。

## 1. PCM → AAC、Opus、G.711、G.726

两种输入都是**裸** s16le PCM：下面分别使用 48 kHz 双声道和 8 kHz 单声道。不要把 WAV 的 RIFF 文件头一起传入。

```sh
"$D" -format pcm -outformat aac -samplerate 48000 -channels 2 -input "$S/voice-48k-stereo.s16le" -output "$O/from-pcm.aac"
"$D" -format pcm -outformat opus -samplerate 48000 -channels 2 -input "$S/voice-48k-stereo.s16le" -output "$O/from-pcm.ogg"
"$D" -format pcm -outformat pcma -samplerate 8000 -channels 1 -input "$S/voice-8k-mono.s16le" -output "$O/from-pcm.alaw"
"$D" -format pcm -outformat pcmu -samplerate 8000 -channels 1 -input "$S/voice-8k-mono.s16le" -output "$O/from-pcm.mulaw"
"$D" -format pcm -outformat g726 -samplerate 8000 -channels 1 -input "$S/voice-8k-mono.s16le" -output "$O/default-32k.g726"
for rate in 16 24 32 40; do
  "$R" g726-encode "$rate" "$S/voice-8k-mono.s16le" "$O/from-pcm-${rate}k.g726"
done
cmp "$O/default-32k.g726" "$O/from-pcm-32k.g726"
```

`-format pcma` 读取 A-law，`-format pcmu` 读取 µ-law。编码用 `-format pcm -outformat pcma` 或 `-outformat pcmu`。G.711 保留源采样率和声道数。G.726 要求 8 kHz 单声道 s16le，输出默认 32 kbit/s。24 和 40 kbit/s 要求样本数为 8 的倍数。

双声道输入在多核环境下可以加 `-aac-independent-stereo`，让左右声道分别分配码率、选择窗型并并行编码。优先考虑总 CPU 用量或压缩效率时，建议保留默认的联合立体声。

```sh
"$D" -format pcm -samplerate 48000 -channels 2 -input "$S/voice-48k-stereo.s16le" \
  -outformat aac -aac-independent-stereo -output "$O/independent.aac"
```

## 2. G.711 / G.726 → PCM、WAV 或 AAC

```sh
"$D" -format pcma -input "$S/voice-8k.alaw" -outformat wav -output "$O/from-pcma.wav"
"$D" -format g726 -g726rate 32k -input "$O/default-32k.g726" -outformat wav -output "$O/from-g726.wav"

for law in alaw ulaw; do
  ext="$law"; [ "$law" = ulaw ] && ext=mulaw
  "$R" g711-decode "$law" "$S/voice-8k.$ext" "$O/from-$law.s16le"
  "$D" -format g711 -g711type "$law" -samplerate 8000 -channels 1 -input "$S/voice-8k.$ext" -output "$O/from-$law.aac"
done

for rate in 16 24 32 40; do
  src="g726/testdata/voice_aal2_${rate}k.g726"
  "$R" g726-decode "$rate" "$src" "$O/from-g726-${rate}k.s16le"
  "$D" -format g726 -g726rate "${rate}k" -samplerate 8000 -channels 1 -input "$src" -output "$O/from-g726-${rate}k.aac"
done
```

G.726 采样率是 8 kHz；16/24/32/40 是**码率**（kbit/s），对应每样本 2/3/4/5 bit，不是播放采样率。码字按最高有效位优先打包；RTP 的 G726 载荷不是这个顺序。检验某路解码是否精确，可直接运行 `cmp "$O/from-g726-32k.s16le" g726/testdata/voice_reference_32k.pcm`。40 kbit/s 也应使用[仓库的 ITU 参考](../g726/testdata/README.md)，不要将 FFmpeg 的不同输出当作逐样本真值。

裸 G.726 输入必须指定码率。FFmpeg 7 和 8 直接播放 40 kbit/s 裸流可能音量偏低，试听时可先用项目解码器转为 WAV。

```sh
"$D" -format g726 -g726rate 40k -input "$O/from-pcm-40k.g726" -outformat wav -output "$O/preview.wav"
ffplay -nodisp -autoexit "$O/preview.wav"
```

## 3. AAC → PCM、Ogg Opus、PCMA、PCMU

```sh
for transport in adts loas latm; do
  case "$transport" in
    adts) src="$S/voice-48k.adts.aac" ;;
    loas) src="$S/voice-48k.loas.latm" ;;
    latm) src="$S/voice-48k.raw.latm" ;;
  esac
  "$D" -format aac -aactransport "$transport" -outformat pcm  -input "$src" -output "$O/from-$transport.s16le"
  "$D" -format aac -aactransport "$transport" -outformat opus -input "$src" -output "$O/from-$transport.ogg"
  "$D" -format aac -aactransport "$transport" -outformat pcma -input "$src" -output "$O/from-$transport.alaw"
  "$D" -format aac -aactransport "$transport" -outformat pcmu -input "$src" -output "$O/from-$transport.mulaw"
done
```

ADTS、带 LOAS 同步头的 LATM 可以自动探测；无 LOAS 头的 LATM 必须显式选 `latm`。本示例输出 PCM/G.711 均为 **48 kHz 双声道**。单声道 AAC 经本库解码时会扩展为双声道，因此不要简单照搬输入的声道数。裸 LATM 不是可以交给任意播放器自动识别的文件；先用上面的命令解为 PCM。需要从 LOAS 提取裸 AudioMuxElement 时：

```sh
"$R" loas-to-latm "$S/voice-48k.loas.latm" "$O/extracted.latm"
cmp "$O/extracted.latm" "$S/voice-48k.raw.latm"
```

### HE-AAC v1 与 v2

以下两段 [HE-AAC 样本](../testdata/he/README.md)都应解码为 48 kHz 双声道。v2 从单声道核心和立体声参数重建左右声道。WAV 文件头记录恢复后的采样率和声道数，转回 AAC 时输出 LC。

```sh
for version in v1 v2; do
  "$D" -format aac -input "testdata/he/tone48-$version.adts" -outformat wav -output "$O/he-$version.wav"
  ffplay -nodisp -autoexit "$O/he-$version.wav"
done
```

## 4. Ogg Opus → PCM、AAC、PCMA、PCMU

```sh
src="$S/voice-48k.opus.ogg"
"$D" -format opus -outformat pcm  -input "$src" -output "$O/from-opus.s16le"
"$D" -format opus -outformat aac  -input "$src" -output "$O/from-opus.aac"
"$D" -format opus -outformat pcma -input "$src" -output "$O/from-opus.alaw"
"$D" -format opus -outformat pcmu -input "$src" -output "$O/from-opus.mulaw"
```

这里输入的是 **Ogg Opus 文件**，不是任意拼接的裸包。库 API 可以处理带边界的单个 Opus 包。Ogg 写入 pre-skip 和末尾 granule position；解码时据此去掉编码延迟和尾部补齐。AAC 文件是 ADTS，每声道按 1024 个采样点封帧，不同播放器处理尾帧与 priming 的方式可能不同。

## 5. MP3 → PCM、WAV、AAC、PCMA、PCMU

```sh
"$R" mp3-decode "$S/voice-44k.mp3" "$O/from-mp3.s16le"
"$D" -format mp3 -outformat wav -input "$S/voice-44k.mp3" -output "$O/from-mp3.wav"
"$D" -format mp3 -outformat aac -input "$S/voice-44k.mp3" -output "$O/from-mp3.aac"
"$M" "$S/voice-44k.mp3" pcma "$O/from-mp3.alaw"
"$M" "$S/voice-44k.mp3" pcmu "$O/from-mp3.mulaw"
```

这个样本解码后的 PCM、PCMA、PCMU 均为 **44,100 Hz 双声道**，不是 48 kHz，也不会自动降到 8 kHz。MP3 解码器输出交织双声道；无 MP3 编码示例。

## 6. FLAC ↔ PCM、AAC、Ogg Opus

```sh
"$D" -format pcm -outformat flac -samplerate 48000 -channels 2 -bitdepth 16 -input "$S/voice-48k-stereo.s16le" -output "$O/from-pcm.flac"
"$D" -format flac -outformat pcm  -input "$O/from-pcm.flac" -output "$O/flac-decoded.s16le"
cmp "$S/voice-48k-stereo.s16le" "$O/flac-decoded.s16le"
"$D" -format flac -outformat aac  -input "$S/voice-48k.flac" -output "$O/from-flac.aac"
"$D" -format flac -outformat opus -input "$S/voice-48k.flac" -output "$O/from-flac.ogg"
"$D" -format aac -outformat flac -aactransport adts -input "$S/voice-48k.adts.aac" -output "$O/from-aac.flac"
"$D" -format opus -outformat flac -input "$S/voice-48k.opus.ogg" -output "$O/from-opus.flac"
ffplay -nodisp -autoexit "$S/voice-48k.flac"
```

输入裸 PCM 时用 `-bitdepth 16`（默认）或 `-bitdepth 24`，支持单声道和双声道。输入 FLAC 时采样率、声道数和位深从文件读取。解出的裸 PCM 保留位深，24 位输出用 `-f s24le` 播放。转 AAC 时要求源采样率与当前 AAC 编码器支持的档位一致，转 Ogg Opus 时按需重采样到 48 kHz。AAC 或 Opus 转出的 FLAC 保留该解码器输出的 16 位 PCM。

## 7. WAV、Ogg Vorbis 和 ALAC

```sh
"$D" -format pcm -samplerate 48000 -channels 2 -outformat wav -input "$S/voice-48k-stereo.s16le" -output "$O/voice.wav"
"$D" -format wav -outformat pcm -input "$O/voice.wav" -output "$O/from-wav.s16le"
cmp "$S/voice-48k-stereo.s16le" "$O/from-wav.s16le"
"$D" -format wav -outformat vorbis -input "$O/voice.wav" -output "$O/voice.ogg"
"$D" -format vorbis -outformat wav -input "$S/voice-48k.vorbis.ogg" -output "$O/from-vorbis.wav"
"$D" -format wav -outformat alac -input "$O/voice.wav" -output "$O/voice.m4a"
"$D" -format alac -outformat pcm -input "$S/voice-48k.alac.m4a" -output "$O/from-alac.s16le"
cmp "$S/voice-48k-stereo.s16le" "$O/from-alac.s16le"
```

WAV 和 ALAC 支持单、双声道 16 位和 24 位整数 PCM，并在互转时保留位深。裸 24 位 PCM 输入用 `-bitdepth 24`，裸 24 位输出用 `-f s24le` 播放。Vorbis 解码输出 s16le。对于 Ogg 文件，用 `-format vorbis` 或 `-format opus` 选择实际编码。对于含 ALAC 的 M4A 文件，用 `-format alac`。

## 怎样听、怎样检查

以下命令任选一条；`-nodisp -autoexit` 表示不开视频窗口、播完退出。带封装的 ADTS AAC、Ogg Opus 和 MP3 不需手填声道参数。**对裸文件必须使用其实际参数**：

```sh
ffplay -nodisp -autoexit "$O/from-pcm.aac"
ffplay -nodisp -autoexit "$O/from-pcm.ogg"
ffplay -nodisp -autoexit "$S/voice-44k.mp3"
ffplay -nodisp -autoexit -f loas "$S/voice-48k.loas.latm"
ffplay -nodisp -autoexit -f s16le -sample_rate 48000 -ch_layout stereo "$O/from-adts.s16le"
ffplay -nodisp -autoexit -f alaw  -sample_rate 8000 -ch_layout mono "$O/from-pcm.alaw"
ffplay -nodisp -autoexit -f mulaw -sample_rate 44100 -ch_layout stereo "$O/from-mp3.mulaw"
ffplay -nodisp -autoexit "$O/from-g726.wav"
```

若要直接检查 32 kbit/s 裸流，运行 `ffplay -nodisp -autoexit -f g726 -sample_rate 8000 -code_size 4 "$O/from-pcm-32k.g726"`。FFmpeg 7.0.2 会将本例 3,380 字节文件的最后一个短包标为 `Packet corrupt`，实际解码仍得到全部 6,760 个样本。[验证脚本](../scripts/verify-audio-examples.sh)会检查打包长度、解码样本数和波形。其他文件出现相同警告时，应先排查截断。

没有 ffplay 也能用普通播放器听：例如 `ffmpeg -v error -f s16le -sample_rate 8000 -ch_layout mono -i "$O/from-g726-32k.s16le" "$O/g726-32k.wav"`。AAC 或 Opus 文件可用 `ffprobe -v error -select_streams a:0 -show_entries stream=codec_name,profile,sample_rate,channels -of default=nw=1 "$O/from-pcm.ogg"` 检查。若原始 PCM 听起来速度翻倍、失真或有噪声，先检查采样率、声道数、端序和 A-law/µ-law，而不是仅看文件扩展名。

[AAC 解码的 FFmpeg 对比与边界](../docs/aac-decode-to-pcm.md) · [库 API 和转换矩阵](../README.md)
