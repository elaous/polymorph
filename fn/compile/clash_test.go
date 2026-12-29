package compile

import (
	"strings"
	"testing"
)

const half = " function half(a: float64) -> float64 { a / 2.0 }\n"

// bare declares no package.
const bare = `syntax = "proto3";
import "polymorph/v1/function.proto";
service S { rpc F(M) returns (M) { option (polymorph.v1.function) = { body: "value" }; } }
message M { int64 value = 1; }
`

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
		{"python", "math.proto", bare, "python: file math.proto: module math"},
		{"cpp", "a.poly", "package size_t.v1\n" + half, "namespace size_t"},
		{"cpp", "a.poly", "package st_mtime\n" + half, "namespace st_mtime"},
		{"cpp", "a.poly", "package pthread_self.v1\n" + half, "namespace pthread_self"},
		{"cpp", "math.proto", bare, "cpp: file math.proto: math.h would shadow"},
		{"cpp", "features.proto", bare, "features.h would shadow"},
		{"cpp", "a.poly", "package bits\n" + half, "bits/a.h would shadow"},
		{"cpp", "vector.proto", bare, ""},
		{"cpp", "math.proto", bare, "rename the file or declare a package"},
		{"cpp", "stat.poly", "package sys\n" + half, "sys/stat.h would shadow a system header; rename the file or the package"},
		{"cpp", "errno.poly", "package asm\n" + half, "package asm clashes with a built-in name in C++"},
		{"cpp", "errno.poly", "package a\n" + half, ""},
		{"cpp", "stat.poly", "package sys.v1\n" + half, ""},
		{"go", "x_test.poly", "package a.v1\n" + half, "go: file x_test.poly: go build would skip x_test.go"},
		{"go", "x_linux.poly", "package a.v1\n" + half, "rename the file, or the package when several files compile together"},
		{"go", "x_linux.poly", "package a.v1\n" + half, "x_linux.go"},
		{"cpp,python,typescript,rust,csharp", "x_test.poly", "package a.v1\n" + half, ""},
		{"cpp", "a.poly", "package my_log.v1\n" + half, ""},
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
