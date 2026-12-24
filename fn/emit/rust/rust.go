// Package rust is the rust backend.
package rust

import "github.com/elaous/polymorph/fn/emit"

func init() { emit.Register("rust", emit.Unimplemented("rust")) }
