#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'HELP'
Usage: bash scripts/verify-audio-examples.sh [--out EMPTY_DIR] [--player]
Builds the Go AudioKit CLI and examples, tests the library, and verifies 156
speech conversions, 26 channel probes and 9 HE-AAC vectors. Requires Go, FFmpeg and FFprobe.
Outputs and copyable ffplay commands are kept in the requested directory or a
new temporary directory. --player also runs ffplay to EOF with SDL dummy audio.
No system audio is played and a non-empty directory is never overwritten.
HELP
}

requested=
player=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --player) player=1; shift ;;
    --out)
      [[ $# -ge 2 && -n "$2" ]] || { usage >&2; exit 2; }
      requested=$2; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
  esac
done

tools=(go ffmpeg ffprobe)
if [[ "$player" = 1 ]]; then tools+=(ffplay); fi
for tool in "${tools[@]}"; do
  command -v "$tool" >/dev/null || { printf 'Required tool not found: %s\n' "$tool" >&2; exit 1; }
done

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
if [[ -n "$requested" ]]; then
  mkdir -p -- "$requested"
  out=$(cd -- "$requested" && pwd -P)
else
  out=$(mktemp -d "${TMPDIR:-/tmp}/go-audiokit.XXXXXX")
fi
[[ -z "$(ls -A -- "$out")" ]] || { printf 'Output directory is not empty: %s\n' "$out" >&2; exit 2; }
printf 'Artifacts: %s\n' "$out"
mkdir "$out/bin" "$out/input" "$out/output" "$out/logs"
cp "$root/testdata/audio/"voice-* "$out/input/"
cp "$root/g726/testdata/"voice_aal2_*k.g726 "$out/input/"
trap 'code=$?; echo "Failed near line ${LINENO}; see $out/logs" >&2; exit "$code"' ERR

export CGO_ENABLED=0
(
  cd "$root"
  go build -trimpath -o "$out/bin/checkaudio" ./scripts/checkaudio
  go build -trimpath -o "$out/bin/go-audiokit" ./demo
  go build -trimpath -o "$out/bin/go-audiokit-raw" ./examples/audio-raw
  go build -trimpath -o "$out/bin/go-audiokit-mp3" ./examples
  AUDIOKIT_REFERENCE=1 go test -count=1 -v ./...
) > "$out/logs/go.txt" 2>&1
d="$out/bin/go-audiokit"
r="$out/bin/go-audiokit-raw"
m="$out/bin/go-audiokit-mp3"
in="$out/input"
o="$out/output"
play="$out/PLAYBACK.txt"
printf '# Run any command below from Bash. ffplay is optional.\n' > "$play"
n=0
played=0
player_pids=()

fail() {
  printf 'FAIL: %s (see %s/logs)\n' "$*" "$out" >&2
  exit 1
}

run() {
  local label=$1; shift
  if ! "$@" > "$out/logs/$label.command.txt" 2>&1; then
    cat "$out/logs/$label.command.txt" >&2
    fail "$label"
  fi
}

wait_players() {
  local pid
  for pid in ${player_pids[@]+"${player_pids[@]}"}; do
    wait "$pid" || fail "ffplay error (see player logs)"
  done
  player_pids=()
}

playline() {
  { printf '%q ' ffplay -nodisp -autoexit "$@"; printf '\n'; } >> "$play"
  if [[ "$player" = 1 ]]; then
    local log="$out/logs/player-$played.txt"
    # Independent dummy devices allow four checks to run concurrently.
    (
      SDL_AUDIODRIVER=dummy ffplay -v error -nostats -nodisp -autoexit "$@" </dev/null >"$log" 2>&1 ||
        fail "ffplay exited with error for $*"
      [[ ! -s "$log" ]] || { cat "$log" >&2; fail "ffplay error for $*"; }
    ) &
    player_pids+=("$!")
    played=$((played+1))
    if [[ ${#player_pids[@]} -eq 4 ]]; then wait_players; fi
  fi
}

sound() {
  local label=$1 file=$2 codec=$3 rate=$4 channels=$5 format=${6:-auto}
  local flags=() layout meta duration peak
  [[ -s "$file" ]] || fail "$label missing or empty: $file"
  case "$format" in
    s16le|s24le|alaw|mulaw)
      layout=mono; [[ "$channels" = 2 ]] && layout=stereo
      flags=(-f "$format" -sample_rate "$rate" -ch_layout "$layout") ;;
    loas) flags=(-f loas) ;;
    auto) ;;
    *) fail "unknown verification format $format" ;;
  esac
  # Bash 3.2 with nounset treats an empty array as unbound.
  meta=$(ffprobe -v error ${flags[@]+"${flags[@]}"} -select_streams a:0 \
    -show_entries stream=codec_name,sample_rate,channels -of default=nw=1 "$file") ||
    fail "$label cannot be probed"
  grep -qx "codec_name=$codec" <<< "$meta" || fail "$label expected codec $codec, got $meta"
  grep -qx "sample_rate=$rate" <<< "$meta" || fail "$label expected $rate Hz, got $meta"
  grep -qx "channels=$channels" <<< "$meta" || fail "$label expected $channels channels, got $meta"
  ffmpeg -hide_banner -nostdin -xerror -v info -nostats -progress "$out/logs/$label.progress" \
    ${flags[@]+"${flags[@]}"} -i "$file" -map 0:a:0 -af volumedetect -ar 8000 -f s16le "$out/logs/$label.check.pcm" \
    >/dev/null 2>"$out/logs/$label.ffmpeg.txt" || fail "$label independent FFmpeg decode failed"
  duration=$(awk -F= '$1=="out_time_us" && $2 ~ /^[0-9]+$/ {t=$2} END {print t+0}' "$out/logs/$label.progress")
  peak=$(awk '/max_volume:/ {v=$(NF-1)} END {print v}' "$out/logs/$label.ffmpeg.txt")
  awk -v d="$duration" 'BEGIN {exit !(d>=820000 && d<=1100000)}' ||
    fail "$label unexpected duration: $duration µs for a roughly 0.85 s clip"
  awk -v peak="$peak" 'BEGIN {exit !(peak ~ /^-?[0-9]+(\.[0-9]+)?$/ && peak > -20 && peak < -1)}' ||
    fail "$label silent or overloaded audio: peak $peak dB"
  run "$label-quality" "$out/bin/checkaudio" "$in/voice-8k-mono.s16le" "$channels" "$out/logs/$label.check.pcm"
  playline ${flags[@]+"${flags[@]}"} "$file"
  n=$((n+1))
  printf '[%02d] PASS  %s (%s, %s Hz, %s ch, %s ms)\n' "$n" "$label" "$codec" "$rate" "$channels" "$((duration/1000))"
}

run pcm-to-aac "$d" -format pcm -samplerate 48000 -channels 2 -input "$in/voice-48k-stereo.s16le" -outformat aac -output "$o/pcm-to-aac.aac"
sound pcm-to-aac "$o/pcm-to-aac.aac" aac 48000 2
run pcm-to-aac-independent "$d" -format pcm -samplerate 48000 -channels 2 -input "$in/voice-48k-stereo.s16le" -outformat aac -aac-independent-stereo -output "$o/pcm-to-aac-independent.aac"
sound pcm-to-aac-independent "$o/pcm-to-aac-independent.aac" aac 48000 2
run pcm-to-opus "$d" -format pcm -samplerate 48000 -channels 2 -input "$in/voice-48k-stereo.s16le" -outformat opus -output "$o/pcm-to-opus.ogg"
sound pcm-to-opus "$o/pcm-to-opus.ogg" opus 48000 2
run pcm-to-flac "$d" -format pcm -samplerate 48000 -channels 2 -input "$in/voice-48k-stereo.s16le" -outformat flac -output "$o/pcm-to-flac.flac"
sound pcm-to-flac "$o/pcm-to-flac.flac" flac 48000 2
ffmpeg -nostdin -v error -xerror -i "$o/pcm-to-flac.flac" -f s16le "$out/logs/flac-reference.s16le"
cmp "$in/voice-48k-stereo.s16le" "$out/logs/flac-reference.s16le"

run flac-to-pcm "$d" -format flac -input "$in/voice-48k.flac" -outformat pcm -output "$o/flac-to-pcm.s16le"
sound flac-to-pcm "$o/flac-to-pcm.s16le" pcm_s16le 48000 2 s16le
cmp "$in/voice-48k-stereo.s16le" "$o/flac-to-pcm.s16le"
run flac-to-aac "$d" -format flac -input "$in/voice-48k.flac" -outformat aac -output "$o/flac-to-aac.aac"
sound flac-to-aac "$o/flac-to-aac.aac" aac 48000 2
run flac-to-aac-independent "$d" -format flac -input "$in/voice-48k.flac" -outformat aac -aac-independent-stereo -output "$o/flac-to-aac-independent.aac"
sound flac-to-aac-independent "$o/flac-to-aac-independent.aac" aac 48000 2
cmp "$o/pcm-to-aac-independent.aac" "$o/flac-to-aac-independent.aac" || fail "independent stereo differs for lossless inputs"
run flac-to-opus "$d" -format flac -input "$in/voice-48k.flac" -outformat opus -output "$o/flac-to-opus.ogg"
sound flac-to-opus "$o/flac-to-opus.ogg" opus 48000 2

for law in alaw mulaw; do
  if [[ "$law" = alaw ]]; then g711=pcma; flag=alaw; else g711=pcmu; flag=ulaw; fi
  run "pcm-to-$g711" "$d" -format pcm -samplerate 8000 -channels 1 -input "$in/voice-8k-mono.s16le" -outformat "$g711" -output "$o/pcm-to-$g711.$law"
  sound "pcm-to-$g711" "$o/pcm-to-$g711.$law" "pcm_$law" 8000 1 "$law"
  run "$law-to-aac" "$d" -format g711 -g711type "$flag" -samplerate 8000 -channels 1 -input "$in/voice-8k.$law" -output "$o/$law-to-aac.aac"
  sound "$law-to-aac" "$o/$law-to-aac.aac" aac 8000 1
  run "$law-to-pcm" "$r" g711-decode "$flag" "$in/voice-8k.$law" "$o/$law-to-pcm.s16le"
  sound "$law-to-pcm" "$o/$law-to-pcm.s16le" pcm_s16le 8000 1 s16le
  ffmpeg -v error -xerror -f "$law" -sample_rate 8000 -ch_layout mono -i "$in/voice-8k.$law" \
    -f s16le "$out/logs/$law-reference.s16le"
  cmp "$o/$law-to-pcm.s16le" "$out/logs/$law-reference.s16le"
done

for kb in 16 24 32 40; do
  bits=$((kb/8))
  src="$in/voice_aal2_${kb}k.g726"
  run "g726-${kb}k-to-pcm" "$r" g726-decode "$kb" "$src" "$o/g726-${kb}k-to-pcm.s16le"
  cmp "$o/g726-${kb}k-to-pcm.s16le" "$root/g726/testdata/voice_reference_${kb}k.pcm"
  sound "g726-${kb}k-to-pcm" "$o/g726-${kb}k-to-pcm.s16le" pcm_s16le 8000 1 s16le
  run "g726-${kb}k-to-aac" "$d" -format g726 -g726rate "${kb}k" -samplerate 8000 -channels 1 -input "$src" -output "$o/g726-${kb}k-to-aac.aac"
  sound "g726-${kb}k-to-aac" "$o/g726-${kb}k-to-aac.aac" aac 8000 1
  encoded="$o/pcm-to-g726-${kb}k.g726"
  decoded="$o/pcm-to-g726-${kb}k-decoded.s16le"
  run "pcm-to-g726-${kb}k" "$r" g726-encode "$kb" "$in/voice-8k-mono.s16le" "$encoded"
  [[ $(wc -c < "$encoded") -eq $((6760*bits/8)) ]] || fail "wrong compressed length at ${kb}k"
  run "pcm-to-g726-${kb}k-roundtrip" "$r" g726-decode "$kb" "$encoded" "$decoded"
  [[ $(wc -c < "$decoded") -eq $((6760*2)) ]] || fail "wrong decoded length at ${kb}k"
  ffmpeg -nostdin -v error -f g726 -code_size "$bits" -sample_rate 8000 -i "$encoded" -f s16le "$out/logs/g726-$kb.ext.pcm"
  [[ $(wc -c < "$out/logs/g726-$kb.ext.pcm") -eq 13520 ]] || fail "G.726 external sample count at ${kb}k"
  reference="$in/voice-8k-mono.s16le"
  if [[ "$kb" = 40 ]]; then
    # FFmpeg 7/8 attenuates even the ITU 40k fixture. Compare like decoders
    # here and check the standard round trip against the original below.
    reference="$out/logs/g726-40-itu-ffmpeg.pcm"
    ffmpeg -nostdin -v error -f g726 -code_size 5 -sample_rate 8000 -i "$src" -f s16le "$reference"
    preview="$o/pcm-to-g726-40k-preview.wav"
    run g726-preview "$d" -format g726 -g726rate 40k -input "$encoded" -outformat wav -output "$preview"
    ffmpeg -nostdin -xerror -v error -i "$preview" -f s16le "$out/logs/g726-40-preview.pcm"
    cmp "$decoded" "$out/logs/g726-40-preview.pcm"
    echo '# Use the standard decoder for 40 kbit/s. FFmpeg 7/8 raw G.726 playback is quieter.' >> "$play"
    playline "$preview"
  else
    playline -f g726 -code_size "$bits" -sample_rate 8000 "$encoded"
  fi
  run "g726-$kb-external" "$out/bin/checkaudio" "$reference" 1 "$out/logs/g726-$kb.ext.pcm"
  sound "pcm-to-g726-${kb}k" "$decoded" pcm_s16le 8000 1 s16le
done

for prefix in opus adts loas latm; do
  case "$prefix" in
    opus) source="$in/voice-48k.opus.ogg"; opts=(-format opus); targets=(pcm aac pcma pcmu flac) ;;
    adts) source="$in/voice-48k.adts.aac"; opts=(-format aac -aactransport adts); targets=(pcm opus pcma pcmu flac) ;;
    loas) source="$in/voice-48k.loas.latm"; opts=(-format aac -aactransport loas); targets=(pcm opus pcma pcmu flac) ;;
    latm) source="$in/voice-48k.raw.latm"; opts=(-format aac -aactransport latm); targets=(pcm opus pcma pcmu flac) ;;
  esac
  for target in "${targets[@]}"; do
    case "$target" in
      pcm) ext=s16le; codec=pcm_s16le; raw=s16le ;;
      aac) ext=aac; codec=aac; raw=auto ;;
      opus) ext=ogg; codec=opus; raw=auto ;;
      pcma) ext=alaw; codec=pcm_alaw; raw=alaw ;;
      pcmu) ext=mulaw; codec=pcm_mulaw; raw=mulaw ;;
      flac) ext=flac; codec=flac; raw=auto ;;
    esac
    label="$prefix-to-$target"
    run "$label" "$d" "${opts[@]}" -input "$source" -outformat "$target" -output "$o/$label.$ext"
    sound "$label" "$o/$label.$ext" "$codec" 48000 2 "$raw"
  done
  ffmpeg -nostdin -v error -xerror -i "$o/$prefix-to-flac.flac" -f s16le "$out/logs/$prefix-flac-reference.s16le"
  cmp "$o/$prefix-to-pcm.s16le" "$out/logs/$prefix-flac-reference.s16le"
