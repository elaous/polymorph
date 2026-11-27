// Package schema checks evaluated resources against protobuf descriptors.
package schema

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Field numbers of the cloudgear.v1 options in proto/cloudgear/v1/options.proto.
const (
	optDefaultValue protowire.Number = 50002
	optReferences   protowire.Number = 50003
	optRequired     protowire.Number = 50004
	optExtends      protowire.Number = 50013
	optEnumName     protowire.Number = 50021
)

type Schema struct {
	kinds map[string]protoreflect.MessageDescriptor
	// parents maps a kind to the kind it extends.
	parents map[string]string
}

var camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// KindName is the resource kind a message is declared as: BlobStore is blob_store.
func KindName(message protoreflect.Name) string {
	return strings.ToLower(camelBoundary.ReplaceAllString(string(message), "${1}_${2}"))
}

// Load reads a serialized FileDescriptorSet, such as `buf build -o image.binpb` writes.
// A top-level message with a string field called "name" is a resource kind. With packages
// given, only messages in those protobuf packages (or below them) count; without, every
// package except google.* does.
func Load(data []byte, packages ...string) (*Schema, error) {
	var set descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(data, &set); err != nil {
		return nil, fmt.Errorf("schema is not a descriptor set: %w", err)
	}
	files, err := protodesc.NewFiles(&set)
	if err != nil {
		return nil, fmt.Errorf("schema is invalid: %w", err)
	}
	s := &Schema{kinds: map[string]protoreflect.MessageDescriptor{}, parents: map[string]string{}}
	var collision error
	files.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		if !inPackages(string(file.Package()), packages) {
			return true
		}
		messages := file.Messages()
		for i := 0; i < messages.Len(); i++ {
			md := messages.Get(i)
			if _, extends := unknownString(md.Options(), optExtends); extends && !isKindMessage(md) {
				collision = fmt.Errorf("%s has an extends option but no string field \"name\", so it is not a resource kind", md.FullName())
				return false
			}
			if isKindMessage(md) {
				kind := KindName(md.Name())
				if other, taken := s.kinds[kind]; taken {
					collision = fmt.Errorf("messages %s and %s are both the resource kind %q; limit the schema to one package", other.FullName(), md.FullName(), kind)
					return false
				}
				s.kinds[kind] = md
			}
		}
		return true
	})
	if collision != nil {
		return nil, collision
	}
	if err := s.loadExtends(); err != nil {
		return nil, err
	}
	if err := s.validateReferences(); err != nil {
		return nil, err
	}
	if len(s.kinds) == 0 {
		return nil, fmt.Errorf("schema declares no resource kinds (a message with a string field \"name\")")
	}
	return s, nil
}

func isKindMessage(md protoreflect.MessageDescriptor) bool {
	name := md.Fields().ByName("name")
	return name != nil && name.Kind() == protoreflect.StringKind && !name.IsList()
}

func inPackages(pkg string, packages []string) bool {
	if len(packages) == 0 {
		return pkg != "google" && !strings.HasPrefix(pkg, "google.")
	}
	for _, p := range packages {
		if pkg == p || strings.HasPrefix(pkg, p+".") {
			return true
		}
	}
	return false
}

// loadExtends reads each kind's extends option, which names the kind it is a subtype of.
func (s *Schema) loadExtends() error {
	for _, kind := range s.Kinds() {
		md := s.kinds[kind]
		parent, ok := unknownString(md.Options(), optExtends)
		if !ok {
			continue
		}
		parentKind := KindName(protoreflect.Name(parent))
		if _, known := s.kinds[parentKind]; !known {
			return fmt.Errorf("%s extends %q, which is not a resource kind in the loaded packages; use the message name, such as \"BlobStore\"", md.FullName(), parent)
		}
		s.parents[kind] = parentKind
	}
	for _, kind := range s.Kinds() {
		seen := map[string]bool{kind: true}
		for next, ok := s.parents[kind]; ok; next, ok = s.parents[next] {
			if seen[next] {
				return fmt.Errorf("kind %q is part of an extends loop", next)
			}
			seen[next] = true
		}
	}
	return nil
}

// hasSubtypes reports whether any kind extends the given one.
func (s *Schema) hasSubtypes(kind string) bool {
	for _, parent := range s.parents {
		if parent == kind {
			return true
		}
	}
	return false
}

// Parent returns the kind a kind extends.
func (s *Schema) Parent(kind string) (string, bool) {
	parent, ok := s.parents[kind]
	return parent, ok
}

// EnumValue is a value of an enum: the protobuf name and the spelling setup files use.
type EnumValue struct {
	ProtoName string
	Spelling  string
}

