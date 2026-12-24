// Package typescript is the typescript backend.
package typescript

import "github.com/elaous/polymorph/fn/emit"

func init() { emit.Register("typescript", emit.Unimplemented("typescript")) }