done
cmp "$o/loas-to-pcm.s16le" "$o/latm-to-pcm.s16le"

run pcm-to-wav "$d" -format pcm -samplerate 48000 -channels 2 -input "$in/voice-48k-stereo.s16le" -outformat wav -output "$o/pcm-to-wav.wav"
sound pcm-to-wav "$o/pcm-to-wav.wav" pcm_s16le 48000 2
run wav-to-pcm "$d" -format wav -input "$o/pcm-to-wav.wav" -outformat pcm -output "$o/wav-to-pcm.s16le"
sound wav-to-pcm "$o/wav-to-pcm.s16le" pcm_s16le 48000 2 s16le
cmp "$in/voice-48k-stereo.s16le" "$o/wav-to-pcm.s16le"

run pcm-to-vorbis "$d" -format pcm -samplerate 48000 -channels 2 -input "$in/voice-48k-stereo.s16le" -outformat vorbis -output "$o/pcm-to-vorbis.ogg"
sound pcm-to-vorbis "$o/pcm-to-vorbis.ogg" vorbis 48000 2
run vorbis-to-pcm "$d" -format vorbis -input "$in/voice-48k.vorbis.ogg" -output "$o/vorbis-to-pcm.s16le"
sound vorbis-to-pcm "$o/vorbis-to-pcm.s16le" pcm_s16le 48000 2 s16le

