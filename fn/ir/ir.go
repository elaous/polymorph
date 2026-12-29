package ir

import (
	"path"
	"strings"
)

type File struct {
	// Source is named in the generated-code marker.
	Source string
	// Name is the base name of the outputs, or empty.
	Name string
	// Package is the protobuf package, possibly empty.
	Package string
	// Messages are the used records, dependencies first.
	Messages []*Message
	// Hosts are the services with rpcs the caller implements.
	Hosts []*HostService
	// NativeImports are the imports of function blocks, by language.
	NativeImports map[string][]Code
	Constants     []*Constant
	Functions     []*Function
	// Features are those in use that a backend may lack, sorted.
	Features []Feature
}

// Feature names something that only some backends translate.
type Feature string

const (
	Streams Feature = "streams"
	Maps    Feature = "maps"
	Sets    Feature = "sets"
)

type Constant struct {
	// Service is the class that holds it in C#.
	Service, Name, Doc string
	// Private keeps the constant out of the public API.
	Private bool
	Type    Type
	// Value has the form of Const.Value.
	Value any
}

// Base is the base name of the outputs.
func (f *File) Base() string {
	if f.Name != "" {
		return f.Name
	}
	return strings.TrimSuffix(path.Base(f.Source), ".proto")
}

// HostService is the interface a caller implements for one service.
type HostService struct {
	Service string
	Methods []*HostMethod
	// Natives holds hand-written implementations by language.
	Natives map[string]*Native
}

// Native is the implementation of a host in one language.
type Native struct {
	// Client is the type of the value it holds, or empty.
	Client  Code
	Imports []Code
	Bodies  map[*HostMethod]Code
}

// Code is text of a target language and where it was written.
type Code struct {
	Text         string
	File         string
	Line, Column int
}

type HostMethod struct {
	Name, Doc string
	Params    []*Var
	Result    Type
}

type Function struct {
	// Service and Name are the protobuf names of the service and method.
	Service, Name string
	Doc           string
	Params        []*Var
	Result        Type
	// Private keeps the function out of the public API.
	Private bool
	// Every path ends in Return or Fail.
	Body []Stmt
	// Host is set when Body reaches a host method.
	Host *HostService
	// Fails says whether any statement or expression in Body can fail.
	Fails bool
	// Stream marks a function that gives Result, a list, item by item.
	Stream bool
	// Natives holds the code that replaces the body, by language.
	Natives map[string]Code
	// Guard is what runs before that code.
	Guard []Stmt
	// Orphan marks, while one language is written, a private function
	// that only a block can still call.
	Orphan bool
	// Items yield the stream; nil when Body always fails.
	// Body then falls through to them instead of returning.
	Items     []Stmt
	ItemsFail bool
}

// All returns every statement of the function.
func (f *Function) All() []Stmt {
	return append(f.Body[:len(f.Body):len(f.Body)], f.Items...)
}

// Var is identified by pointer; local names may repeat.
type Var struct {
	Name string
	Type Type
}

// FailKind says why a function fails.
type FailKind int

const (
	NoFailure FailKind = iota
	RequireFailed
	Overflow
	DivisionByZero
	ModulusByZero
	IndexOutOfRange
	RangeOutOfBounds
	ConversionOutOfRange
	NaNComparison
	EmptyList
	InvalidUTF8
	HostFailed
	CallFailed
	KeyNotFound
	DuplicateKey
)

var failMessages = [...]string{
	"", "requirement failed", "integer overflow", "division by zero", "modulus by zero",
	"index out of range", "range size out of bounds", "value out of range for conversion",
	"NaN values cannot be ordered", "empty list", "invalid UTF-8", "host call failed", "function call failed", "key not found",
	"duplicate key",
}

// Message is every backend's text, except for RequireFailed.
func (k FailKind) Message() string { return failMessages[k] }

// MaxRange is the largest size of lists.range that does not fail.
const MaxRange = 1<<31 - 1
