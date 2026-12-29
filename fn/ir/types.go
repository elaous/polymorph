// Package ir is the typed tree emitters turn into source.
package ir

// Kind is the kind of a type. Every number has its own kind.
type Kind int

const (
	Invalid Kind = iota
	Int8
	Int16
	Int32
	Int64
	Uint8
	Uint16
	Uint32
	Uint64
	Float32
	Float64
	Bool
	String
	Bytes
	// Index is a list position or size, the language's natural index type.
	Index
	List
	Record
	Map
	Set
)

var kindNames = [...]string{
	"invalid", "int8", "int16", "int32", "int64", "uint8", "uint16", "uint32", "uint64",
	"float32", "float64", "bool", "string", "bytes", "index", "list", "message", "map", "set",
}

func (k Kind) String() string { return kindNames[k] }

func (k Kind) Signed() bool   { return k >= Int8 && k <= Int64 }
func (k Kind) Unsigned() bool { return k >= Uint8 && k <= Uint64 }
func (k Kind) Integer() bool  { return k >= Int8 && k <= Uint64 }
func (k Kind) Float() bool    { return k == Float32 || k == Float64 }
func (k Kind) Numeric() bool  { return k.Integer() || k.Float() }

// Bits is the width of a number.
func (k Kind) Bits() int {
	switch k {
	case Int8, Uint8:
		return 8
	case Int16, Uint16:
		return 16
	case Int32, Uint32, Float32:
		return 32
	case Int64, Uint64, Float64:
		return 64
	}
	return 0
}

// Type is comparable with Equal; Elem is set for lists, maps and sets,
// Key for maps, Message for records.
type Type struct {
	Kind    Kind
	Key     *Type
	Elem    *Type
	Message *Message
}

// Scalar returns the type of a kind that is not a list or a record.
func Scalar(k Kind) Type { return Type{Kind: k} }

func ListOf(elem Type) Type { return Type{Kind: List, Elem: &elem} }

func MapOf(key, value Type) Type { return Type{Kind: Map, Key: &key, Elem: &value} }

func SetOf(elem Type) Type { return Type{Kind: Set, Elem: &elem} }

func RecordOf(m *Message) Type { return Type{Kind: Record, Message: m} }

func (t Type) Equal(u Type) bool {
	if t.Kind != u.Kind || t.Message != u.Message {
		return false
	}
	switch t.Kind {
	case List, Set:
		return t.Elem.Equal(*u.Elem)
	case Map:
		return t.Key.Equal(*u.Key) && t.Elem.Equal(*u.Elem)
	}
	return true
}

func (t Type) String() string {
	switch t.Kind {
	case List:
		return "list(" + t.Elem.String() + ")"
	case Map:
		return "map(" + t.Key.String() + ", " + t.Elem.String() + ")"
	case Set:
		return "set(" + t.Elem.String() + ")"
	case Record:
		return t.Message.FullName
	}
	return t.Kind.String()
}

// Message is a protobuf message used as a value.
type Message struct {
	// Results marks the named results of one function.
	Results bool
	// FullName includes the protobuf package; Name omits it and keeps nesting dots.
	FullName, Name string
	Doc            string
	Fields         []*Field
}

type Field struct {
	Name string
	Doc  string
	Type Type
	// Optional fields may be unset and then read as the zero value.
	Optional bool
}
