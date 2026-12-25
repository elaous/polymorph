// Package protofiles holds the .proto files that user files import.
package protofiles

import "embed"

//go:embed polymorph
var Files embed.FS
