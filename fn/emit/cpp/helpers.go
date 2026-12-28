package cpp

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

var identifier = regexp.MustCompile(`[A-Za-z_]\w*`)

var exceptions = map[ir.FailKind]string{
	ir.RequireFailed: "std::invalid_argument", ir.Overflow: "std::overflow_error",
	ir.DivisionByZero: "std::domain_error", ir.ModulusByZero: "std::domain_error",
	ir.IndexOutOfRange: "std::out_of_range", ir.RangeOutOfBounds: "std::out_of_range",
	ir.ConversionOutOfRange: "std::out_of_range", ir.NaNComparison: "std::domain_error",
	ir.EmptyList: "std::invalid_argument", ir.InvalidUTF8: "std::invalid_argument",
	ir.KeyNotFound:  "std::out_of_range",
	ir.DuplicateKey: "std::invalid_argument",
}

func (g *generator) throw(kind ir.FailKind, message string) string {
	g.include("stdexcept")
	return "throw " + exceptions[kind] + "(" + quote(message) + ");"
}

type helper struct {
	name     string
	includes []string
	needs    []string
	// source marks each throw with a line like !overflow.
	source string
}

var throws = map[string]ir.FailKind{
	"overflow": ir.Overflow, "divide": ir.DivisionByZero, "modulus": ir.ModulusByZero, "index": ir.IndexOutOfRange, "key": ir.KeyNotFound,
	"range": ir.RangeOutOfBounds, "conversion": ir.ConversionOutOfRange, "nan": ir.NaNComparison, "utf8": ir.InvalidUTF8,
}

func signed(name, parameters, body string, includes ...string) helper {
	return integerHelper("std::signed_integral", name, parameters, body, includes...)
}

func unsigned(name, parameters, body string, includes ...string) helper {
	return integerHelper("std::unsigned_integral", name, parameters, body, includes...)
}

func integerHelper(concept, name, parameters, body string, includes ...string) helper {
	return helper{
		name: name, includes: append([]string{"concepts"}, includes...),
		source: fmt.Sprintf("template <%s T>\nT %s(%s) {\n%s}\n", concept, name, parameters, body),
	}
}

func divide(op, zero string) string {
	return fmt.Sprintf(`  if (b == 0) {
    !%s
  }
  if (b == -1 && a == std::numeric_limits<T>::min()) {
    !overflow
  }
  return static_cast<T>(a %s b);
`, zero, op)
}

func divideUnsigned(op, zero string) string {
	return fmt.Sprintf(`  if (b == 0) {
    !%s
  }
  return static_cast<T>(a %s b);
`, zero, op)
}

func checked(condition, result string) string {
	return "  if (" + condition + ") {\n    !overflow\n  }\n  return static_cast<T>(" + result + ");\n"
}

func extreme(name, pick string) helper {
	return helper{
		name: name, includes: []string{"algorithm", "cmath", "concepts"},
		source: fmt.Sprintf(`template <std::floating_point T>
T %s(T a, T b) {
  if (std::isnan(a) || std::isnan(b)) {
    !nan
  }
  return std::%s(a, b);
}
`, name, pick),
	}
}

