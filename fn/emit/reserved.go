package emit

import "strings"

// Names that backends avoid; public ones are rejected.

// PythonKeywords cannot be identifiers.
var PythonKeywords = strings.Fields(`False None True and as assert async await break class continue def del elif else
	except finally for from global if import in is lambda nonlocal not or pass raise return try while
	with yield _`)

// PythonReserved is what generated code or readers expect.
var PythonReserved = strings.Fields(`abs all any bin bool bytearray bytes chr complex dict dir divmod enumerate eval exec
	filter float format hash hex id input int isinstance iter len list map max memoryview min next object
	oct open ord pow print range repr reversed round set slice sorted str sum super tuple type vars zip
	ArithmeticError Exception IndexError LookupError OverflowError UnicodeDecodeError ValueError ZeroDivisionError
	ctypes math operator re dataclass Iterator Mapping Sequence TypeVar Protocol Final NamedTuple`)

// TypeScriptKeywords cannot be identifiers.
var TypeScriptKeywords = strings.Fields(`arguments await break case catch class const continue debugger default delete
	do else enum eval export extends false finally for function if implements import in instanceof interface
	let new null package private protected public return static super switch this throw true try typeof
	undefined var void while with yield NaN Infinity`)

// TypeScriptGlobals are written unqualified.
var TypeScriptGlobals = strings.Fields(`Array ArrayLike BigInt Generator Map Math Number Promise ReadonlyMap Uint8Array TextDecoder TextEncoder Error RangeError`)

// CppKeywords includes macros and names headers declare.
var CppKeywords = strings.Fields(`alignas alignof and and_eq asm auto bitand bitor bool break case catch char
	char8_t char16_t char32_t class compl concept const consteval constexpr constinit const_cast continue
	co_await co_return co_yield decltype default delete do double dynamic_cast else enum explicit export
	extern false float for friend goto if inline int long mutable namespace new noexcept not not_eq nullptr
	operator or or_eq private protected public register reinterpret_cast requires return short signed sizeof
	static static_assert static_cast struct switch template this thread_local throw true try typedef typeid
	typename union unsigned using virtual void volatile wchar_t while xor xor_eq
	std assert errno offsetof NULL EOF NAN INFINITY stdin stdout stderr main`)

// CSharpFramework types are written unqualified.
var CSharpFramework = strings.Fields(`System Math MathF Encoding Utf8 List ReadOnlySpan Task CancellationToken IReadOnlyList
	IEnumerable ReadOnlyMemory Func Regex RegexOptions GeneratedRegex Rune StringComparison ArgumentException ArgumentOutOfRangeException ArithmeticException DecoderFallbackException
	DivideByZeroException IndexOutOfRangeException InvalidOperationException OverflowException
	IBinaryInteger IMinMaxValue INumber StringBuilder ArrayBufferWriter KeyNotFoundException`)

// RustPrelude is what generated code uses for itself.
var RustPrelude = []string{
	"Error", "String", "Vec", "Result", "Option", "Box", "Some", "None", "Ok", "Err", "Self", "Clone", "Debug",
	"Default", "PartialEq", "Eq", "std", "vec",
	"i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64", "usize", "bool", "str",
}

// RustUnraw words cannot be raw identifiers.
var RustUnraw = []string{"self", "super", "crate", "_"}

// RustHelpers lists the functions that generated Rust can define.
func RustHelpers() []string {
	names := strings.Fields("started until_error item_at range_len matches_pattern checked_min checked_max")
	for _, bits := range strings.Fields("8 16 32 64") {
		names = append(names, "to_i"+bits, "to_u"+bits, "div_i"+bits, "rem_i"+bits)
	}
	return names
}
