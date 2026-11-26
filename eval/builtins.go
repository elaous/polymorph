package eval

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type builtin func(ev *evaluator, args []any) (any, error)

const maxRange = 100000

var builtins map[string]builtin

func init() {
	builtins = map[string]builtin{
		"env":           builtinEnv,
		"uuid":          builtinUUID,
		"random_int":    builtinRandomInt,
		"random_string": builtinRandomString,
		"range":         builtinRange,
		"len":           builtinLen,
		"join":          builtinJoin,
		"upper":         stringFunc("upper", strings.ToUpper),
		"lower":         stringFunc("lower", strings.ToLower),
		"str":           builtinStr,
		"int":           builtinInt,
		"contains":      builtinContains,
	}
}

func arity(name string, args []any, min, max int) error {
	if len(args) < min || len(args) > max {
		want := strconv.Itoa(min)
		if max != min {
			want = fmt.Sprintf("%d to %d", min, max)
		}
		return fmt.Errorf("%s takes %s argument(s), got %d", name, want, len(args))
	}
	return nil
}

func argString(name string, args []any, i int) (string, error) {
	s, ok := args[i].(string)
	if !ok {
		return "", fmt.Errorf("%s argument %d must be a string, not %s", name, i+1, typeName(args[i]))
	}
	return s, nil
}

func argInt(name string, args []any, i int) (int64, error) {
	n, ok := args[i].(int64)
	if !ok {
		return 0, fmt.Errorf("%s argument %d must be an int, not %s", name, i+1, typeName(args[i]))
	}
	return n, nil
}

func builtinEnv(ev *evaluator, args []any) (any, error) {
	if err := arity("env", args, 1, 2); err != nil {
		return nil, err
	}
	name, err := argString("env", args, 0)
	if err != nil {
		return nil, err
	}
	if v, ok := ev.opts.Env(name); ok {
		return v, nil
	}
	if len(args) == 2 {
		return argString("env", args, 1)
	}
	return nil, fmt.Errorf("environment variable %s is not set and env has no default", name)
}

// Values derive from the project name and a key, so they stay the same between runs.
func (ev *evaluator) digest(purpose, key string, extra ...any) ([32]byte, error) {
	if !ev.projectSet {
		return [32]byte{}, fmt.Errorf("declare the project before using %s", purpose)
	}
	return sha256.Sum256([]byte(strings.Join(append([]string{purpose, ev.project, key}, stringsOf(extra)...), "\x00"))), nil
}

func stringsOf(values []any) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = fmt.Sprint(v)
	}
	return out
}

