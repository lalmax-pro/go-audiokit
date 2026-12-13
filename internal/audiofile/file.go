// Package audiofile handles file ownership for the CLI, examples and API.
package audiofile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Convert opens the source, stages the result beside its destination and replaces
// the destination only after conversion and close have both succeeded.
func Convert(inputFile, outputFile string, convert func(*os.File, *os.File) error) error {
	input, err := os.Open(inputFile)
	if err != nil {
		return err
	}
	defer input.Close()
	inputInfo, err := input.Stat()
	if err != nil {
		return err
	}
	outputInfo, err := os.Stat(outputFile)
	if err == nil && os.SameFile(inputInfo, outputInfo) {
		return fmt.Errorf("input and output refer to the same file: %s", outputFile)
	}
	if err == nil && !outputInfo.Mode().IsRegular() {
		return fmt.Errorf("output is not a regular file: %s", outputFile)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	output, err := os.CreateTemp(filepath.Dir(outputFile), ".go-audiokit-*")
	if err != nil {
		return err
	}
	defer os.Remove(output.Name())
	convertErr := convert(output, input)
	closeErr := output.Close()
	if convertErr != nil {
		return convertErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(output.Name(), outputFile)
}
