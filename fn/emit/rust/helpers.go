package rust

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

func helperOf(e ir.Expr) string {
	if c, ok := e.(*ir.Call); ok && c.Func == ir.Matches {
		return "matches_pattern"
	}
	if ir.Failure(e) == ir.NoFailure {
		return ""
	}
	switch e := e.(type) {
	case *ir.CheckedAt:
		return "item_at"
	case *ir.Count:
		return "range_len"
	case *ir.Binary:
		kind := typeName(e.X.Type().Kind)
		switch {
		case e.X.Type().Kind.Signed() && e.Op == ir.Div:
			return "div_" + kind
		case e.X.Type().Kind.Signed() && e.Op == ir.Rem:
			return "rem_" + kind
		}
	case *ir.Call:
		switch e.Func {
		case ir.Least:
			return "checked_min"
		case ir.Greatest:
			return "checked_max"
		}
	case *ir.Convert:
		if e.To != ir.String && e.X.Type().Kind.Float() {
			return "to_" + typeName(e.To)
		}
	}
	return ""
}

var fixedHelpers = map[string]string{
	"started": `fn started<T, I: Iterator<Item = Result<T, Error>>>(
    start: impl FnOnce() -> Result<I, Error>,
) -> impl Iterator<Item = Result<T, Error>> {
    let mut start = Some(start);
    let mut items = None;
    std::iter::from_fn(move || {
        if let Some(start) = start.take() {
            match start() {
                Ok(found) => items = Some(found),
                Err(error) => return Some(Err(error)),
            }
        }
        items.as_mut()?.next()
    })
}`,
	"until_error": `/// Ends the items after the first failure.
fn until_error<T>(
    mut items: impl Iterator<Item = Result<T, Error>>,
) -> impl Iterator<Item = Result<T, Error>> {
    let mut failed = false;
    std::iter::from_fn(move || {
        if failed {
            return None;
        }
        let item = items.next()?;
        failed = item.is_err();
        Some(item)
    })
}`,
	"item_at": `fn item_at<T>(items: &[T], index: i64) -> Result<&T, Error> {
    usize::try_from(index)
        .ok()
        .and_then(|i| items.get(i))
        .ok_or(Error::IndexOutOfRange)
}`,
	"range_len": `fn range_len(n: i64) -> Result<usize, Error> {
    match i32::try_from(n) {
        Ok(n) if n >= 0 => Ok(n as usize),
        _ => Err(Error::RangeOutOfBounds),
    }
}`,
	"matches_pattern": patternHelper,
	"checked_min":     extremeHelper("checked_min", "Less"),
	"checked_max":     extremeHelper("checked_max", "Greater"),
}

// A NaN operand has no ordering; ties keep the first.
func extremeHelper(name, wins string) string {
	return fmt.Sprintf(`fn %s<T: PartialOrd>(a: T, b: T) -> Result<T, Error> {
    match b.partial_cmp(&a) {
        None => Err(Error::NaNComparison),
        Some(std::cmp::Ordering::%s) => Ok(b),
        Some(_) => Ok(a),
    }
}`, name, wins)
}

func divisionHelper(name, kind, method, zero string) string {
	return fmt.Sprintf(`fn %s(a: %s, b: %s) -> Result<%s, Error> {
    if b == 0 {
        return Err(Error::%s);
    }
    a.%s(b).ok_or(Error::Overflow)
}`, name, kind, kind, kind, zero, method)
}

// NaN is in no range, so it fails.
func truncationHelper(to ir.Kind) string {
	bits := to.Bits()
	if to.Signed() {
		bits--
	}
	bounds := map[int]string{
		7: "128.0", 8: "256.0", 15: "32_768.0", 16: "65_536.0", 31: "2_147_483_648.0", 32: "4_294_967_296.0",
	}
	high := bounds[bits]
	setup := ""
	if high == "" {
		high = "limit"
		setup = fmt.Sprintf("    let limit = 2.0_f64.powi(%d);\n", bits)
	}
	low := "0.0"
	if to.Signed() {
		low = "-" + high
	}
	kind := typeName(to)
	return fmt.Sprintf(`fn to_%s(v: f64) -> Result<%s, Error> {
%s    let t = v.trunc();
    if !(%s..%s).contains(&t) {
        return Err(Error::ConversionOutOfRange);
    }
    Ok(t as %s)
}`, kind, kind, setup, low, high, kind)
}

func allHelpers() map[string]string {
	all := map[string]string{}
	for name, source := range fixedHelpers {
		all[name] = source
	}
	for k := ir.Int8; k <= ir.Uint64; k++ {
		kind := typeName(k)
		all["to_"+kind] = truncationHelper(k)
		if k.Signed() {
			all["div_"+kind] = divisionHelper("div_"+kind, kind, "checked_div", "DivisionByZero")
			all["rem_"+kind] = divisionHelper("rem_"+kind, kind, "checked_rem", "ModulusByZero")
		}
	}
	return all
}

var helperSources = allHelpers()

func helperNames() []string {
	var names []string
	for name := range helperSources {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (g *generator) helperSource() string {
	var out strings.Builder
	for _, name := range helperNames() {
		if g.helpers[name] {
			out.WriteString("\n" + helperSources[name] + "\n")
		}
	}
	return out.String()
}
