// Package testfiles finds the sources under testdata.
package testfiles

import (
	"os"
	"path/filepath"
	"strings"
)

// Glob matches the .proto files, and the .poly files without a .proto twin.
func Glob(pattern string) ([]string, error) {
	out, err := filepath.Glob(pattern + ".proto")
	if err != nil {
		return nil, err
	}
	poly, err := filepath.Glob(pattern + ".poly")
	if err != nil {
		return nil, err
	}
	for _, path := range poly {
		if _, err := os.Stat(strings.TrimSuffix(path, ".poly") + ".proto"); os.IsNotExist(err) {
			out = append(out, path)
		}
	}
	return out, nil
}

// Base is a source path without its extension.
func Base(path string) string { return strings.TrimSuffix(path, filepath.Ext(path)) }
