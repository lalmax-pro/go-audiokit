#!/usr/bin/env bash
# Local release verification. Creates no tags, commits or network releases.
set -euo pipefail
out=${1:-$(mktemp -d "${TMPDIR:-/tmp}/go-audiokit-release.XXXXXX")}
mkdir -p "$out"
out=$(cd "$out" && pwd -P)
[[ -z "$(ls -A "$out")" ]] || { echo "Choose an empty output directory" >&2; exit 2; }
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOWORK=off
trap 'echo "Failed near line $LINENO. See $out" >&2' ERR
printf 'Release verification in %s\n' "$out"
go version
go mod tidy -diff
go mod verify
[[ $(go list -m) == github.com/lalmax-pro/go-audiokit ]]
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}' ./... |
  sed '/^$/d' | sort -u > "$out/modules.txt"
while read -r name version; do
  grep -F "$name" THIRD_PARTY_NOTICES.md | grep -Fq "$version" ||
    { echo "Missing notice for $name $version" >&2; exit 1; }
done < "$out/modules.txt"
check_notice() {
  local module=$1 file=$2 target=$3 dir
  dir=$(go list -m -f '{{.Dir}}' "$module")
  cmp "$dir/$file" "LICENSES/$target.txt"
}
check_notice github.com/hajimehoshi/go-mp3 LICENSE go-mp3-Apache-2.0
check_notice github.com/jfreymuth/oggvorbis LICENSE oggvorbis-MIT
check_notice github.com/mycophonic/saprobe-alac LICENSE saprobe-alac-Apache-2.0
check_notice github.com/mycophonic/saprobe-alac NOTICE saprobe-alac-NOTICE
check_notice github.com/thesyncim/gopus LICENSE gopus-BSD-3-Clause
check_notice github.com/tphakala/go-flac LICENSE go-flac-MIT
check_notice github.com/tphakala/go-wav LICENSE go-wav-MIT
check_notice github.com/tphakala/simd LICENSE simd-MIT
check_notice golang.org/x/sys LICENSE x-sys-BSD
check_notice golang.org/x/sys PATENTS x-sys-PATENTS
test -s LICENSES/libxaac-Apache-2.0.txt
test -s LICENSES/libxaac-NOTICE.txt

if command -v shasum >/dev/null; then
  checksum=(shasum -a 256 -c)
else
  checksum=(sha256sum -c)
fi
for dir in testdata/audio g726/testdata; do
  (cd "$dir" && grep -E '^[0-9a-f]{64}  voice' README.md | "${checksum[@]}")
done
(cd testdata/he && "${checksum[@]}" SHA256SUMS)
gofmt -l aac api decoder demo encoder examples g711 g726 internal scripts/checkaudio > "$out/format.txt"
if [[ -s "$out/format.txt" ]]; then cat "$out/format.txt"; exit 1; fi
go vet ./...
go test -count=1 ./... > "$out/test.txt"
go test -tags=purego -count=1 ./... > "$out/test-purego.txt"
CGO_ENABLED=1 go test -race -count=1 ./... > "$out/race.txt"
go test ./aac -run '^$' -fuzz '^FuzzAccessUnit$' -fuzztime=30s -parallel=3 > "$out/fuzz.txt"
bash scripts/verify-audio-examples.sh --out "$out/audio" --player > "$out/audio.txt"
tail -3 "$out/audio.txt"
bash scripts/benchmarks.sh "$out/benchmarks"
printf 'Release checks passed. Results in %s\n' "$out"
