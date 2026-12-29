package emit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

// NativeBlocks marks a backend that writes host implementations.
const NativeBlocks ir.Feature = "native blocks"

// Natives returns the hosts of f with code written for language.
func Natives(f *ir.File, language string) []*ir.HostService {
	var out []*ir.HostService
	for _, h := range f.Hosts {
		if h.Natives[language] != nil {
			out = append(out, h)
		}
	}
	return out
}

// complete rejects a host with blocks for only some methods.
func complete(hosts []*ir.HostService, language string) error {
	for _, h := range hosts {
		for _, m := range h.Methods {
			if _, ok := h.Natives[language].Bodies[m]; !ok {
				return fmt.Errorf("host %s: %s has no %s block", h.Service, m.Name, language)
			}
		}
	}
	return nil
}

// Indent prefixes every line of code that is not empty.
func Indent(code, prefix string) string {
	lines := strings.Split(code, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}

// ImportLines joins import blocks, writing a one-line import once.
func ImportLines(blocks []ir.Code, written []string, whole func(line string) bool) []string {
	seen := slices.Clone(written)
	var out []string
	for _, b := range blocks {
		for _, line := range strings.Split(b.Text, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || whole(trimmed) && slices.Contains(seen, trimmed) {
				continue
			}
			seen = append(seen, trimmed)
			out = append(out, line)
		}
	}
	return out
}
