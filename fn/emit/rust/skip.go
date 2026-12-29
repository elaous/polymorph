package rust

import "strings"

// skipped exempts an item from rustfmt, whose layout is only emulated.
func skipped(item string) string {
	offset := 0
	for _, line := range strings.SplitAfter(item, "\n") {
		if text := strings.TrimSpace(line); text != "" && !strings.HasPrefix(text, "//") {
			return item[:offset] + "#[rustfmt::skip]\n" + item[offset:]
		}
		offset += len(line)
	}
	return item
}
