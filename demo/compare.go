package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/internal/audiofile"
)

type compareAACOptions struct {
	inputFile        string
	transportName    string
	ffmpegBinary     string
	demoOutputFile   string
	ffmpegOutputFile string
}

type pcmCompareStats struct {
	DemoBytes       int
	FFmpegBytes     int
	ComparedSamples int
	ExactMatches    int
	Correlation     float64
	MAE             float64
	RMSE            float64
	MaxAbsDiff      float64
}

func runCompareAAC(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet(commandName+" compare-aac", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var opts compareAACOptions
	fs.StringVar(&opts.inputFile, "input", "", "Input AAC file path (required)")
	fs.StringVar(&opts.transportName, "aactransport", "auto", "AAC transport: auto, adts, loas, latm")
	fs.StringVar(&opts.ffmpegBinary, "ffmpeg", "ffmpeg", "ffmpeg binary path")
	fs.StringVar(&opts.demoOutputFile, "demo-output", "", "Optional path to keep PCM decoded by Go AudioKit")
	fs.StringVar(&opts.ffmpegOutputFile, "ffmpeg-output", "", "Optional path to keep ffmpeg decoded PCM")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if opts.inputFile == "" {
		return fmt.Errorf("compare-aac requires -input")
	}

	demoOutput := opts.demoOutputFile
	ffmpegOutput := opts.ffmpegOutputFile
	tempFiles := make([]string, 0, 2)

	if demoOutput == "" {
		file, err := os.CreateTemp("", "go-audiokit-demo-*.pcm")
		if err != nil {
			return fmt.Errorf("failed to create temp demo PCM: %v", err)
		}
		demoOutput = file.Name()
		file.Close()
		tempFiles = append(tempFiles, demoOutput)
	}
	if ffmpegOutput == "" {
		file, err := os.CreateTemp("", "go-audiokit-ffmpeg-*.pcm")
		if err != nil {
			return fmt.Errorf("failed to create temp ffmpeg PCM: %v", err)
		}
		ffmpegOutput = file.Name()
		file.Close()
		tempFiles = append(tempFiles, ffmpegOutput)
	}
	defer func() {
		for _, path := range tempFiles {
			_ = os.Remove(path)
		}
	}()

	if err := checkComparePaths(opts.inputFile, demoOutput, ffmpegOutput); err != nil {
		return err
	}
	transport, err := parseAACTransport(opts.transportName)
	if err != nil {
		return err
	}
	start := time.Now()
	demoResult, err := api.TranscodeFileWithInfo(opts.inputFile, demoOutput, api.FormatAAC, api.FormatPCM, api.FileConfig{AAC: api.AACDecoderConfig{Transport: transport}})
	demoElapsed := time.Since(start)
	if err != nil {
		return err
	}

	start = time.Now()
	err = audiofile.Convert(opts.inputFile, ffmpegOutput, func(dst, src *os.File) error {
		cmd := exec.Command(opts.ffmpegBinary, "-nostdin", "-xerror", "-v", "error", "-i", src.Name(), "-f", "s16le", "-acodec", "pcm_s16le", "pipe:1")
		cmd.Stdout = dst
		cmd.Stderr = os.Stderr
		return cmd.Run()
	})
	ffmpegElapsed := time.Since(start)
	if err != nil {
		return err
	}

	stats, err := comparePCMFiles(demoOutput, ffmpegOutput)
	if err != nil {
		return err
	}

	fmt.Printf("✅ AAC compare completed\n\n")
	fmt.Printf("Input: %s\n", opts.inputFile)
	fmt.Printf("AAC Transport: %s\n", opts.transportName)
	fmt.Printf("\n")
	fmt.Printf("Demo Decode:\n")
	fmt.Printf("  Sample Rate: %d Hz\n", demoResult.SampleRate)
	fmt.Printf("  Channels: %d\n", demoResult.Channels)
	fmt.Printf("  Samples per channel: %d\n", demoResult.TotalSamples)
	fmt.Printf("  Elapsed: %v\n", demoElapsed)
	fmt.Printf("\n")
	fmt.Printf("PCM Compare:\n")
	fmt.Printf("  Demo Bytes: %d\n", stats.DemoBytes)
	fmt.Printf("  FFmpeg Bytes: %d\n", stats.FFmpegBytes)
	fmt.Printf("  Compared Samples: %d\n", stats.ComparedSamples)
	fmt.Printf("  Exact Match Ratio: %.6f\n", exactMatchRatio(stats))
	fmt.Printf("  Correlation: %.6f\n", stats.Correlation)
	fmt.Printf("  MAE: %.6f\n", stats.MAE)
	fmt.Printf("  RMSE: %.6f\n", stats.RMSE)
	fmt.Printf("  Max Abs Diff: %.0f\n", stats.MaxAbsDiff)
	fmt.Printf("\n")
	fmt.Printf("FFmpeg Decode Time: %v\n", ffmpegElapsed)

	if opts.demoOutputFile != "" {
		fmt.Printf("Demo PCM: %s\n", opts.demoOutputFile)
	}
	if opts.ffmpegOutputFile != "" {
		fmt.Printf("FFmpeg PCM: %s\n", opts.ffmpegOutputFile)
	}

	return nil
}

func checkComparePaths(paths ...string) error {
	for i, path := range paths {
		path, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		paths[i] = path
		a, err := os.Stat(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, other := range paths[:i] {
			b, _ := os.Stat(other)
			if path == other || a != nil && b != nil && os.SameFile(a, b) {
				return fmt.Errorf("compare-aac paths must be distinct: %s", path)
			}
		}
	}
	return nil
}

func comparePCMFiles(demoPath, ffmpegPath string) (*pcmCompareStats, error) {
	demo, err := os.Open(demoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read demo PCM: %v", err)
	}
	defer demo.Close()
	ffmpeg, err := os.Open(ffmpegPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read ffmpeg PCM: %v", err)
	}
	defer ffmpeg.Close()
	aStat, err := demo.Stat()
	if err != nil {
		return nil, err
	}
	bStat, err := ffmpeg.Stat()
	if err != nil {
		return nil, err
	}
	if aStat.Size()%2 != 0 || bStat.Size()%2 != 0 {
		return nil, fmt.Errorf("pcm file size must be a multiple of 2 bytes")
	}
	comparedBytes := int(min(aStat.Size(), bStat.Size()))
	stats := &pcmCompareStats{DemoBytes: int(aStat.Size()), FFmpegBytes: int(bStat.Size()), ComparedSamples: comparedBytes / 2}
	if stats.ComparedSamples == 0 {
		return stats, nil
	}

	var sumA, sumB, sumAA, sumBB, sumAB float64
	var sumAbsDiff, sumSqDiff float64

	var demoData, ffmpegData [32 << 10]byte
	for comparedBytes > 0 {
		size := min(comparedBytes, len(demoData))
		if _, err := io.ReadFull(demo, demoData[:size]); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(ffmpeg, ffmpegData[:size]); err != nil {
			return nil, err
		}
		comparedBytes -= size
		for i := 0; i < size; i += 2 {
			a := float64(int16(binary.LittleEndian.Uint16(demoData[i : i+2])))
			b := float64(int16(binary.LittleEndian.Uint16(ffmpegData[i : i+2])))
			diff := a - b

			if diff == 0 {
				stats.ExactMatches++
			}

			absDiff := math.Abs(diff)
			if absDiff > stats.MaxAbsDiff {
				stats.MaxAbsDiff = absDiff
			}

			sumA += a
			sumB += b
			sumAA += a * a
			sumBB += b * b
			sumAB += a * b
			sumAbsDiff += absDiff
			sumSqDiff += diff * diff
		}
	}

	n := float64(stats.ComparedSamples)
	stats.MAE = sumAbsDiff / n
	stats.RMSE = math.Sqrt(sumSqDiff / n)

	numerator := n*sumAB - sumA*sumB
	denA := n*sumAA - sumA*sumA
	denB := n*sumBB - sumB*sumB
	if denA > 0 && denB > 0 {
		stats.Correlation = numerator / math.Sqrt(denA*denB)
	}

	return stats, nil
}

func exactMatchRatio(stats *pcmCompareStats) float64 {
	if stats == nil || stats.ComparedSamples == 0 {
		return 0
	}
	return float64(stats.ExactMatches) / float64(stats.ComparedSamples)
}
