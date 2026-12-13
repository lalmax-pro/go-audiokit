# Audio test files

[Chinese version](README.md)

All files use the same speech recording of about 0.85 seconds. Run `bash scripts/verify-audio-examples.sh` from the repository root to verify conversions with the included samples.

| File | Format |
|---|---|
| `voice-source.wav` | Original speech, 48 kHz mono WAV |
| `voice-8k-mono.s16le` | Raw signed 16-bit little-endian PCM, 8 kHz mono, 6,760 samples |
| `voice-48k-stereo.s16le` | Raw interleaved signed 16-bit little-endian PCM, 48 kHz stereo |
| `voice-48k.flac` | Native FLAC, 48 kHz, 16-bit stereo. Decodes to the exact bytes in `voice-48k-stereo.s16le`. |
| `voice-8k.alaw` and `voice-8k.mulaw` | Raw PCMA and PCMU, 8 kHz mono |
| `voice-48k.adts.aac` | AAC-LC in ADTS, 48 kHz stereo |
| `voice-48k.loas.latm` | LATM with LOAS sync headers, 48 kHz stereo |
| `voice-48k.raw.latm` | AudioMuxElements from the LOAS file with the sync headers removed. Decode to PCM before playback. |
| `voice-48k.opus.ogg` | Ogg Opus, 48 kHz stereo |
| `voice-48k.vorbis.ogg` | Ogg Vorbis, 48 kHz stereo, encoded with libvorbis |
| `voice-48k.alac.m4a` | ALAC in M4A, 48 kHz, 16-bit stereo. Decodes to the exact bytes in `voice-48k-stereo.s16le`. |
| `voice-44k.mp3` | MPEG-1 Layer III, 44.1 kHz stereo |

The [G.726 fixtures](../../g726/testdata/README.md) contain mono AAL2 samples at four bitrates and independent ITU reference PCM.

## Additional signals generated during verification

The [verification script](../../scripts/verify-audio-examples.sh) derives 44.1 kHz stereo s24le from the source WAV. It checks 24-bit FLAC, WAV and ALAC round trips byte for byte. The original stereo speech duplicates one recording on both channels, so separate three-second tones test channel order and separation from stereo to 5.1.

[checkaudio](../../scripts/checkaudio/main.go) analyzes decoded PCM at 8 kHz. For this speech fixture, it aligns each channel and checks duration, correlation ≥ 0.95, absolute level change < 5 dB and quiet-tail level ≤ −60 dBFS. For the tone probes, each interior 100 ms window must have a target tone above −18 and below −7 dBFS with over 20 dB separation from other test tones. These thresholds are specific to the supplied signals.

## Source, license and regeneration

Grendelkhan recorded the original speech. The stereo files were made from the mono source. FFmpeg 8.0.1 generated the derivatives, using the stereo PCM as input to the FLAC encoder. [Wikimedia Commons recording](https://commons.wikimedia.org/wiki/File:LL-Q1860_(eng)-Grendelkhan-speaking.wav) · [CC0 1.0 license](https://creativecommons.org/publicdomain/zero/1.0/)

Run the generator with a build of FFmpeg that includes the `libopus`, `libvorbis`, `libmp3lame` and ALAC encoders. Use a new or empty output directory. Different FFmpeg or encoder versions may produce different compressed bytes.

```bash
bash scripts/generate-audio-samples.sh /tmp/rebuilt-audio
```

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