run pcm-to-alac "$d" -format pcm -samplerate 48000 -channels 2 -input "$in/voice-48k-stereo.s16le" -outformat alac -output "$o/pcm-to-alac.m4a"
sound pcm-to-alac "$o/pcm-to-alac.m4a" alac 48000 2
ffmpeg -nostdin -v error -xerror -i "$o/pcm-to-alac.m4a" -f s16le "$out/logs/alac-reference.s16le"
cmp "$in/voice-48k-stereo.s16le" "$out/logs/alac-reference.s16le"
run alac-to-pcm "$d" -format alac -input "$in/voice-48k.alac.m4a" -output "$o/alac-to-pcm.s16le"
sound alac-to-pcm "$o/alac-to-pcm.s16le" pcm_s16le 48000 2 s16le
cmp "$in/voice-48k-stereo.s16le" "$o/alac-to-pcm.s16le"

run vorbis-to-alac "$d" -format vorbis -input "$in/voice-48k.vorbis.ogg" -outformat alac -output "$o/vorbis-to-alac.m4a"
sound vorbis-to-alac "$o/vorbis-to-alac.m4a" alac 48000 2
run alac-to-opus "$d" -format alac -input "$in/voice-48k.alac.m4a" -outformat opus -output "$o/alac-to-opus.ogg"
sound alac-to-opus "$o/alac-to-opus.ogg" opus 48000 2
run aac-to-wav "$d" -format aac -input "$in/voice-48k.adts.aac" -outformat wav -output "$o/aac-to-wav.wav"
sound aac-to-wav "$o/aac-to-wav.wav" pcm_s16le 48000 2
run mp3-to-wav "$d" -format mp3 -input "$in/voice-44k.mp3" -outformat wav -output "$o/mp3-to-wav.wav"
sound mp3-to-wav "$o/mp3-to-wav.wav" pcm_s16le 44100 2

