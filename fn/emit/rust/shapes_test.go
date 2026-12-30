package rust

import "testing"

// TestLayoutOfHardShapes holds sources that rustfmt once rewrote.
func TestLayoutOfHardShapes(t *testing.T) {
	t.Parallel()
	for name, source := range map[string]string{
		"requirement without a message": `package d.v1
function f(requested_quantity_of_items: int64, available_quantity_in_stock: int64) -> int64 {
  require requested_quantity_of_items <= available_quantity_in_stock && requested_quantity_of_items > 0
  requested_quantity_of_items
}
`,
		"long message": `package m.v1
function f(x: int64) -> int64 {
  require x > 0, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
  x
}
`,
		"long constant": `package c.v1
const KXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX = "qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
function f(a: int64) -> int64 {
  require a > 0, "m"
  a
}
`,
		"lone element of a broken chain": `package v.v1
function f(value_with_a_long_name: string) -> list<string> {
  [value_with_a_long_name.replace("{", "baaaaabb") + "y"]
}
`,
		"lone element below its bracket": `package f.v1
struct S {
  num: int64
  text: string
  items: list<int64>
}
function f_gbdhchhehg0() -> float64 {
  2.0
}
function f_e1(p_cdhhhdgdcd1: float64, p_eaabbfgfhe2: list<string>) -> list<string> {
  (p_eaabbfgfhe2 + p_eaabbfgfhe2)
}
function f_bfbhdgheabhadbd2(p1: int32) -> list<string> {
  require (((false && false) && 'a aaa b  aab' in {'b  bb0': 2}) || true), 'ééé'
  [(['éééééééééé', '', 'aaaaaaaaaaa', 'éééééé', 'aa', 'abaaaa b'][1000000].replace('{', 'baaaaabb') + ['a b  ab babbb aba ab ababbbb a'][1000000])]
}
function h_hddaaggdecgbcce(q_hghgcfeaggddbehceeeaffbehbcdfdghdfagghcafcbef1: set<int64>, q_gccabhhfce2: uint64, q_eeagff3: list<string>, q_bchdefaffgbbggbcecaeeegahbdhhacgedhbacbdgdhfe4: list<int64>, q5: string, q_dggdbehddcdhfgfdefbddcddhbehba6: int64) -> (r_eacx: S, sy: int64, t_hbgcbhfgedccdefz: string) {
  (r_eacx: (false ? S{num: 1, text: 'a', items: [5148, 216189278, 534255244, 100371, 7474808, 770, 0]} : S{num: 2, text: 'éééééééé', items: [377]}), sy: 1, t_hbgcbhfgedccdefz: "a")
}
function c_bggbgbcddgeaedf(a_fabggfaeghbdhbcgbgdbbe1: int64, a_bbf2: string, a_cacbfcaaecbbbfhebbacdbafaceafe3: bool, a4: list<int64>, a_fdaaafaeaadhagffcacfaegbedhghh5: list<string>, a_bcgechfaheddefghgabbghdgdeccgbaaccbabdfecehha6: S, a_ahcbbefbbbhghaahabfhghfcgcgdge7: map<string, int64>, a_abbefhbdahaeecdbabhhabebdbccfh8: bytes, a_gbeebcffffgbcefhfbbhbh9: float64, a_agc10: set<int64>, a11: int32, a_h12: uint64) -> (r_eacx: S, sy: int64, t_hbgcbhfgedccdefz: string) {
  let (r_eacx, sy) = h_hddaaggdecgbcce((a_cacbfcaaecbbbfhebbacdbafaceafe3 ? cel.bind(b_g13, a_bbf2, a_agc10) : cel.bind(b_gdbachcbdefagaagacadfbcddcedad14, a_fabggfaeghbdhbcgbgdbbe1, a_agc10)), a_h12, cel.bind(b_dgcaghababaffcecgfhhdh15, (a_cacbfcaaecbbbfhebbacdbafaceafe3 ? a_bcgechfaheddefghgabbghdgdeccgbaaccbabdfecehha6 : a_bcgechfaheddefghgabbghdgdeccgbaaccbabdfecehha6).text, (a_fdaaafaeaadhagffcacfaegbedhghh5.exists(x_dcc16, a_cacbfcaaecbbbfhebbacdbafaceafe3) ? cel.bind(b_dcbgbabgggcabch17, a_fabggfaeghbdhbcgbgdbbe1, a_fdaaafaeaadhagffcacfaegbedhghh5) : a_fdaaafaeaadhagffcacfaegbedhghh5)), reduce((a_cacbfcaaecbbbfhebbacdbafaceafe3 ? a4 : [871840, 502172873, 43438569, 732080, 75, 52987991, 3435, 82083329, 280, 20649, 9955]), x_a18, acc19, list(a_agc10), (a_cacbfcaaecbbbfhebbacdbafaceafe3 ? [2514626, 10, 17258771] : acc19)), a_bbf2, a_fabggfaeghbdhbcgbgdbbe1)
  (r_eacx: r_eacx, sy: sy, t_hbgcbhfgedccdefz: "b")
}
`,
		"wide characters": `package w.v1
function f() -> list<string> {
  ["⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡⚡", "b"]
}
`,
		"emoji sequences": `package e.v1
function f() -> list<string> {
  ["👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧", "b"]
}
`,
		"broken condition after =": `package v.v1
function g(x: string) -> stream<string> {
  [x]
}
function f(vvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvv: string) -> stream<string> {
  "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" == vvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvv ? g(vvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvvv) : ["b"]
}
`,
		"condition at the margin": `package v.v1
function g(x: string) -> stream<string> { [x] }
function f(v: string) -> stream<string> { "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" == v ? g(v) : ["b"] }
`,
		"long string later in a condition": `package v.v1
function g(x: string) -> stream<string> { [x] }
function f(v: string) -> stream<string> { v < "a" && v != "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" ? g(v) : ["b"] }
`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, module := range emitted(t, source) {
				passRustfmt(t, module)
			}
		})
	}
}