// EnumValues returns the values of an enum without the zero value.
func EnumValues(ed protoreflect.EnumDescriptor) []EnumValue {
	var out []EnumValue
	values := ed.Values()
	for i := 0; i < values.Len(); i++ {
		v := values.Get(i)
		if v.Number() == 0 {
			continue
		}
		spelling := strings.ToLower(string(v.Name()))
		if name, ok := unknownString(v.Options(), optEnumName); ok {
			spelling = name
		}
		out = append(out, EnumValue{ProtoName: string(v.Name()), Spelling: spelling})
	}
	return out
}

// IsA reports whether a resource of kind has, or extends, the wanted kind.
func (s *Schema) IsA(kind, want string) bool {
	for {
		if kind == want {
			return true
		}
		next, ok := s.parents[kind]
		if !ok {
			return false
		}
		kind = next
	}
}

// validateReferences fails when a references option names something that is not a resource kind.
// It follows message-typed fields, so a shared message such as a secret reference is checked too.
func (s *Schema) validateReferences() error {
	var failure error
	seen := map[protoreflect.FullName]bool{}
	var walk func(md protoreflect.MessageDescriptor)
	walk = func(md protoreflect.MessageDescriptor) {
		if seen[md.FullName()] {
			return
		}
		seen[md.FullName()] = true
		fields := md.Fields()
		for i := 0; i < fields.Len() && failure == nil; i++ {
			fd := fields.Get(i)
			if kind, ok := ReferenceOf(fd); ok {
				if _, known := s.kinds[kind]; !known {
					failure = fmt.Errorf("%s references %q, which is not a resource kind; use the message name, such as \"Dns\"", fd.FullName(), kind)
				} else if fd.Kind() != protoreflect.StringKind && !(fd.IsMap() && fd.MapValue().Kind() == protoreflect.StringKind) {
					failure = fmt.Errorf("%s has a references option but is not a string field", fd.FullName())
				}
			}
			switch {
			case fd.IsMap() && fd.MapValue().Kind() == protoreflect.MessageKind:
				walk(fd.MapValue().Message())
			case !fd.IsMap() && fd.Kind() == protoreflect.MessageKind:
				walk(fd.Message())
			}
		}
		nested := md.Messages()
		for i := 0; i < nested.Len() && failure == nil; i++ {
			walk(nested.Get(i))
		}
	}
	for _, kind := range s.Kinds() {
		if failure == nil {
			walk(s.kinds[kind])
		}
	}
	return failure
}

// Kinds returns the resource kinds, sorted.
func (s *Schema) Kinds() []string {
	out := make([]string, 0, len(s.kinds))
	for k := range s.kinds {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Schema) Message(kind string) (protoreflect.MessageDescriptor, bool) {
	md, ok := s.kinds[kind]
	return md, ok
}

// unknownString reads a string option the Go runtime keeps as an unknown field.
func unknownString(options proto.Message, number protowire.Number) (string, bool) {
	if options == nil || !options.ProtoReflect().IsValid() {
		return "", false
	}
	raw := options.ProtoReflect().GetUnknown()
	for len(raw) > 0 {
		num, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return "", false
		}
		raw = raw[n:]
		size := protowire.ConsumeFieldValue(num, typ, raw)
		if size < 0 {
			return "", false
		}
		if num == number && typ == protowire.BytesType {
			v, _ := protowire.ConsumeBytes(raw)
			return string(v), true
		}
		raw = raw[size:]
	}
	return "", false
}

// RequiredOf reports whether the field's required option is true.
func RequiredOf(fd protoreflect.FieldDescriptor) bool {
	options := fd.Options()
	if options == nil || !options.ProtoReflect().IsValid() {
		return false
	}
	raw := options.ProtoReflect().GetUnknown()
	required := false
	for len(raw) > 0 {
		num, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return false
		}
		raw = raw[n:]
		size := protowire.ConsumeFieldValue(num, typ, raw)
		if size < 0 {
			return false
		}
		if num == optRequired && typ == protowire.VarintType {
			v, _ := protowire.ConsumeVarint(raw)
			required = v != 0
		}
		raw = raw[size:]
	}
	return required
}

// enumNames returns the spellings setup files use for an enum, without the zero value.
func enumNames(ed protoreflect.EnumDescriptor) []string {
	var names []string
	values := ed.Values()
	for i := 0; i < values.Len(); i++ {
		v := values.Get(i)
		if v.Number() == 0 {
			continue
		}
		if name, ok := unknownString(v.Options(), optEnumName); ok {
			names = append(names, name)
		} else {
			names = append(names, strings.ToLower(string(v.Name())))
		}
	}
	return names
}

// ReferenceOf returns the resource kind a string field names, from its references option.
// The option holds the message name, for example "Dns" for the kind dns.
func ReferenceOf(fd protoreflect.FieldDescriptor) (string, bool) {
	message, ok := unknownString(fd.Options(), optReferences)
	if !ok {
		return "", false
	}
	return KindName(protoreflect.Name(message)), true
}

// DefaultOf returns the field's default_value option.
func DefaultOf(fd protoreflect.FieldDescriptor) (string, bool) {
	return unknownString(fd.Options(), optDefaultValue)
}
