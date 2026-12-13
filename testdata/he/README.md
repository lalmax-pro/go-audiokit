# HE-AAC reference streams

The nine ADTS files exercise dual-rate AAC decoding. The v1 streams use stereo AAC-LC with Spectral Band Replication (SBR). The v2 streams use a mono core with SBR and parametric stereo (PS). [SHA256SUMS](SHA256SUMS) pins the exact files used for regression testing.

| Files | Output | Core | Samples per channel | Source |
|---|---|---|---:|---|
| `tone32-v1.adts`, `tone32-v2.adts` | 32 kHz | 16 kHz | 102,400 | Stereo tones |
| `tone44-v1.adts`, `tone44-v2.adts` | 44.1 kHz | 22.05 kHz | 139,264 | Stereo tones |
| `tone48-v1.adts`, `tone48-v2.adts` | 48 kHz | 24 kHz | 149,504 | Stereo tones |
| `voice48-v1.adts`, `voice48-v2.adts` | 48 kHz | 24 kHz | 47,104 | [CC0 speech](../audio/README.en.md) |
| `phase48-v2.adts` | 48 kHz | 24 kHz | 67,584 | Synthetic phase changes |

## Verification

```sh
go test ./api -run '^TestHEAAC$' -count=1
AUDIOKIT_REFERENCE=1 go test ./api -run '^TestHEAAC$' -count=1 -v
bash scripts/verify-audio-examples.sh --player
```

The first test runs entirely in Go and checks stream fragmentation, rate, channel layout and sample count. The tone tests require at least a 6:1 amplitude ratio between intended and leaked signals. A fourth difference suppresses low frequencies to test reconstructed high-band energy. The phase stream must reach quadrature. The second command runs FFmpeg and compares each channel against the same compressed input. Correlation must exceed 0.999 for speech and tones, and 0.99 for the changing phase sequence. The RMS amplitude ratio must be between 0.9 and 1.1. These limits apply to this corpus only.

The full script also checks the profile with ffprobe, remuxes to LOAS/LATM, compares both PCM results byte for byte, re-encodes to AAC-LC and plays the PCM and LC streams through ffplay with a virtual audio device.

On December 13, 2026 with FFmpeg 7.0.2 the lowest per-channel correlation was 0.999999788 for the eight Apple-encoded streams and 0.996144649 for the synthetic phase sequence. All nine output lengths matched the reference. The phase sequence had the largest amplitude difference, with an RMS ratio of 1.077 on the right channel.

## Reproduction

Use macOS AudioToolbox via `afconvert` for the eight speech and tone files. FFmpeg remuxes the packets without encoding them again. Encoder versions can produce different packets. Run from the repository root in Bash.

```bash
set -eu
d=$(mktemp -d)
ffmpeg -v error -f lavfi -i 'aevalsrc=0.3*sin(2*PI*440*t)+0.1*sin(2*PI*12000*t)|0.3*sin(2*PI*990*t)+0.1*sin(2*PI*13000*t):s=48000:d=3' "$d/tone48.wav"
ffmpeg -v error -i "$d/tone48.wav" -ar 44100 "$d/tone44.wav"
ffmpeg -v error -i "$d/tone48.wav" -ar 32000 "$d/tone32.wav"
ffmpeg -v error -f s16le -ar 48000 -ac 2 -i testdata/audio/voice-48k-stereo.s16le "$d/voice48.wav"
make_pair() {
  afconvert -f m4af -d aach -b "$2" "$d/$1.wav" "$d/$1-v1.m4a"
  afconvert -f m4af -d aacp -b "$3" "$d/$1.wav" "$d/$1-v2.m4a"
  for version in v1 v2; do
    ffmpeg -v error -i "$d/$1-$version.m4a" -c:a copy -f adts "$d/$1-$version.adts"
  done
}
make_pair tone48 56000 32000
make_pair tone44 48000 32000
make_pair tone32 40000 24000
make_pair voice48 56000 32000
python3 scripts/aacparams/phase.py "$d/phase48-v2.adts"
```

[phase.py](../../scripts/aacparams/phase.py) creates a mono AAC-LC carrier with FFmpeg and writes synthetic SBR and PS fields, including frequency and time deltas for IPD and OPD. See [AAC parameters](../../docs/aac-parameters.md) for the measurement procedure.
