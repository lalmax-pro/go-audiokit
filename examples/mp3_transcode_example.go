// go-audiokit-mp3 converts an MP3 recording without buffering the whole file.
package main

import (
	"fmt"
	"os"

	"github.com/lalmax-pro/go-audiokit/api"
)

const usage = "Usage: go-audiokit-mp3 INPUT.mp3 aac|pcma|pcmu [OUTPUT]"

func main() {
	args := os.Args[1:]
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Println(usage)
		return
	}
	if len(args) >= 3 && args[1] == "g711" {
		args = append([]string{args[0]}, args[2:]...)
	}
	if len(args) < 2 || len(args) > 3 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	formats := map[string]api.AudioFormat{"aac": api.FormatAAC, "pcma": api.FormatPCMA, "alaw": api.FormatPCMA, "pcmu": api.FormatPCMU, "ulaw": api.FormatPCMU}
	to, ok := formats[args[1]]
	if !ok {
		fmt.Fprintln(os.Stderr, "Unsupported output:", args[1])
		os.Exit(2)
	}
	output := args[0] + map[api.AudioFormat]string{api.FormatAAC: ".aac", api.FormatPCMA: ".pcma", api.FormatPCMU: ".pcmu"}[to]
	if len(args) == 3 {
		output = args[2]
	}
	if err := api.TranscodeFile(args[0], output, api.FormatMP3, to, api.FileConfig{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("%s → %s\n", args[0], output)
}
