package cpp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

// yield is the type a stream function returns.
func (b *body) yield() string {
	return b.renamed["Stream"] + "<" + b.owned(*b.fn.Result.Elem) + ">"
}

// deleted rejects temporary vectors, which the stream would outlive.
func (b *body) deleted(out *strings.Builder) {
	for i, p := range b.fn.Params {
		if p.Type.Kind != ir.List && p.Type.Kind != ir.Bytes {
			continue
		}
		params := b.parameters(false)
		params[i] = b.owned(p.Type) + "&& " + b.params[i]
		head := b.yield() + " " + b.funcs[b.fn] + "("
		out.WriteString(parameters(head, params, ") = delete") + ";\n\n")
	}
}

// split returns the functions that define a stream, helper first.
func (g *generator) split(f *ir.Function) []*body {
	if len(f.Body) == 0 || f.Items == nil {
		whole := *f
		if len(f.Body) == 0 {
			whole.Body = f.Items
		}
		g.funcs[&whole] = g.funcs[f]
		b := g.newBody(&whole)
		b.holdsItems = len(f.Body) == 0
		return []*body{b}
	}
	call := g.newBody(f)
	items := &ir.Function{Result: f.Result, Body: f.Items, Stream: true}
	g.funcs[items] = g.namer().Unique(g.funcs[f] + "Items")
	g.reserved.Unique(g.funcs[items])
	// Locals of the caller die with it, so the stream owns them.
	locals := map[*ir.Var]bool{}
	read := map[*ir.Var]bool{}
	ir.Walk(f.Items, func(ir.Stmt) {}, func(e ir.Expr) {
		if r, ok := e.(*ir.Ref); ok {
			read[r.Var] = true
		}
	})
	for _, p := range f.Params {
		if read[p] {
			items.Params = append(items.Params, p)
		}
	}
	ir.Walk(f.Body, func(s ir.Stmt) {
		var declared []*ir.Var
		switch s := s.(type) {
		case *ir.Let:
			declared = []*ir.Var{s.Var}
		case *ir.NewList:
			declared = []*ir.Var{s.Var}
		case *ir.LetResults:
			declared = s.Vars
		}
		for _, v := range declared {
			if v != nil && read[v] && !locals[v] {
				locals[v] = true
				items.Params = append(items.Params, v)
			}
		}
	}, func(ir.Expr) {})
	call.forward = items
	held := g.newStream(items, locals)
	held.holdsItems = true
	return []*body{held, call}
}

// start calls the function that holds the items.
func (b *body) start() {
	// Argument order is unspecified, so nothing borrowed may be moved from.
	borrows := slices.ContainsFunc(b.forward.Params, func(v *ir.Var) bool {
		return b.reprs[v] != byValue && !slices.Contains(b.fn.Params, v)
	})
	args := make([]string, len(b.forward.Params))
	for i, v := range b.forward.Params {
		name := b.vars[v]
		args[i] = name
		if !allocates(v.Type) {
			continue
		}
		list := v.Type.Kind == ir.List || v.Type.Kind == ir.Bytes
		switch r := b.reprs[v]; {
		case list && slices.Contains(b.fn.Params, v):
		case list && r == asView:
			args[i] = fmt.Sprintf("%s(%s.begin(), %s.end())", b.owned(v.Type), name, name)
		case r == asView:
			args[i] = b.owned(v.Type) + "(" + name + ")"
		case r == asPointer:
			args[i] = "*" + name
		case r == byValue && !borrows:
			b.include("utility")
			args[i] = "std::move(" + name + ")"
		}
	}
	b.line("return %s(%s);", b.funcs[b.forward], strings.Join(args, ", "))
}

// yieldItem gives one item.
func (b *body) yieldItem(value ir.Expr) {
	elem := *b.fn.Result.Elem
	item := b.element(elem, value)
	// GCC 13 crashes on initializer lists inside co_yield.
	if listed(value) {
		name := b.names.Unique("item")
		b.line("%s %s = %s;", b.owned(elem), name, item)
		b.include("utility")
		item = "std::move(" + name + ")"
	}
	b.line("co_yield %s;", item)
}

// listed reports whether e prints a non-empty initializer list.
func listed(e ir.Expr) bool {
	found := false
	ir.Walk([]ir.Stmt{&ir.Return{Value: e}}, func(ir.Stmt) {}, func(x ir.Expr) {
		switch x := x.(type) {
		case *ir.ListValue:
			found = found || len(x.Items) > 0
		case *ir.MapValue:
			found = found || len(x.Keys) > 0
		}
	})
	return found
}

