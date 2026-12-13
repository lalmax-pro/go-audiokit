# Decode AAC to PCM and compare with FFmpeg

[Chinese version](aac-decode-to-pcm.md)

Run these commands from the repository root. Decode the same input with both implementations. Check the format, duration and sample counts before comparing waveforms. Account for container differences, level changes and codec delay when interpreting the results.

## Decode the included AAC samples

```sh
S=testdata/audio
O="$(mktemp -d)"
CGO_ENABLED=0 go build -trimpath -o "$O/go-audiokit" ./demo
"$O/go-audiokit" -format aac -aactransport adts -input "$S/voice-48k.adts.aac" -output "$O/adts.s16le"
"$O/go-audiokit" -format aac -aactransport loas -input "$S/voice-48k.loas.latm" -output "$O/loas.s16le"
"$O/go-audiokit" -format aac -aactransport latm -input "$S/voice-48k.raw.latm" -output "$O/latm.s16le"
cmp "$O/loas.s16le" "$O/latm.s16le"
```

- **ADTS and LOAS** have sync headers. Omit `-aactransport` or set it to `auto` to detect them.
- **Raw LATM** in this repository consists of AudioMuxElements with their LOAS headers removed. Select `latm` explicitly. The included LOAS and raw LATM streams share the same payload, so their decoded PCM should match byte for byte.
- For ALAC in M4A, use `-format alac`. For AAC in MP4/M4A, extract ADTS without re-encoding before using `-format aac`. Run `ffmpeg -i input.m4a -map 0:a:0 -c:a copy -f adts output.aac` in a separate directory.

## Play raw PCM

The output is interleaved signed 16-bit little-endian PCM. All three sample files decode to **48 kHz stereo**. For other inputs, use the `Sample Rate` and `Channels` values printed by the demo. Mono LC produces dual mono. HE-AAC v2 can carry real stereo parameters in a mono core stream.

```sh
ffplay -nodisp -autoexit -f s16le -sample_rate 48000 -ch_layout stereo "$O/adts.s16le"
# For this stereo sample, the demo can also write WAV directly.
"$O/go-audiokit" -format aac -input "$S/voice-48k.adts.aac" -outformat wav -output "$O/adts.wav"
```

Use raw PCM output for 3–6 channels. The first three channels are left, right and center. The 4.0 layout adds back center, 5.0 adds rear left and rear right, and 5.1 places LFE before the rear pair. Use `-ch_layout 5.1` for six channels and set the actual sample rate.

To get the PCM duration in seconds, divide the demo's `Samples per channel` by the sample rate. You can also divide the file size in bytes by two, the channel count and the sample rate. AAC-LC carries 1,024 samples per channel per frame. ADTS lacks universal trim information for priming and end padding, so the original and decoded files may differ in sample count.

## Compare the two decoders

```sh
"$O/go-audiokit" compare-aac -input "$S/voice-48k.adts.aac" \
  -demo-output "$O/demo-reference.s16le" -ffmpeg-output "$O/ffmpeg-reference.s16le"
```

The command uses `ffmpeg` from PATH. To choose a different binary, use `-ffmpeg /path/to/ffmpeg`. Start with the stereo ADTS sample. `-aactransport latm` configures only the Go decoder.

The output reports the demo's decoded samples per channel, both PCM byte counts, the exact-match percentage, correlation, mean absolute error (MAE), root mean square error (RMSE) and maximum absolute error. `Compared Samples` counts the interleaved PCM values compared across all channels.

1. The command compares the overlapping prefix and leaves any offset between the two outputs as-is. If their lengths differ, check priming, end padding, sample rate and channel layout first.
2. A successful exit means the comparison ran. To compare mono AAC with tools that preserve mono, put both outputs in the same channel layout before comparing them.
3. Use `cmp` for exact equality when the payload and decoder are the same, as with the included LOAS and raw LATM files. For independent decoders, align the outputs and interpret correlation, error metrics and playback together.

The [verification script](../scripts/verify-audio-examples.sh) checks the stereo ADTS and LOAS fixtures separately. Both decoders must produce the same nonzero PCM byte count, and correlation must exceed 0.999. For each fixture in this run, both decoders produced 167,936 bytes (41,984 samples per channel) with a correlation of 0.999150.

[Conversion and playback commands](../demo/README.en.md) · [Audio samples](../testdata/audio/README.en.md)


## HE-AAC v1 and v2

Dual-rate HE-AAC emits 2,048 samples per channel per access unit. The decoder accepts explicit or in-band signaling. Single-rate SBR and 960-sample AAC frames are unsupported. Encoding targets AAC-LC. The [reference suite](../testdata/he/README.md) checks stereo separation, high-frequency energy, phase and PCM agreement with FFmpeg.
