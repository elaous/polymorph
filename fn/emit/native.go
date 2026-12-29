package emit

import (
	"fmt"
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

// ImportLines joins import blocks without repeating one. statements splits
// a block, and key is empty for text that must stay where it is.
func ImportLines(blocks []ir.Code, written []string, statements func(string) []string, key func(string) string) []string {
	seen := map[string]bool{}
	for _, line := range written {
		seen[key(line)] = true
	}
	whole := map[string]bool{}
	var out []string
	for _, b := range blocks {
		if whole[b.Text] {
			continue
		}
		whole[b.Text] = true
		for _, statement := range statements(b.Text) {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if k := key(statement); k != "" {
				if seen[k] {
					continue
				}
				seen[k] = true
			}
			out = append(out, statement)
		}
	}
	return out
}
