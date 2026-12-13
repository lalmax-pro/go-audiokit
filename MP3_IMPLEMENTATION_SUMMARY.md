# MP3 input

[NewMP3Decoder](api/mp3_api.go) wraps the pure-Go MP3 reader as a [PCMDecoder](api/pcm_stream.go). It exposes the input sample rate and emits stereo s16le. The supplied MP3 decodes at 44.1 kHz. PCMA and PCMU outputs preserve that rate and channel count.

[File conversion](api/transcode_file.go) uses this reader for every supported MP3 destination. `MP3ToAAC` drains the encoder at EOF. `MP3ToG711` selects A-law or µ-law. Functions ending in `Bytes` collect the full result in memory.

See the [MP3 guide](encoder/MP3_SUPPORT.md), [file example](examples/mp3_transcode_example.go), [raw example](examples/audio-raw) and [regression test](api/mp3_audio_samples_test.go).

```sh
CGO_ENABLED=0 go test ./api -run '^TestMP3AudioSampleConversionsDrainInput$' -count=1
bash scripts/verify-audio-examples.sh
```