for target in pcm aac pcma pcmu; do
  case "$target" in
    pcm) run mp3-to-pcm "$r" mp3-decode "$in/voice-44k.mp3" "$o/mp3-to-pcm.s16le"
         sound mp3-to-pcm "$o/mp3-to-pcm.s16le" pcm_s16le 44100 2 s16le ;;
    aac) run mp3-to-aac "$m" "$in/voice-44k.mp3" aac "$o/mp3-to-aac.aac"
         sound mp3-to-aac "$o/mp3-to-aac.aac" aac 44100 2 ;;
    pcma) run mp3-to-pcma "$m" "$in/voice-44k.mp3" pcma "$o/mp3-to-pcma.alaw"
          sound mp3-to-pcma "$o/mp3-to-pcma.alaw" pcm_alaw 44100 2 alaw ;;
    pcmu) run mp3-to-pcmu "$m" "$in/voice-44k.mp3" pcmu "$o/mp3-to-pcmu.mulaw"
          sound mp3-to-pcmu "$o/mp3-to-pcmu.mulaw" pcm_mulaw 44100 2 mulaw ;;
  esac
done

# Complete the file conversion matrix. Compare lossless destinations against
# the decoded source PCM (which can differ from the pre-encoding recording).
verify_targets() {
  local prefix=$1 src=$2 format=$3 rate=$4 channels=$5 depth=$6 reference=$7
  shift 7
  local target label ext codec raw expected file
  local opts=(-format "$format" -input "$src")
  case "$format" in
    pcm) opts+=(-samplerate "$rate" -channels "$channels" -bitdepth "$depth") ;;
    aac) opts+=(-aactransport "$prefix") ;;
    g726) opts+=(-g726rate "${prefix#g726-}") ;;
  esac
  for target in "$@"; do
    raw=auto
    expected=$rate
    case "$target" in
      aac) ext=aac; codec=aac ;;
      opus) ext=ogg; codec=opus; expected=48000 ;;
      flac) ext=flac; codec=flac ;;
      wav) ext=wav; codec="pcm_s${depth}le" ;;
      alac) ext=m4a; codec=alac ;;
      vorbis) ext=ogg; codec=vorbis ;;
      pcma) ext=alaw; codec=pcm_alaw; raw=alaw ;;
      pcmu) ext=mulaw; codec=pcm_mulaw; raw=mulaw ;;
      *) fail "unhandled test target: $target" ;;
    esac
    label="$prefix-to-$target"
    file="$o/$label.$ext"
    run "$label" "$d" "${opts[@]}" -outformat "$target" -output "$file"
    sound "$label" "$file" "$codec" "$expected" "$channels" "$raw"
    case "$target" in
      flac|wav|alac)
        ffmpeg -nostdin -xerror -v error -i "$file" -f "s${depth}le" "$out/logs/$label.pcm"
        cmp "$reference" "$out/logs/$label.pcm" ;;
      pcma|pcmu)
        [[ $(wc -c < "$file") -eq $(( $(wc -c < "$reference") / (depth/8) )) ]] || fail "$label G.711 sample count" ;;
    esac
  done
}