// yieldAll gives the items of a called stream.
func (b *body) yieldAll(s *ir.YieldAll) {
	// The callee's spans must outlive the loop.
	for _, a := range s.Value.Args {
		if k := a.Type().Kind; k != ir.List && k != ir.Bytes || b.lasting(a) {
			continue
		}
		t, value := "", ""
		if boolList(a.Type()) {
			t = b.helper("boolArray")
			value = t + "(" + b.copied(a) + ")"
		} else {
			t, value = b.owned(a.Type()), b.copied(a)
		}
		name := b.names.Unique("argument")
		b.line("const %s %s = %s;", t, name, value)
		b.hoisted[a] = name
	}
	call := b.expr(s.Value)
	b.names.Push()
	item := b.names.Unique("item")
	b.names.Pop()
	b.open("for (const auto& %s : %s)", item, call)
	b.line("co_yield %s;", item)
	b.close()
}

// lasting reports whether a span of e outlives the statement.
func (b *body) lasting(e ir.Expr) bool {
	if boolList(e.Type()) {
		return b.isViewVar(e)
	}
	switch e := e.(type) {
	case *ir.Ref:
		return true
	case *ir.Select:
		for x := e.X; ; {
			switch v := x.(type) {
			case *ir.Ref:
				return true
			case *ir.Select:
				x = v.X
			default:
				return false
			}
		}
	}
	return false
}

// element prints a value that a container or stream of elem can take.
func (b *body) element(elem ir.Type, value ir.Expr) string {
	if c, ok := value.(*ir.Clone); ok {
		value = c.X
	}
	if b.isViewVar(value) {
		x := b.expr(value)
		switch elem.Kind {
		case ir.String:
			return b.owned(elem) + "(" + x + ")"
		case ir.Bytes, ir.List:
			return fmt.Sprintf("%s(%s.begin(), %s.end())", b.owned(elem), x, x)
		}
	}
	return b.copied(value)
}

const streamType = `
#ifndef %[1]s
#define %[1]s
// A sequence computed as it is read, once.
template <typename T>
class %[2]s {
 public:
  struct promise_type {
    std::optional<T> value;
    std::exception_ptr error;

    %[2]s get_return_object() {
      return %[2]s(std::coroutine_handle<promise_type>::from_promise(*this));
    }
    std::suspend_always initial_suspend() noexcept { return {}; }
    std::suspend_always final_suspend() noexcept { return {}; }
    std::suspend_always yield_value(T item) {
      value = std::move(item);
      return {};
    }
    void return_void() noexcept {}
    void unhandled_exception() noexcept { error = std::current_exception(); }
  };

  class iterator {
   public:
    using iterator_concept = std::input_iterator_tag;
    using value_type = T;
    using difference_type = std::ptrdiff_t;

    explicit iterator(std::coroutine_handle<promise_type> handle)
        : handle_(handle) {}
    const T& operator*() const { return *handle_.promise().value; }
    iterator& operator++() {
      Advance(handle_);
      return *this;
    }
    void operator++(int) { ++*this; }
    friend bool operator==(const iterator& it, std::default_sentinel_t) {
      return !it.handle_ || it.handle_.done();
    }

   private:
    std::coroutine_handle<promise_type> handle_;
  };

  %[2]s(%[2]s&& other) noexcept
      : handle_(std::exchange(other.handle_, {})) {}
  %[2]s& operator=(%[2]s&& other) noexcept {
    std::swap(handle_, other.handle_);
    return *this;
  }
  ~%[2]s() {
    if (handle_) {
      handle_.destroy();
    }
  }

  // Computes the first item, so it may throw.
  iterator begin() {
    Advance(handle_);
    return iterator(handle_);
  }
  std::default_sentinel_t end() const noexcept { return {}; }

 private:
  explicit %[2]s(std::coroutine_handle<promise_type> handle)
      : handle_(handle) {}

  static void Advance(std::coroutine_handle<promise_type> handle) {
    if (!handle || handle.done()) {
      return;
    }
    handle.resume();
    if (handle.promise().error) {
      std::rethrow_exception(std::exchange(handle.promise().error, nullptr));
    }
  }

  std::coroutine_handle<promise_type> handle_;
};
#endif  // %[1]s
`

// streamSource defines the stream type once for each namespace.
func (g *generator) streamSource() string {
	g.include("coroutine", "cstddef", "exception", "iterator", "optional", "utility")
	guard := "POLYMORPH_STREAM_" + strings.ToUpper(strings.Join(namespaces(g.file.Package), "_")) + "_"
	return fmt.Sprintf(streamType, strings.ReplaceAll(guard, "__", "_"), g.renamed["Stream"])
}
