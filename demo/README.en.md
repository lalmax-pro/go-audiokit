# Go AudioKit file conversion and playback

[Chinese version](README.md)

Run these commands from the repository root. `bash scripts/verify-audio-examples.sh` checks the supplied files and prints the results directory. To choose that directory, pass `--out "$OUT"` with a new or empty directory.

## Setup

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

Use distinct input and output files. Tools replace an existing destination on success. `go-audiokit` takes `-format` and `-outformat`. The other examples use positional arguments. Run `bash scripts/verify-audio-examples.sh --player` for automated playback with a virtual audio device.

Raw PCM defaults to 44.1 kHz stereo s16le. Raw G.711 defaults to 8 kHz mono. Override both `-samplerate` and `-channels` when the file differs. The CLI reports the PCM layout and samples per channel before output resampling, padding or trimming.

## 1. PCM to AAC, Opus, G.711 and G.726

These examples take headerless s16le PCM. The inputs are 48 kHz stereo and 8 kHz mono.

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

Use `-format pcma` for A-law input or `-format pcmu` for µ-law input. Encode with `-format pcm -outformat pcma` or `-outformat pcmu`. G.711 retains the source rate and channels. G.726 takes 8 kHz mono s16le and defaults to 32 kbit/s on output. At 24 and 40 kbit/s the sample count must be a multiple of eight.

For a stereo PCM source on a multicore host, add `-aac-independent-stereo` to encode left and right concurrently. The channels use separate bit budgets and windows. Keep the default joint stereo mode when CPU time or coding efficiency matters more than time per frame.

```sh
"$D" -format pcm -samplerate 48000 -channels 2 -input "$S/voice-48k-stereo.s16le" \
  -outformat aac -aac-independent-stereo -output "$O/independent.aac"
```

## 2. G.711 and G.726 to PCM, WAV or AAC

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

The G.726 sample rate is 8 kHz. The 16, 24, 32 and 40 kbit/s bitrates use 2, 3, 4 and 5 bits per sample, respectively. The sample files use AAL2 packing with the most significant bits first. RTP G726 uses a different packing order. Check the decoded samples against the ITU reference with `cmp "$O/from-g726-32k.s16le" g726/testdata/voice_reference_32k.pcm`. Use the shipped ITU reference for 40 kbit/s as well. [G.726 reference fixtures](../g726/testdata/README.md)

Specify the bitrate for raw G.726 input. FFmpeg 7 and 8 can attenuate raw 40 kbit/s streams. Use the project decoder to produce a WAV for playback.

```sh
"$D" -format g726 -g726rate 40k -input "$O/from-pcm-40k.g726" -outformat wav -output "$O/preview.wav"
ffplay -nodisp -autoexit "$O/preview.wav"
```

## 3. AAC to PCM, Ogg Opus, PCMA and PCMU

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

The decoder can detect ADTS and LATM with LOAS sync headers. Select `latm` explicitly for raw LATM AudioMuxElements. The sample PCM and G.711 outputs are 48 kHz stereo. Mono AAC also decodes to stereo PCM in this library. Decode raw LATM to PCM for playback. Use the following command to extract raw AudioMuxElements from LOAS.

```sh
"$R" loas-to-latm "$S/voice-48k.loas.latm" "$O/extracted.latm"
cmp "$O/extracted.latm" "$S/voice-48k.raw.latm"
```

### HE-AAC v1 and v2

The [HE-AAC samples](../testdata/he/README.md) below both decode to 48 kHz stereo. Version 2 uses a mono core with parametric stereo. The WAV output carries the restored output format. AAC encoding produces LC.

```sh
for version in v1 v2; do
  "$D" -format aac -input "testdata/he/tone48-$version.adts" -outformat wav -output "$O/he-$version.wav"
  ffplay -nodisp -autoexit "$O/he-$version.wav"
done
```

## 4. Ogg Opus to PCM, AAC, PCMA and PCMU

```sh
src="$S/voice-48k.opus.ogg"
"$D" -format opus -outformat pcm  -input "$src" -output "$O/from-opus.s16le"
"$D" -format opus -outformat aac  -input "$src" -output "$O/from-opus.aac"
"$D" -format opus -outformat pcma -input "$src" -output "$O/from-opus.alaw"
"$D" -format opus -outformat pcmu -input "$src" -output "$O/from-opus.mulaw"
```

The file tool takes an Ogg Opus stream. The Go API also supports individual raw Opus packets with known boundaries. Ogg Opus uses pre-skip and the final granule position to trim encoder delay and end padding. The AAC output uses ADTS frames of 1,024 samples per channel. Player handling of AAC priming and padding varies.

## 5. MP3 to PCM, WAV, AAC, PCMA and PCMU

```sh
"$R" mp3-decode "$S/voice-44k.mp3" "$O/from-mp3.s16le"
"$D" -format mp3 -outformat wav -input "$S/voice-44k.mp3" -output "$O/from-mp3.wav"
"$D" -format mp3 -outformat aac -input "$S/voice-44k.mp3" -output "$O/from-mp3.aac"
"$M" "$S/voice-44k.mp3" pcma "$O/from-mp3.alaw"
"$M" "$S/voice-44k.mp3" pcmu "$O/from-mp3.mulaw"
```

The PCM, PCMA and PCMU outputs from this recording are 44.1 kHz stereo. The project supports MP3 as an input format.

## 6. FLAC to and from PCM, AAC and Ogg Opus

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

For raw PCM input, choose `-bitdepth 16` (the default) or `-bitdepth 24`. Both accept mono and stereo. The decoder gets the sample rate, channel count and bit depth from the FLAC stream and preserves the bit depth in the raw PCM output. Use `-f s24le` to play 24-bit raw output. AAC output requires an input sample rate supported by the AAC encoder. Ogg Opus output is resampled to 48 kHz as needed. AAC and Ogg Opus inputs produce FLAC that preserves their decoded 16-bit PCM.

## 7. WAV, Ogg Vorbis and ALAC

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

WAV and ALAC preserve the original bit depth for 16-bit and 24-bit mono or stereo PCM. For raw 24-bit input, pass `-bitdepth 24`. For playback of raw 24-bit output, pass `-f s24le`. Vorbis decodes to s16le. Select `-format vorbis` or `-format opus` to match the codec in an Ogg input. Select `-format alac` for M4A files containing ALAC.

## Playback and inspection

`-nodisp -autoexit` plays without opening a video window and exits at the end. Pass the actual sample format, sample rate and channel layout for raw audio.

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

To inspect the raw 32 kbit/s file, run `ffplay -nodisp -autoexit -f g726 -sample_rate 8000 -code_size 4 "$O/from-pcm-32k.g726"`. FFmpeg 7.0.2 flags the short final packet of this 3,380-byte example as `Packet corrupt`. The decoder still returns all 6,760 samples. The [verification script](../scripts/verify-audio-examples.sh) checks the packed length, decoded sample count and waveform. For other recordings, check for truncation before interpreting a similar warning.

To play without ffplay, wrap the raw output in WAV with `ffmpeg -v error -f s16le -sample_rate 8000 -ch_layout mono -i "$O/from-g726-32k.s16le" "$O/g726-32k.wav"`. Inspect an AAC or Opus file with `ffprobe -v error -select_streams a:0 -show_entries stream=codec_name,profile,sample_rate,channels -of default=nw=1 "$O/from-pcm.ogg"`. If raw PCM plays at the wrong speed or sounds distorted, check the sample rate, channel count, byte order and G.711 law.

[AAC comparison with FFmpeg](../docs/aac-decode-to-pcm.en.md) · [Go API and conversion matrix](../README.en.md)