# Resample to populate the low byte of 24-bit samples.
pcm24="$in/voice-44k-stereo.s24le"
ffmpeg -nostdin -xerror -v error -i "$in/voice-source.wav" -ar 44100 -ac 2 -f s24le "$pcm24"
verify_targets pcm24 "$pcm24" pcm 44100 2 24 "$pcm24" aac opus flac wav alac vorbis pcma pcmu
for format in flac wav alac; do
  ext=$format
  if [[ "$format" = alac ]]; then ext=m4a; fi
  label="$format-24-to-pcm"
  run "$label" "$d" -format "$format" -input "$o/pcm24-to-$format.$ext" -outformat pcm -output "$o/$label.s24le"
  cmp "$pcm24" "$o/$label.s24le"
  sound "$label" "$o/$label.s24le" pcm_s24le 44100 2 s24le
done
pcm48="$in/voice-48k-stereo.s16le"
verify_targets flac "$in/voice-48k.flac" flac 48000 2 16 "$pcm48" wav vorbis alac pcma pcmu
verify_targets wav "$o/pcm-to-wav.wav" wav 48000 2 16 "$pcm48" aac opus flac vorbis alac pcma pcmu
verify_targets vorbis "$in/voice-48k.vorbis.ogg" vorbis 48000 2 16 "$o/vorbis-to-pcm.s16le" aac opus flac wav pcma pcmu
verify_targets alac "$in/voice-48k.alac.m4a" alac 48000 2 16 "$pcm48" aac flac wav vorbis pcma pcmu
verify_targets mp3 "$in/voice-44k.mp3" mp3 44100 2 16 "$o/mp3-to-pcm.s16le" opus flac vorbis alac
verify_targets opus "$in/voice-48k.opus.ogg" opus 48000 2 16 "$o/opus-to-pcm.s16le" wav vorbis alac
verify_targets adts "$in/voice-48k.adts.aac" aac 48000 2 16 "$o/adts-to-pcm.s16le" vorbis alac
verify_targets loas "$in/voice-48k.loas.latm" aac 48000 2 16 "$o/loas-to-pcm.s16le" wav vorbis alac
verify_targets latm "$in/voice-48k.raw.latm" aac 48000 2 16 "$o/latm-to-pcm.s16le" wav vorbis alac
verify_targets pcma "$in/voice-8k.alaw" pcma 8000 1 16 "$o/alaw-to-pcm.s16le" opus flac wav vorbis alac pcmu
verify_targets pcmu "$in/voice-8k.mulaw" pcmu 8000 1 16 "$o/mulaw-to-pcm.s16le" opus flac wav vorbis alac pcma
for kb in 16 24 32 40; do
  verify_targets "g726-${kb}k" "$in/voice_aal2_${kb}k.g726" g726 8000 1 16 "$root/g726/testdata/voice_reference_${kb}k.pcm" opus flac wav vorbis alac pcma pcmu