func builtinUUID(ev *evaluator, args []any) (any, error) {
	if err := arity("uuid", args, 1, 1); err != nil {
		return nil, err
	}
	key, err := argString("uuid", args, 0)
	if err != nil {
		return nil, err
	}
	sum, err := ev.digest("uuid", key)
	if err != nil {
		return nil, err
	}
	b := sum[:16]
	b[6] = b[6]&0x0f | 0x50
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func builtinRandomInt(ev *evaluator, args []any) (any, error) {
	if err := arity("random_int", args, 3, 3); err != nil {
		return nil, err
	}
	key, err := argString("random_int", args, 0)
	if err != nil {
		return nil, err
	}
	lo, err := argInt("random_int", args, 1)
	if err != nil {
		return nil, err
	}
	hi, err := argInt("random_int", args, 2)
	if err != nil {
		return nil, err
	}
	if hi < lo {
		return nil, fmt.Errorf("random_int: %d is below %d", hi, lo)
	}
	sum, err := ev.digest("random_int", key, lo, hi)
	if err != nil {
		return nil, err
	}
	span := uint64(hi-lo) + 1
	if span == 0 {
		return int64(binary.BigEndian.Uint64(sum[:8])), nil
	}
	return lo + int64(binary.BigEndian.Uint64(sum[:8])%span), nil
}

const randomAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

func builtinRandomString(ev *evaluator, args []any) (any, error) {
	if err := arity("random_string", args, 2, 2); err != nil {
		return nil, err
	}
	key, err := argString("random_string", args, 0)
	if err != nil {
		return nil, err
	}
	n, err := argInt("random_string", args, 1)
	if err != nil {
		return nil, err
	}
	if n < 0 || n > 4096 {
		return nil, fmt.Errorf("random_string length must be from 0 to 4096")
	}
	var out strings.Builder
	for block := 0; out.Len() < int(n); block++ {
		sum, err := ev.digest("random_string", key, n, block)
		if err != nil {
			return nil, err
		}
		for _, b := range sum {
			if out.Len() == int(n) {
				break
			}
			out.WriteByte(randomAlphabet[int(b)%len(randomAlphabet)])
		}
	}
	return out.String(), nil
}

func builtinRange(_ *evaluator, args []any) (any, error) {
	if err := arity("range", args, 1, 2); err != nil {
		return nil, err
	}
	lo, hi := int64(0), int64(0)
	var err error
	if len(args) == 1 {
		hi, err = argInt("range", args, 0)
	} else if lo, err = argInt("range", args, 0); err == nil {
		hi, err = argInt("range", args, 1)
	}
	if err != nil {
		return nil, err
	}
	if hi > lo && uint64(hi)-uint64(lo) > maxRange {
		return nil, fmt.Errorf("range of %d items is too large (limit %d)", uint64(hi)-uint64(lo), maxRange)
	}
	out := []any{}
	for i := lo; i < hi; i++ {
		out = append(out, i)
	}
	return out, nil
}

func builtinLen(_ *evaluator, args []any) (any, error) {
	if err := arity("len", args, 1, 1); err != nil {
		return nil, err
	}
	switch v := args[0].(type) {
	case string:
		return int64(utf8.RuneCountInString(v)), nil
	case []any:
		return int64(len(v)), nil
	case *Map:
		return int64(len(v.Keys)), nil
	}
	return nil, fmt.Errorf("len needs a string, list or map, not %s", typeName(args[0]))
}

func builtinJoin(_ *evaluator, args []any) (any, error) {
	if err := arity("join", args, 2, 2); err != nil {
		return nil, err
	}
	list, ok := args[0].([]any)
	if !ok {
		return nil, fmt.Errorf("join argument 1 must be a list, not %s", typeName(args[0]))
	}
	sep, err := argString("join", args, 1)
	if err != nil {
		return nil, err
	}
	parts := make([]string, len(list))
	for i, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("join needs a list of strings; item %d is %s", i, typeName(item))
		}
		parts[i] = s
	}
	return strings.Join(parts, sep), nil
}

func stringFunc(name string, fn func(string) string) builtin {
	return func(_ *evaluator, args []any) (any, error) {
		if err := arity(name, args, 1, 1); err != nil {
			return nil, err
		}
		s, err := argString(name, args, 0)
		if err != nil {
			return nil, err
		}
		return fn(s), nil
	}
}

func builtinStr(_ *evaluator, args []any) (any, error) {
	if err := arity("str", args, 1, 1); err != nil {
		return nil, err
	}
	switch v := args[0].(type) {
	case string:
		return v, nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case bool:
		return strconv.FormatBool(v), nil
	}
	return nil, fmt.Errorf("str needs a string, int or bool, not %s", typeName(args[0]))
}

func builtinInt(_ *evaluator, args []any) (any, error) {
	if err := arity("int", args, 1, 1); err != nil {
		return nil, err
	}
	switch v := args[0].(type) {
	case int64:
		return v, nil
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("int: %q is not an integer", v)
		}
		return n, nil
	}
	return nil, fmt.Errorf("int needs a string or int, not %s", typeName(args[0]))
}

func builtinContains(_ *evaluator, args []any) (any, error) {
	if err := arity("contains", args, 2, 2); err != nil {
		return nil, err
	}
	switch c := args[0].(type) {
	case string:
		s, err := argString("contains", args, 1)
		if err != nil {
			return nil, err
		}
		return strings.Contains(c, s), nil
	case []any:
		for _, item := range c {
			if equal(item, args[1]) {
				return true, nil
			}
		}
		return false, nil
	}
	return nil, fmt.Errorf("contains needs a string or list, not %s", typeName(args[0]))
}
