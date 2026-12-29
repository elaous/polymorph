package conformance

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	fncompile "github.com/elaous/polymorph/fn/compile"
)

const widthsSource = `package widths.v1

struct Line {
  price: float32
  quantity: int32
  tag: bytes
}

function squares(a: list<int32>) -> list<int32> { a.map(x, x * x) }
function square(n: int32) -> int32 { n * n }
function divide(a: int64, b: int64) -> int64 { a / b }
function at(a: list<int32>, i: int64) -> int32 { a[i] * a[i] }
function dot(a: list<float64>, b: list<float64>) -> float64 {
  require size(a) == size(b)
  reduce(lists.range(size(a)), i, acc, 0.0, acc + a[i] * b[i])
}
function scale(x: float64) -> float64 { x * 3.0 }
function same(a: list<int32>) -> list<int32> { a }
function sum_bytes(data: bytes) -> uint32 { reduce(lists.range(size(data)), i, acc, uint32(0), acc + uint32(data.at(i))) }
function join(a: bytes, b: bytes) -> bytes { a + b }
function byte_square(data: bytes) -> uint8 { data.at(0) * data.at(0) }
function total(lines: list<Line>) -> int32 { reduce(lines, l, acc, int32(0), acc + l.quantity * l.quantity) }
function tags(lines: list<Line>) -> bytes { reduce(lines, l, acc, b"", acc + l.tag) }
`

// The stand-ins wrap and round as NumPy scalars do.
const widthsDriver = `import operator
import struct

from widths_v1.widths import *


class Int32:
    def __init__(self, value):
        self.value = (value + 2**31) % 2**32 - 2**31

    def __index__(self):
        return self.value

    def __mul__(self, other):
        return Int32(self.value * operator.index(other))

    def __add__(self, other):
        return Int32(self.value + operator.index(other))

    __rmul__ = __mul__
    __radd__ = __add__


class UInt8(Int32):
    def __init__(self, value):
        self.value = value % 256

    def __mul__(self, other):
        return UInt8(self.value * operator.index(other))

    def __add__(self, other):
        return UInt8(self.value + operator.index(other))

    __rmul__ = __mul__
    __radd__ = __add__


class Int64(Int32):
    def __init__(self, value):
        self.value = value

    def __floordiv__(self, other):
        return self

    def __abs__(self):
        return self

    def __neg__(self):
        return self


class Float32:
    def __init__(self, value):
        self.value = struct.unpack("f", struct.pack("f", value))[0]

    def __float__(self):
        return self.value

    def __mul__(self, other):
        return Float32(self.value * float(other))

    def __add__(self, other):
        return Float32(self.value + float(other))

    __rmul__ = __mul__
    __radd__ = __add__


def show(call):
    try:
        result = call()
    except (ArithmeticError, TypeError) as error:
        print(type(error).__name__)
        return
    if isinstance(result, list):
        print([(type(v).__name__, operator.index(v)) for v in result])
    else:
        print(type(result).__name__, result)


def run(int32, int64, uint8, float32):
    show(lambda: squares([int32(50000)]))
    show(lambda: square(int32(50000)))
    show(lambda: divide(int64(-(2**63)), int64(-1)))
    show(lambda: at([int32(50000)], int64(0)))
    show(lambda: dot([float32(0.1)], [float32(3)]))
    show(lambda: scale(float32(0.1)))
    show(lambda: same([int32(7)]))
    show(lambda: sum_bytes([uint8(200), uint8(100)]))
    show(lambda: join([uint8(200)], [uint8(100)]))
    show(lambda: byte_square([uint8(16)]))
    show(lambda: total([Line(float32(1), int32(50000), b"")]))
    show(lambda: tags([Line(float32(1), int32(1), [uint8(65)])]))


run(Int32, Int64, UInt8, Float32)
show(lambda: square(2.5))
try:
    import numpy
except ImportError:
    pass
else:
    print("numpy")
    run(numpy.int32, numpy.int64, numpy.uint8, numpy.float32)
    show(lambda: join(numpy.array([200], numpy.uint8), numpy.array([100], numpy.uint8)))
`

const widthsWant = `OverflowError
OverflowError
OverflowError
OverflowError
float 0.30000000447034836
float 0.30000000447034836
[('int', 7)]
int 300
bytes b'\xc8d'
OverflowError
OverflowError
bytes b'A'
`

func TestPythonConvertsNumPyWidths(t *testing.T) {
	requireTools(t, "python3")
	dir := t.TempDir()
	source := filepath.Join(dir, "widths.poly")
	if err := os.WriteFile(source, []byte(widthsSource), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := fncompile.File(source, "python")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{"driver.py": widthsDriver}
	for name, content := range files {
		out[name[len("python/"):]] = content
	}
	runs, err := execute(context.Background(), Program{Files: out, Run: []string{"python3", "driver.py"}}, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	got := runs[0].output
	want := widthsWant + "TypeError\n"
	if len(got) > len(want) {
		want += "numpy\n" + widthsWant + "bytes b'\\xc8d'\n"
	}
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
