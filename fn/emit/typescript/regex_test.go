package typescript

import "testing"

func TestRegexUsesNamedEscapes(t *testing.T) {
	if got, want := regex("[\t\n\v\f\r/\u00a0]"), "/^[\\t\\n\\v\\f\\r\\/\\u{a0}]$/u"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
