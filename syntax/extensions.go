package syntax

import (
	"path/filepath"
	"strings"
)

// Extensions lists the file extensions of polymorph sources; the first is canonical.
var Extensions = []string{".polymorph"}

func HasExtension(path string) bool {
	ext := filepath.Ext(path)
	for _, known := range Extensions {
		if strings.EqualFold(ext, known) {
			return true
		}
	}
	return false
}
