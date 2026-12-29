package rust

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Longer names get layouts this emitter does not reproduce.
const longestMatched = 18

var (
	quoted = regexp.MustCompile(`"(\\.|[^"\\])*"`)
	word   = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
)

// keep exempts an item with long names from rustfmt.
func keep(item string) string {
	at := -1
	offset := 0
	for _, line := range strings.SplitAfter(item, "\n") {
		start := offset
		offset += len(line)
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "//") {
			continue
		}
		if at < 0 {
			at = start
		}
		if strings.HasPrefix(text, "#[") {
			continue
		}
		for _, name := range word.FindAllString(quoted.ReplaceAllString(text, `""`), -1) {
			if len(name) > longestMatched && !runtime(name) {
				return item[:at] + "#[rustfmt::skip]\n" + item[at:]
			}
		}
	}
	return item
}

// runtime reports a name that the emitter itself writes.
func runtime(name string) bool {
	_, helper := helperSources[name]
	return helper || slices.Contains(slices.Collect(maps.Values(variants)), name)
}
