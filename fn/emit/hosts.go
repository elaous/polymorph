package emit

import (
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

// FailsItself reports failures other than a host's.
func FailsItself(f *ir.Function) bool {
	found := false
	ir.Walk(f.All(), func(s ir.Stmt) {
		switch s.(type) {
		case *ir.Fail, *ir.Insert:
			found = true
		}
	}, func(e ir.Expr) {
		if c, ok := e.(*ir.FuncCall); ok && c.Func.Host != nil {
			return
		}
		failure := ir.Failure(e)
		found = found || failure != ir.NoFailure && failure != ir.HostFailed
	})
	return found
}

// CutShort reports a message that a NUL would truncate.
func CutShort(fail *ir.Fail) bool {
	return fail.Kind == ir.RequireFailed && strings.ContainsRune(fail.Message, 0)
}
