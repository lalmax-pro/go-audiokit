#!/usr/bin/env bash
# Collect raw measurements without touching the published baseline.
set -euo pipefail
out=${1:-$(mktemp -d "${TMPDIR:-/tmp}/go-audiokit-bench.XXXXXX")}
mkdir -p "$out"
out=$(cd "$out" && pwd -P)
[[ -z "$(ls -A "$out")" ]] || { echo "Choose an empty output directory" >&2; exit 2; }
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
printf 'Writing results to %s\n' "$out"
GOMAXPROCS=1 go test -p 1 ./api ./g726 -run '^$' \
  -bench '^(BenchmarkCodecs|BenchmarkG711|BenchmarkFLACFiles|BenchmarkAACOpenClose|BenchmarkVoiceDecode32k)$' \
  -benchmem -benchtime=300ms -cpu 1 -count 5 > "$out/benchmarks.txt"
for cpu in 1 4; do
  GOMAXPROCS="$cpu" go test ./api -run '^$' -bench '^BenchmarkAACLatency$' \
    -benchmem -benchtime=300ms -cpu "$cpu" -count 5 >> "$out/aac-latency.txt"
done
GOMAXPROCS=8 go test ./api -run '^$' -bench '^BenchmarkAACParallelDecode$' \
  -benchmem -benchtime=300ms -cpu 8 -count 5 > "$out/aac-parallel.txt"
GOMAXPROCS=1 go test ./api -run '^$' -bench '^Benchmark(ReferenceAAC|ContainerFiles|HEAAC)$' \
  -benchmem -benchtime=300ms -cpu 1 -count 5 > "$out/reference.txt"
for f in "$out"/*.txt; do printf '%s measurements in %s\n' "$(grep -c '^Benchmark' "$f")" "$f"; done