done

# All other file inputs capable of producing 8 kHz mono s16le can feed G.726.
for format in pcma pcmu flac wav alac vorbis; do
  case "$format" in
    pcma) source="$in/voice-8k.alaw" ;;
    pcmu) source="$in/voice-8k.mulaw" ;;
    flac|wav) source="$o/pcma-to-$format.$format" ;;
    alac) source="$o/pcma-to-alac.m4a" ;;
    vorbis) source="$o/pcma-to-vorbis.ogg" ;;
  esac
  label="$format-to-g726"
  run "$label" "$d" -input "$source" -format "$format" -outformat g726 -g726rate 32k -output "$o/$label.g726"
  # The raw demuxer marks a short last 1020-byte read as corrupt even
  # when it ends on a complete codeword. Verify both lengths explicitly.
  [[ $(wc -c < "$o/$label.g726") -eq 3380 ]] || fail "$label expected 6760 packed samples"
  ffmpeg -nostdin -v error -f g726 -code_size 4 -sample_rate 8000 -i "$o/$label.g726" -f s16le "$o/$label.s16le"
  [[ $(wc -c < "$o/$label.s16le") -eq 13520 ]] || fail "$label FFmpeg lost samples"
  case "$format" in
    flac|wav|alac) cmp "$o/pcma-to-g726.g726" "$o/$label.g726" ;;
  esac
  playline -f g726 -code_size 4 -sample_rate 8000 "$o/$label.g726"
  sound "$label" "$o/$label.s16le" pcm_s16le 8000 1 s16le
