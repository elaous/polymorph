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

// writesNatives reports whether f has hand-written code for language.
func writesNatives(f *ir.File, language string) bool {
	return len(Natives(f, language)) > 0 || len(f.NativeImports[language]) > 0 ||
		slices.ContainsFunc(f.Functions, func(fn *ir.Function) bool {
			_, ok := fn.Natives[language]
			return ok
		})
}

// guarded cuts each body that has a block down to its guard, until restored.
func guarded(f *ir.File, language string) (restore func()) {
	var undo []func()
	for _, fn := range f.Functions {
		if _, ok := fn.Natives[language]; ok {
			body := fn.Body
			fn.Body = fn.Guard
			undo = append(undo, func() { fn.Body = body })
		}
	}
	return func() {
		for _, u := range undo {
			u()
		}
	}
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