var helpers = map[string]helper{
	"orEmpty": {name: "OrEmpty", includes: []string{"optional", "string"}, source: `// The empty string when unset.
const std::string& OrEmpty(const std::optional<std::string>& value) {
  static const std::string empty;
  return value ? *value : empty;
}
`},
	"boolArray": {
		name: "BoolArray", includes: []string{"algorithm", "cstddef", "memory", "span", "vector"},
		source: `// std::vector<bool> has no contiguous storage.
class BoolArray {
 public:
  explicit BoolArray(const std::vector<bool>& values)
      : size_(values.size()), data_(std::make_unique<bool[]>(size_)) {
    std::copy(values.begin(), values.end(), data_.get());
  }
  operator std::span<const bool>() const { return {data_.get(), size_}; }

 private:
  std::size_t size_;
  std::unique_ptr<bool[]> data_;
};
`,
	},
	"addSigned": signed("CheckedAdd", "T a, T b", `  using Limits = std::numeric_limits<T>;
`+checked("b > 0 ? a > Limits::max() - b : a < Limits::min() - b", "a + b"), "limits"),
	"subSigned": signed("CheckedSub", "T a, T b", `  using Limits = std::numeric_limits<T>;
`+checked("b < 0 ? a > Limits::max() + b : a < Limits::min() + b", "a - b"), "limits"),
	"mulSigned": signed("CheckedMul", "T a, T b", `  using Limits = std::numeric_limits<T>;
  const bool overflows =
      a > 0 ? (b > 0 ? a > Limits::max() / b : b < Limits::min() / a)
            : (b > 0 ? a < Limits::min() / b : a != 0 && b < Limits::max() / a);
`+checked("overflows", "a * b"), "limits"),
	"divSigned": signed("CheckedDiv", "T a, T b", divide("/", "divide"), "limits"),
	"remSigned": signed("CheckedRem", "T a, T b", divide("%", "modulus"), "limits"),
	"neg":       signed("CheckedNeg", "T a", checked("a == std::numeric_limits<T>::min()", "-a"), "limits"),
	"abs": {
		name: "CheckedAbs", includes: []string{"concepts"}, needs: []string{"neg"},
		source: "template <std::signed_integral T>\nT CheckedAbs(T a) {\n  return a < 0 ? CheckedNeg(a) : a;\n}\n",
	},
	"addUnsigned": unsigned("CheckedAdd", "T a, T b", checked("a > std::numeric_limits<T>::max() - b", "a + b"), "limits"),
	"subUnsigned": unsigned("CheckedSub", "T a, T b", checked("b > a", "a - b")),
	"mulUnsigned": unsigned("CheckedMul", "T a, T b", checked("b != 0 && a > std::numeric_limits<T>::max() / b", "a * b"), "limits"),
	"divUnsigned": unsigned("CheckedDiv", "T a, T b", divideUnsigned("/", "divide")),
	"remUnsigned": unsigned("CheckedRem", "T a, T b", divideUnsigned("%", "modulus")),
	"cast": {name: "CheckedCast", includes: []string{"concepts", "utility"}, source: `template <std::integral To, std::integral From>
To CheckedCast(From value) {
  if (!std::in_range<To>(value)) {
    !conversion
  }
  return static_cast<To>(value);
}
`},
	"truncate": {name: "CheckedTruncate", includes: []string{"cmath", "concepts", "limits"}, source: `template <std::integral To>
To CheckedTruncate(double value) {
  using Limits = std::numeric_limits<To>;
  const double truncated = std::trunc(value);
  // Both bounds are exact doubles; NaN fails both.
  if (!(truncated >= static_cast<double>(Limits::min()) &&
        truncated < std::ldexp(1.0, Limits::digits))) {
    !conversion
  }
  return static_cast<To>(truncated);
}
`},
	"at": {name: "CheckedAt", includes: []string{"cstddef", "cstdint", "utility"}, source: `template <typename Items>
decltype(auto) CheckedAt(const Items& items, std::int64_t index) {
  if (index < 0 || std::cmp_greater_equal(index, items.size())) {
    !index
  }
  return items[static_cast<std::size_t>(index)];
}
`},
	"keys": {name: "SortedKeys", includes: []string{"map", "vector"},
		source: `template <typename K, typename V>
std::vector<K> SortedKeys(const std::map<K, V, std::less<>>& items) {
  std::vector<K> keys;
  keys.reserve(items.size());
  for (const auto& entry : items) {
    keys.push_back(entry.first);
  }
  return keys;
}
`},
	"setItems": {name: "SortedKeys", includes: []string{"functional", "set", "vector"},
		source: `template <typename T>
std::vector<T> SortedKeys(const std::set<T, std::less<>>& items) {
  return {items.begin(), items.end()};
}
`},
	"toSet": {name: "ToSet", includes: []string{"functional", "set"}, source: `template <typename Items>
auto ToSet(const Items& items) {
  return std::set<typename Items::value_type, std::less<>>(items.begin(),
                                                           items.end());
}
`},
	// A reference parameter for the key trips GCC -Wdangling-reference.
	"find": {name: "CheckedFind", includes: []string{"map", "string", "string_view", "type_traits"},
		source: `template <typename K, typename V>
const V& CheckedFind(
    const std::map<K, V, std::less<>>& items,
    std::conditional_t<std::is_same_v<K, std::string>, std::string_view, K>
        key) {
  const auto found = items.find(key);
  if (found == items.end()) {
    !key
  }
  return found->second;
}
`},
	"rangeSize": {name: "CheckedRangeSize", includes: []string{"cstddef", "cstdint", "limits"}, source: `std::size_t CheckedRangeSize(std::int64_t size) {
  if (size < 0 || size > std::numeric_limits<std::int32_t>::max()) {
    !range
  }
  return static_cast<std::size_t>(size);
}
`},
	"least":    extreme("CheckedLeast", "min"),
	"greatest": extreme("CheckedGreatest", "max"),
	"concat": {name: "Concat", includes: []string{"cstdint", "span", "vector"}, source: `std::vector<std::uint8_t> Concat(std::span<const std::uint8_t> a,
                                 std::span<const std::uint8_t> b) {
  std::vector<std::uint8_t> out;
  out.reserve(a.size() + b.size());
  out.insert(out.end(), a.begin(), a.end());
  out.insert(out.end(), b.begin(), b.end());
  return out;
}
`},
	"join": {name: "Join", includes: []string{"vector"}, source: `template <class T, class... Parts>
std::vector<T> Join(const Parts&... parts) {
  std::vector<T> out;
  out.reserve((parts.size() + ...));
  (out.insert(out.end(), parts.begin(), parts.end()), ...);
  return out;
}
`},
	"appendBytes": {name: "AppendBytes", includes: []string{"cstdint", "span", "vector"}, source: `void AppendBytes(std::vector<std::uint8_t>& out,
                 std::span<const std::uint8_t> part) {
  out.insert(out.end(), part.begin(), part.end());
}
`},
	"encode": {name: "EncodeUtf8", includes: []string{"cstdint", "string_view", "vector"}, source: `std::vector<std::uint8_t> EncodeUtf8(std::string_view text) {
  return {text.begin(), text.end()};
}
`},
	"codePoints": {name: "CodePointCount", includes: []string{"algorithm", "cstddef", "string_view"}, source: `std::size_t CodePointCount(std::string_view text) {
  // Every byte except a continuation byte starts a code point.
  return static_cast<std::size_t>(std::ranges::count_if(text, [](char c) {
    return (static_cast<unsigned char>(c) & 0xC0) != 0x80;
  }));
}
`},
	"decode": {name: "DecodeUtf8", includes: []string{"cstddef", "cstdint", "span", "string"}, source: `std::string DecodeUtf8(std::span<const std::uint8_t> data) {
  for (std::size_t i = 0; i < data.size();) {
    const std::uint8_t lead = data[i];
    std::size_t length = 1;
    // Bounds of the second byte exclude overlong forms and surrogates.
    std::uint8_t low = 0x80;
    std::uint8_t high = 0xBF;
    if (lead >= 0xC2 && lead <= 0xDF) {
      length = 2;
    } else if (lead >= 0xE0 && lead <= 0xEF) {
      length = 3;
      low = lead == 0xE0 ? 0xA0 : 0x80;
      high = lead == 0xED ? 0x9F : 0xBF;
    } else if (lead >= 0xF0 && lead <= 0xF4) {
      length = 4;
      low = lead == 0xF0 ? 0x90 : 0x80;
      high = lead == 0xF4 ? 0x8F : 0xBF;
    } else if (lead >= 0x80) {
      !utf8
    }
    if (length > data.size() - i) {
      !utf8
    }
    for (std::size_t j = 1; j < length; ++j) {
      if (data[i + j] < low || data[i + j] > high) {
        !utf8
      }
      low = 0x80;
      high = 0xBF;
    }
    i += length;
  }
  return {data.begin(), data.end()};
}
`},
}

// helper marks a helper as used and returns its C++ name.
func (g *generator) helper(key string) string {
	g.helpers[key] = true
	return g.renamed[helpers[key].name]
}

// helperSource writes the helpers in use, each after those it needs.
func (g *generator) helperSource() string {
	var keys []string
	for key := range g.helpers {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var out strings.Builder
	done := map[string]bool{}
	var add func(key string)
	add = func(key string) {
		if done[key] {
			return
		}
		done[key] = true
		h := helpers[key]
		for _, n := range h.needs {
			add(n)
		}
		g.include(h.includes...)
		source := h.source
		for name, kind := range throws {
			if strings.Contains(source, "!"+name+"\n") {
				source = strings.ReplaceAll(source, "!"+name+"\n", g.throw(kind, kind.Message())+"\n")
			}
		}
		source = identifier.ReplaceAllStringFunc(source, func(word string) string {
			if name, ok := g.renamed[word]; ok {
				return name
			}
			return word
		})
		out.WriteString("\n" + source)
	}
	for _, key := range keys {
		add(key)
	}
	return out.String()
}
