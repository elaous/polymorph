package compile

import (
	"strings"
	"testing"
)

const half = " function half(a: float64) -> float64 { a / 2.0 }\n"

func TestPackageNamesThatClashAreRejected(t *testing.T) {
	for _, c := range []struct{ language, name, source, want string }{
		{"cpp", "a.poly", "package log.v1\n" + half, "cpp: package log.v1: namespace log"},
		{"cpp", "a.poly", "package system\n" + half, "namespace system"},
		{"cpp", "a.poly", "package abs.v1\n" + half, "namespace abs"},
		{"cpp", "a.poly", "package exit.v1\n" + half, "namespace exit"},
		{"cpp", "a.poly", "package div.v1\n" + half, "namespace div"},
		{"cpp", "a.poly", "package sinf.v1\n" + half, "namespace sinf"},
		{"cpp", "a.poly", "package linux.v1\n" + half, "namespace linux"},
		{"python", "a.poly", "package math\n" + half, "python: package math: module math"},
		{"python", "a.poly", "package typing\n" + half, "module typing"},
		{"python", "a.poly", "package re\n" + half, "module re "},
		{"python", "a.poly", "package string\n" + half, "module string"},
		{"python", "a.poly", "package types\n" + half, "module types"},
		{"python", "a.poly", "package collections\n" + half, "module collections"},
		{"python", "a.poly", "package operator\n" + half, "package operator clashes with a built-in name in C++"},
		{"python", "a.poly", "package unicode.data\n" + half, ""},
		{"python", "a.poly", "package sre.compile\n" + half, "module sre_compile"},
		{"python", "math.proto", `syntax = "proto3";
import "polymorph/v1/function.proto";
service S { rpc F(M) returns (M) { option (polymorph.v1.function) = { body: "value" }; } }
message M { int64 value = 1; }
`, "python: file math.proto: module math"},
		{"cpp", "a.poly", "package logs.v1\n" + half, ""},
		{"cpp", "a.poly", "package vector.log\n" + half, ""},
		{"python", "a.poly", "package math.v1\n" + half, ""},
		{"go,typescript,rust,csharp", "a.poly", "package log\n" + half, ""},
	} {
		path := write(t, t.TempDir(), c.name, c.source)
		_, err := Files([]string{path}, strings.Split(c.language, ",")...)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s %q: %v", c.language, c.source, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s %q: got %v, want %q", c.language, c.source, err, c.want)
		}
	}
}