done

for transport in adts loas; do
  if [[ "$transport" = adts ]]; then src="$in/voice-48k.adts.aac"; else src="$in/voice-48k.loas.latm"; fi
  run "compare-$transport" "$d" compare-aac -input "$src" -aactransport "$transport"
  awk '/Demo Bytes:/ {demo=$NF} /FFmpeg Bytes:/ {ref=$NF} /Correlation:/ {corr=$NF}
    END {exit !(demo>0 && demo==ref && corr>0.999)}' "$out/logs/compare-$transport.command.txt" ||
    fail "AAC $transport waveform or sample count"
done

[[ "$n" = 156 ]] || fail "expected 156 conversion checks, got $n"
# The checked-in stereo speech is dual mono. Generate distinct channels
# to expose swaps, mixing, playback-speed errors and short dropouts.
ffmpeg -nostdin -v error -xerror -f lavfi -i 'aevalsrc=0.25*sin(2*PI*440*t)|0.25*sin(2*PI*970*t):s=44100:d=3' \
  -f s16le "$in/stereo.s16le"
probes=0
for mode in aac aac-independent opus flac wav alac vorbis pcma pcmu; do
  flags=()
  encode_flags=()
  target="$mode"
  if [[ "$mode" = aac-independent ]]; then
    target=aac
    encode_flags=(-aac-independent-stereo)
  fi
  case "$target" in
    pcma) ext=alaw; flags=(-f alaw -sample_rate 44100 -ch_layout stereo) ;;
    pcmu) ext=mulaw; flags=(-f mulaw -sample_rate 44100 -ch_layout stereo) ;;
    opus|vorbis) ext=ogg ;;
    alac) ext=m4a ;;
    *) ext=$target ;;
  esac
  label="stereo-$mode"
  file="$o/$label.$ext"
  run "$label" "$d" -format pcm -samplerate 44100 -channels 2 -input "$in/stereo.s16le" -outformat "$target" ${encode_flags[@]+"${encode_flags[@]}"} -output "$file"
  ffmpeg -nostdin -xerror -v error ${flags[@]+"${flags[@]}"} -i "$file" -ar 8000 -f s16le "$out/logs/$label.check.pcm"
  run "$label-external" "$out/bin/checkaudio" tones 2 "$out/logs/$label.check.pcm"
  playline ${flags[@]+"${flags[@]}"} "$file"
  rate=44100
  if [[ "$target" = opus ]]; then rate=48000; fi
  decoded="$o/$label-roundtrip.s16le"
  run "$label-roundtrip" "$d" -format "$target" -samplerate 44100 -channels 2 -input "$file" -outformat pcm -output "$decoded"
  ffmpeg -nostdin -xerror -v error -f s16le -sample_rate "$rate" -ch_layout stereo -i "$decoded" -ar 8000 -f s16le "$out/logs/$label-roundtrip.pcm"
  run "$label-internal" "$out/bin/checkaudio" tones 2 "$out/logs/$label-roundtrip.pcm"
  playline -f s16le -sample_rate "$rate" -ch_layout stereo "$decoded"
  probes=$((probes+2))
