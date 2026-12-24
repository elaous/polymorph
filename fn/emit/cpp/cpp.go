// Package cpp is the cpp backend.
package cpp

import "github.com/elaous/polymorph/fn/emit"

func init() { emit.Register("cpp", emit.Unimplemented("cpp")) }
