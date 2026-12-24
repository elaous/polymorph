// Package python is the python backend.
package python

import "github.com/elaous/polymorph/fn/emit"

func init() { emit.Register("python", emit.Unimplemented("python")) }
