package schema

import (
	"fmt"
	"sort"
	"strings"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/syntax"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Check returns every problem found, in source order.
func (s *Schema) Check(result *eval.Result) []*syntax.Error {
	c := &checker{schema: s}
	for _, res := range result.Resources {
		md, ok := s.kinds[res.Kind]
		if !ok {
			c.add(res.Pos, "unknown resource kind %q; known kinds: %s", res.Kind, strings.Join(s.Kinds(), ", "))
			continue
		}
		fields := res.Fields
		if _, set := fields.Get("name"); set {
			c.add(fields.Positions["name"], "%s %s: name comes from the declaration, do not set it", res.Kind, res.Name)
		}
		c.message(md, fields, res.Pos, fmt.Sprintf("%s %s", res.Kind, res.Name), "", true)
	}
	sort.SliceStable(c.errs, func(i, j int) bool {
		a, b := c.errs[i].Pos, c.errs[j].Pos
		return a.Line < b.Line || (a.Line == b.Line && a.Col < b.Col)
	})
	return c.errs
}

type checker struct {
	schema *Schema
	errs   []*syntax.Error
}

func (c *checker) add(pos syntax.Pos, format string, args ...any) {
	c.errs = append(c.errs, &syntax.Error{Pos: pos, Msg: fmt.Sprintf(format, args...)})
}

func fieldNames(md protoreflect.MessageDescriptor, skipName bool) []string {
	var out []string
	fields := md.Fields()
	for i := 0; i < fields.Len(); i++ {
		if name := string(fields.Get(i).Name()); !(skipName && name == "name") {
			out = append(out, name)
		}
	}
	return out
}

func (c *checker) message(md protoreflect.MessageDescriptor, m *eval.Map, at syntax.Pos, owner, prefix string, topLevel bool) {
	for _, key := range m.Keys {
		pos := m.Positions[key]
		if pos == (syntax.Pos{}) {
			pos = at
		}
		fd := md.Fields().ByName(protoreflect.Name(key))
		if fd == nil {
			if !(topLevel && key == "name") {
				c.add(pos, "%s: unknown field %q; valid fields: %s", owner, prefix+key, strings.Join(fieldNames(md, topLevel), ", "))
			}
			continue
		}
		c.field(fd, m.Values[key], pos, owner, prefix+key)
	}
	fields := md.Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		_, set := m.Get(string(fd.Name()))
		_, defaulted := DefaultOf(fd)
		if !set && !defaulted && fd.ContainingOneof() == nil && RequiredOf(fd) && !(topLevel && fd.Name() == "name") {
			if fd.Kind() == protoreflect.EnumKind && !fd.IsList() {
				c.add(at, "%s: %s is required; one of %s", owner, prefix+string(fd.Name()), strings.Join(enumNames(fd.Enum()), ", "))
			} else {
				c.add(at, "%s: %s is required", owner, prefix+string(fd.Name()))
			}
			continue
		}
		if fd.Kind() != protoreflect.EnumKind || fd.HasOptionalKeyword() || fd.IsList() || fd.ContainingOneof() != nil {
			continue
		}
		if _, defaulted := DefaultOf(fd); defaulted {
			continue
		}
		if _, set := m.Get(string(fd.Name())); !set {
			c.add(at, "%s: %s is required; one of %s", owner, prefix+string(fd.Name()), strings.Join(enumNames(fd.Enum()), ", "))
		}
	}
}

// reference checks a field that refers to a resource: the value MUST be the resource itself.
func (c *checker) reference(kind string, v any, pos syntax.Pos, owner, path string) {
	switch target := v.(type) {
	case *eval.Resource:
		if !c.schema.IsA(target.Kind, kind) {
			wanted := kind
			if c.schema.hasSubtypes(kind) {
				wanted += " or a kind that extends it"
			}
			c.add(pos, "%s: %s refers to %q, %s %s, but it must be %s %s", owner, path, target.Name, article(target.Kind), target.Kind, article(wanted), wanted)
		}
	case string:
		c.add(pos, "%s: %s must be %s %s resource, not a string; write its name without quotes, or bind it with let", owner, path, article(kind), kind)
	case *eval.Template:
		c.add(pos, "%s: %s must be %s %s resource, not an environment variable", owner, path, article(kind), kind)
	default:
		c.add(pos, "%s: %s must be %s %s resource, not %s", owner, path, article(kind), kind, typeName(v))
	}
}

func typeName(v any) string {
	switch v.(type) {
	case bool:
		return "bool"
	case int64:
		return "int"
	case string:
		return "string"
	case []any:
		return "list"
	case *eval.Map:
		return "map"
	case *eval.Resource:
		return "resource"
	case *eval.Template:
		return "env value"
	}
	return fmt.Sprintf("%T", v)
}

func (c *checker) field(fd protoreflect.FieldDescriptor, v any, pos syntax.Pos, owner, path string) {
	switch {
	case fd.IsMap():
		c.stringMap(fd, v, pos, owner, path)
	case fd.IsList():
		list, ok := v.([]any)
		if !ok {
			c.add(pos, "%s: %s must be a list, not %s", owner, path, typeName(v))
			return
		}
		for i, item := range list {
			c.scalarOrMessage(fd, fd, item, pos, owner, fmt.Sprintf("%s[%d]", path, i))
		}
	default:
		c.scalarOrMessage(fd, fd, v, pos, owner, path)
	}
}

