#!/usr/bin/env bash
set -euo pipefail

if [[ "$#" -ne 1 || "$1" = "--help" || "$1" = "-h" ]]; then
  echo "Usage: bash scripts/generate-audio-samples.sh EMPTY_OUTPUT_DIR"
  echo 'Requires Go and FFmpeg with the aac, alac, libopus, libvorbis and libmp3lame encoders.'
  [[ "$#" -eq 1 ]] && exit 0
  exit 2
fi
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
command -v ffmpeg >/dev/null || { echo 'FFmpeg is required to regenerate the samples.' >&2; exit 1; }
command -v go >/dev/null || { echo 'Go is required to regenerate the raw LATM sample.' >&2; exit 1; }
mkdir -p -- "$1"
out=$(cd -- "$1" && pwd)
[[ -z "$(ls -A -- "$out")" ]] || { echo "Output directory is not empty: $out" >&2; exit 2; }
source="$root/testdata/audio/voice-source.wav"
ff=(ffmpeg -hide_banner -nostdin -loglevel error -n -i "$source")
"${ff[@]}" -af 'aresample=8000,atrim=end_sample=6760' -ac 1 -f s16le "$out/voice-8k-mono.s16le"
"${ff[@]}" -ar 48000 -ac 2 -f s16le "$out/voice-48k-stereo.s16le"
raw48=(ffmpeg -hide_banner -nostdin -loglevel error -n -f s16le -ar 48000 -ac 2 -i "$out/voice-48k-stereo.s16le")
"${raw48[@]}" -c:a flac "$out/voice-48k.flac"
"${raw48[@]}" -c:a libvorbis -q:a 4 "$out/voice-48k.vorbis.ogg"
"${raw48[@]}" -c:a alac "$out/voice-48k.alac.m4a"
"${ff[@]}" -af 'aresample=8000,atrim=end_sample=6760' -ac 1 -c:a pcm_alaw -f alaw "$out/voice-8k.alaw"
"${ff[@]}" -af 'aresample=8000,atrim=end_sample=6760' -ac 1 -c:a pcm_mulaw -f mulaw "$out/voice-8k.mulaw"
"${ff[@]}" -ar 48000 -ac 2 -c:a aac -profile:a aac_low -b:a 96k -f adts "$out/voice-48k.adts.aac"
"${ff[@]}" -ar 48000 -ac 2 -c:a aac -profile:a aac_low -b:a 96k -smc-interval 3 -f latm "$out/voice-48k.loas.latm"
"${ff[@]}" -ar 48000 -ac 2 -c:a libopus -b:a 64k "$out/voice-48k.opus.ogg"
"${ff[@]}" -ar 44100 -ac 2 -c:a libmp3lame -b:a 96k "$out/voice-44k.mp3"
(cd "$root" && CGO_ENABLED=0 go run ./examples/audio-raw loas-to-latm "$out/voice-48k.loas.latm" "$out/voice-48k.raw.latm")
printf 'Samples generated in %s\n' "$out"
