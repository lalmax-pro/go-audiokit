# MP3 input: decoding and transcoding

The library decodes MP3; it does not encode MP3. The decoder is a pinned, pure-Go dependency (`github.com/hajimehoshi/go-mp3`). A normal module build resolves it: do not upgrade the decoder separately to run these examples.

## Run the shipped recording

From the repository root:

```sh
O="$(mktemp -d)"
CGO_ENABLED=0 go build -trimpath -o "$O/go-audiokit-raw" ./examples/audio-raw
CGO_ENABLED=0 go build -trimpath -o "$O/go-audiokit-mp3" ./examples
src=testdata/audio/voice-44k.mp3
"$O/go-audiokit-raw" mp3-decode "$src" "$O/decoded.s16le"
"$O/go-audiokit-mp3" "$src" aac  "$O/encoded.aac"
"$O/go-audiokit-mp3" "$src" pcma "$O/encoded.alaw"
"$O/go-audiokit-mp3" "$src" pcmu "$O/encoded.mulaw"
```

The PCM file contains signed, little-endian 16-bit samples interleaved across two channels. The decoder reports the source sample rate and outputs stereo even for mono MP3. AAC output is ADTS AAC-LC. The G.711 helpers compand each decoded PCM sample with A-law or µ-law; **they do not downsample to 8 kHz or downmix to mono**. For this particular 44.1 kHz recording:

```sh
ffplay -nodisp -autoexit -f s16le -sample_rate 44100 -ch_layout stereo "$O/decoded.s16le"
ffplay -nodisp -autoexit -f alaw -sample_rate 44100 -ch_layout stereo "$O/encoded.alaw"
ffplay -nodisp -autoexit "$O/encoded.aac"
```

For telephony at 8 kHz mono, explicitly resample and downmix *before* companding. Renaming a file, changing its extension, or playing 44.1 kHz interleaved samples at 8 kHz does not convert them.

## Go entry points

| Input and delivery model | API |
|---|---|
| Complete MP3 bytes → complete AAC | `api.MP3ToAACBytes(mp3Data)` |
| Complete MP3 bytes → complete G.711 | `api.MP3ToPCMABytes(mp3Data)`, `api.MP3ToPCMUBytes(mp3Data)`, or `api.MP3ToG711Bytes(mp3Data, law)` |
| Reader → AAC or G.711 writer | `api.MP3ToAAC(writer, reader)` or `api.MP3ToG711(writer, reader, law)` |
| Reader → PCM stream | `api.NewMP3Decoder(reader)`. Read `Info()` for the sample rate, channels and bit depth. |
| Reader → PCM writer | `api.MP3ToPCM(writer, reader)` returns the PCM format after copying the samples. |
| MP3 file → WAV or raw PCM | `api.TranscodeFile` with `api.FormatMP3` as input and `api.FormatWAV` or `api.FormatPCM` as output. |

Use `"alaw"` or `"pcma"` for A-law, and `"ulaw"` or `"pcmu"` for µ-law. Use the writer APIs for large files and the `Bytes` helpers for in-memory clips.

```go
func copyMP3PCM(src io.Reader, dst io.Writer) error {
    _, err := api.MP3ToPCM(dst, src)
    return err
}
```

The snippet imports `io` and `github.com/lalmax-pro/go-audiokit/api`. The caller owns the underlying reader. An AAC encoder can return an empty encoded frame during priming or while waiting for a full frame.

## Verification

```sh
CGO_ENABLED=0 go test ./api -run '^TestMP3AudioSampleConversionsDrainInput$' -count=1
bash scripts/verify-audio-examples.sh
```

[Complete commands and playback](../demo/README.en.md) · [Sample provenance](../testdata/audio/README.en.md) · [Implementation summary](../MP3_IMPLEMENTATION_SUMMARY.md)