func (c *checker) stringMap(fd protoreflect.FieldDescriptor, v any, pos syntax.Pos, owner, path string) {
	m, ok := v.(*eval.Map)
	if !ok {
		c.add(pos, "%s: %s must be a map, not %s", owner, path, typeName(v))
		return
	}
	if fd.MapKey().Kind() != protoreflect.StringKind {
		c.add(pos, "%s: %s has a map key type polymorph cannot check", owner, path)
		return
	}
	value := fd.MapValue()
	for _, key := range m.Keys {
		c.scalarOrMessage(value, fd, m.Values[key], pos, owner, path+"."+key)
	}
}

// holder is the field whose options apply: the map field itself for map values.
func (c *checker) scalarOrMessage(fd, holder protoreflect.FieldDescriptor, v any, pos syntax.Pos, owner, path string) {
	if kind, isRef := ReferenceOf(holder); isRef {
		c.reference(kind, v, pos, owner, path)
		return
	}
	if _, fromEnv := v.(*eval.Template); fromEnv {
		if fd.Kind() != protoreflect.StringKind {
			c.add(pos, "%s: %s cannot be set from an environment variable; only string fields can, use a param instead", owner, path)
		}
		return
	}
	switch fd.Kind() {
	case protoreflect.StringKind:
		if _, ok := v.(string); !ok {
			c.add(pos, "%s: %s must be a string, not %s", owner, path, typeName(v))
		}
	case protoreflect.BoolKind:
		if _, ok := v.(bool); !ok {
			c.add(pos, "%s: %s must be a bool, not %s", owner, path, typeName(v))
		}
	case protoreflect.Int32Kind, protoreflect.Int64Kind, protoreflect.Sint32Kind, protoreflect.Sint64Kind, protoreflect.Sfixed32Kind, protoreflect.Sfixed64Kind:
		n, ok := v.(int64)
		if !ok {
			c.add(pos, "%s: %s must be an int, not %s", owner, path, typeName(v))
		} else if (fd.Kind() == protoreflect.Int32Kind || fd.Kind() == protoreflect.Sint32Kind || fd.Kind() == protoreflect.Sfixed32Kind) && (n < -1<<31 || n >= 1<<31) {
			c.add(pos, "%s: %s is outside the 32-bit range", owner, path)
		}
	case protoreflect.Uint32Kind, protoreflect.Uint64Kind, protoreflect.Fixed32Kind, protoreflect.Fixed64Kind:
		n, ok := v.(int64)
		if !ok {
			c.add(pos, "%s: %s must be an int, not %s", owner, path, typeName(v))
		} else if n < 0 || ((fd.Kind() == protoreflect.Uint32Kind || fd.Kind() == protoreflect.Fixed32Kind) && n >= 1<<32) {
			c.add(pos, "%s: %s is outside the range of its type", owner, path)
		}
	case protoreflect.EnumKind:
		s, ok := v.(string)
		if !ok {
			c.add(pos, "%s: %s must be a string, not %s", owner, path, typeName(v))
			return
		}
		names := enumNames(fd.Enum())
		for _, name := range names {
			if name == s {
				return
			}
		}
		c.add(pos, "%s: %s must be one of %s, not %q", owner, path, strings.Join(names, ", "), s)
	case protoreflect.MessageKind, protoreflect.GroupKind:
		switch fd.Message().FullName() {
		case "google.protobuf.Struct":
			c.freeForm(v, pos, owner, path)
			return
		case "google.protobuf.Value", "google.protobuf.ListValue":
			c.add(pos, "%s: %s has the type %s, which polymorph cannot check; the schema should use google.protobuf.Struct", owner, path, fd.Message().FullName())
			return
		}
		m, ok := v.(*eval.Map)
		if !ok {
			c.add(pos, "%s: %s must be a block or map, not %s", owner, path, typeName(v))
			return
		}
		c.message(fd.Message(), m, pos, owner, path+".", false)
	default:
		c.add(pos, "%s: %s has a type polymorph cannot check", owner, path)
	}
}

// freeForm checks a google.protobuf.Struct: a map of strings, ints, bools, lists and maps.
func (c *checker) freeForm(v any, pos syntax.Pos, owner, path string) {
	m, ok := v.(*eval.Map)
	if !ok {
		c.add(pos, "%s: %s must be a map, not %s", owner, path, typeName(v))
		return
	}
	c.freeFormValue(m, pos, owner, path)
}

func (c *checker) freeFormValue(v any, pos syntax.Pos, owner, path string) {
	switch x := v.(type) {
	case string, bool, int64, *eval.Template:
	case []any:
		for i, item := range x {
			c.freeFormValue(item, pos, owner, fmt.Sprintf("%s[%d]", path, i))
		}
	case *eval.Map:
		for _, key := range x.Keys {
			c.freeFormValue(x.Values[key], pos, owner, path+"."+key)
		}
	default:
		c.add(pos, "%s: %s cannot hold %s; use strings, ints, bools, lists and maps", owner, path, typeName(v))
	}
}

// article is "an" before a vowel, for messages such as "an event_bus".
func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}