done
# AAC element order starts with center, whereas normal interleaved PCM
# starts with left and right. Check both directions with independent codecs.
for ch in 3 4 5 6; do
  case "$ch" in
    3) layout=3.0; frequencies="440 970 550" ;;
    4) layout=4.0; frequencies="440 970 550 810" ;;
    5) layout=5.0; frequencies="440 970 550 810 660" ;;
    6) layout=5.1; frequencies="440 970 550 80 660 770" ;;
  esac
  tones=
  for hz in $frequencies; do tones="$tones|0.25*sin(2*PI*$hz*t)"; done
  label="aac-${ch}ch"
  ffmpeg -nostdin -v error -xerror -f lavfi -i "aevalsrc=${tones#|}:c=$layout:s=48000:d=3" -f s16le "$in/$label.pcm"
  run "$label" "$d" -format pcm -samplerate 48000 -channels "$ch" -input "$in/$label.pcm" -outformat aac -output "$o/$label.aac"
  ffmpeg -nostdin -v error -xerror -i "$o/$label.aac" -ar 8000 -f s16le "$out/logs/$label.check.pcm"
  run "$label-external" "$out/bin/checkaudio" tones "$ch" "$out/logs/$label.check.pcm"
  playline "$o/$label.aac"
  ffmpeg -nostdin -v error -xerror -f s16le -sample_rate 48000 -ch_layout "$layout" -i "$in/$label.pcm" -c:a aac -b:a "$((ch*80))k" -f adts "$in/$label.aac"
  run "$label-decode" "$d" -format aac -input "$in/$label.aac" -outformat pcm -output "$o/$label.s16le"
  ffmpeg -nostdin -xerror -v error -f s16le -sample_rate 48000 -ch_layout "$layout" -i "$o/$label.s16le" -ar 8000 -f s16le "$out/logs/$label-decoded.pcm"
  run "$label-internal" "$out/bin/checkaudio" tones "$ch" "$out/logs/$label-decoded.pcm"
  playline -f s16le -sample_rate 48000 -ch_layout "$layout" "$o/$label.s16le"
  probes=$((probes+2))
done
# Exercise both transports, compare CLI output byte-for-byte, and re-encode
# each expanded stream as LC to check the file conversion boundary.
he=0
for input in "$root"/testdata/he/*.adts; do
  label=he-$(basename "$input" .adts)
  case "$label" in
    *32-*) rate=32000 ;;
    *44-*) rate=44100 ;;
    *48-*) rate=48000 ;;
    *) fail "unknown HE-AAC rate in $label" ;;
  esac
  profile=HE-AAC
  if [[ $label == *-v2 ]]; then profile=HE-AACv2; fi
  observed=$(ffprobe -v error -show_entries stream=profile,sample_rate,channels -of csv=p=0 "$input")
  [[ "$observed" == "$profile,$rate,2" ]] || fail "$label profile $observed"
  ffmpeg -nostdin -v error -xerror -i "$input" -c:a copy -f latm "$in/$label.latm"
  run "$label-adts" "$d" -format aac -input "$input" -outformat pcm -output "$o/$label.s16le"
  run "$label-loas" "$d" -format aac -input "$in/$label.latm" -outformat pcm -output "$out/logs/$label.loas.pcm"
  cmp "$o/$label.s16le" "$out/logs/$label.loas.pcm"
  run "$label-lc" "$d" -format pcm -samplerate "$rate" -channels 2 -input "$o/$label.s16le" -outformat aac -output "$o/$label.aac"
  ffmpeg -nostdin -xerror -v error -i "$o/$label.aac" -f s16le "$out/logs/$label.lc.pcm"
  [[ $(wc -c < "$out/logs/$label.lc.pcm") -eq $(($(wc -c < "$o/$label.s16le") + 4096)) ]] || fail "$label AAC-LC duration"
  playline -f s16le -sample_rate "$rate" -ch_layout stereo "$o/$label.s16le"
  playline "$o/$label.aac"
  he=$((he+1))
  printf '[HE %d] PASS %s (%s, %d Hz)\n' "$he" "$label" "$profile" "$rate"
done
[[ "$he" == 9 ]] || fail "incomplete HE-AAC corpus"
wait_players
printf '\nPASS: %d speech conversions, %d channel probes, %d HE-AAC vectors, %d player checks, plus go test ./...\nAudio files: %s\nPlayback commands: %s\n' "$n" "$probes" "$he" "$played" "$o" "$play"
