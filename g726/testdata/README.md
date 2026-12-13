# G.726 speech regression fixtures

Source: [LL-Q1860 (eng)-Grendelkhan-speaking.wav](https://commons.wikimedia.org/wiki/File:LL-Q1860_(eng)-Grendelkhan-speaking.wav), recorded by Grendelkhan, [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/). SHA-256 of the original 48 kHz mono WAV:
`07788e4e92c4f38c33a2dacf1c7707fb9d3684be16528e5e6e6b7550c94684a2`.

The 32 kbit/s bitstream is the exact clip from the comparison benchmark:
[`voice_cc0_aal2.g726` in unitedrhino/audio at `8c23c85`](https://github.com/unitedrhino/audio/blob/8c23c85201bbebd21c436774ed5ecaddeb9c7443/g726/testdata/voice_cc0_aal2.g726).
The 16 and 24 kbit/s bitstreams were encoded from that same recording with FFmpeg 7.0.2:

```sh
ffmpeg -v error -i voice_cc0.wav -ar 8000 -ac 1 -c:a g726 -b:a 16k -f g726 voice_aal2_16k.g726
ffmpeg -v error -i voice_cc0.wav -af aresample=8000,atrim=end_sample=6760 \
  -ac 1 -c:a g726 -b:a 24k -f g726 voice_aal2_24k.g726
```

The 40 kbit/s bitstream was generated with the [ITU-T G.191 G.726 reference](https://github.com/openitu/STL/tree/cbacae95828179f1238967608e1b91cd515a0261/src/g726).
Its input is the same recording converted to 8 kHz mono µ-law
(`-af aresample=8000,atrim=end_sample=6760 -ac 1 -f mulaw`), with one µ-law
byte widened to each short supplied to `G726_encode`; use law `'0'`,
five bits per code, and reset at the start. Use 6,760 samples for the
3- and 5-bit modes so the last byte has no padded codeword.
The encoder test uses the same µ-law input expanded to s16le by FFmpeg
(`-f mulaw -ar 8000 -ac 1 -i voice.ulaw -f s16le voice_input_40k.pcm`).

All bitstreams are packed most-significant-bit first (AAL2 order), **not**
the order of RFC 3551 G726 RTP payloads. All four PCM reference files were
generated independently with the pinned G.191 `G726_decode` implementation.
Unpack the codewords in stream order and use one state, reset at the start.
The stock G.191 API returns companded PCM; for linear s16le, tap the signed
reconstructed `sr` value instead of the returned `sd` and scale it by four
before writing little-endian samples. Do not alter predictor state or
quantizer calculations. Neither ITU source code nor official ITU test vectors
are bundled. The Go tests use the committed fixtures and need neither
FFmpeg nor ITU tooling.

The check expects exact PCM from the reference for every sample and exact
agreement between continuous, 20 ms, single-byte, and irregular input chunks.
The FFmpeg decoder is not the bit-exact oracle for this check; in particular
its 40 kbit/s pole-zero predictor update differs from G.726's rate-specific rule.

## Playback

On the supplied 40 kbit/s sample, direct raw playback through FFmpeg 7 and 8 is quieter than the project decoder. Use the [WAV preview instructions](../../demo/README.en.md) to listen. The [verification script](../../scripts/verify-audio-examples.sh) compares the decoded fixtures with the ITU PCM and independently checks byte counts, duration and waveforms for newly encoded files.

## Fixture SHA-256

```
fcdeb938a8fb76de59714087c9263c151ed221be89147cbc6d9a9a015229db4d  voice_aal2_16k.g726
7aead5225af627164b0b535abd2963a08765972238633b914713026a4dceee70  voice_aal2_24k.g726
4237609212a3da828e052877acd5a67b18bc3070c305b4f5c8d34bc2a621c9fd  voice_aal2_32k.g726
3cd2498beac83b544885541122cd2875c64259980e46960e203d494096b30421  voice_aal2_40k.g726
4442cd798a81b4bc3f6103dc1085226726574184cc7f2c7bc2311e299d942161  voice_input_40k.pcm
378730552a62676ea348de1c8413d470f53955cb693e81e219119888f131ea96  voice_reference_16k.pcm
6ebeca1ca1835aba434e4de725fbec7b642f2b930f255020279e3e17f74903f3  voice_reference_24k.pcm
b75e44446326a67add86af913b6c060f803aac3c74a9042cc31cb7876167df47  voice_reference_32k.pcm
8c1ba9a437509f5f7a412169267b33489c43a95ae61562f48519ddf6b10397e3  voice_reference_40k.pcm
```
