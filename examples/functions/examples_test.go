package examples

import (
	"hash/adler32"
	"io"
	"io/fs"
	"iter"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elaous/polymorph/examples/functions/billing/go/billingv1"
	"github.com/elaous/polymorph/examples/functions/checksum/go/checksumv1"
	"github.com/elaous/polymorph/examples/functions/inventory/go/inventoryv1"
	"github.com/elaous/polymorph/examples/functions/itinerary/go/itineraryv1"
	"github.com/elaous/polymorph/examples/functions/payments/go/paymentsv1"
	"github.com/elaous/polymorph/examples/functions/permissions/go/permissionsv1"
	"github.com/elaous/polymorph/examples/functions/shipping/go/shippingv1"
)

var languages = []string{"go", "python", "typescript", "rust", "cpp", "csharp"}

func TestGeneratedCodeIsCurrent(t *testing.T) {
	sources, err := filepath.Glob("*/*.poly")
	if err != nil || len(sources) == 0 {
		t.Fatal("no examples", err)
	}
	for _, source := range sources {
		t.Run(filepath.Base(source), func(t *testing.T) {
			dir, out := filepath.Dir(source), t.TempDir()
			cmd := exec.Command("go", "run", "../../cmd/polymorph", "compile",
				"--lang", "go,python,typescript,rust,cpp,csharp", "--out", out, source)
			cmd.Stdout, cmd.Stderr = io.Discard, os.Stderr
			if err := cmd.Run(); err != nil {
				t.Fatal(err)
			}
			for _, language := range languages {
				want := read(t, filepath.Join(out, language))
				got := read(t, filepath.Join(dir, language))
				for name, source := range want {
					if got[name] != source {
						t.Errorf("%s/%s/%s is stale; run regenerate.sh", dir, language, name)
					}
				}
				for name := range got {
					if _, ok := want[name]; !ok {
						t.Errorf("%s/%s/%s is not generated", dir, language, name)
					}
				}
			}
		})
	}
}

// read returns the files below dir, except Python caches.
func read(t *testing.T, dir string) map[string]string {
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "__pycache__" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		files[filepath.ToSlash(name)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestAdler32MatchesTheStandardLibrary(t *testing.T) {
	long := make([]byte, 100_000)
	for i := range long {
		long[i] = byte(255 - i%7)
	}
	for _, data := range [][]byte{nil, []byte("a"), []byte("Wikipedia"), long} {
		got, err := checksumv1.Adler32(data)
		if err != nil || got != adler32.Checksum(data) {
			t.Errorf("%d bytes: got %d, %v; want %d", len(data), got, err, adler32.Checksum(data))
		}
	}
}

func TestShippingFee(t *testing.T) {
	for _, c := range []struct{ order, grams, want int64 }{
		{1000, 1, 610},
		{1000, 1000, 610},
		{1000, 1001, 730},
		{shippingv1.FreeFromCents, 1001, 0},
	} {
		got, err := shippingv1.ShippingFee(c.order, c.grams)
		if err != nil || got != c.want {
			t.Errorf("ShippingFee(%d, %d) = %d, %v; want %d", c.order, c.grams, got, err, c.want)
		}
	}
	for _, grams := range []int64{0, shippingv1.MaxParcelGrams + 1} {
		if _, err := shippingv1.ShippingFee(1000, grams); err == nil {
			t.Errorf("%d grams: no error", grams)
		}
	}
}

func TestItinerary(t *testing.T) {
	got := itineraryv1.RoundTrip("home", []string{"museum", "park"})
	if want := []string{"home", "museum", "park", "home"}; !slices.Equal(got, want) {
		t.Errorf("RoundTrip = %q; want %q", got, want)
	}
	got = itineraryv1.DayPlan([]string{"museum"}, "cafe", []string{"park"})
	if want := []string{"museum", "cafe", "park"}; !slices.Equal(got, want) {
		t.Errorf("DayPlan = %q; want %q", got, want)
	}
}

func TestBilling(t *testing.T) {
	net, tax, err := billingv1.SplitTax(1190, 19)
	if err != nil || net != 1000 || tax != 190 {
		t.Errorf("SplitTax = %d, %d, %v; want 1000, 190", net, tax, err)
	}
	if got, err := billingv1.SharePerGuest(1000, 10, 3); err != nil || got != 367 {
		t.Errorf("SharePerGuest = %d, %v; want 367", got, err)
	}
	if got, err := billingv1.TipBeforeTax(1190, 19, 10); err != nil || got != 1290 {
		t.Errorf("TipBeforeTax = %d, %v; want 1290", got, err)
	}
	if _, err := billingv1.SharePerGuest(1000, 10, 0); err == nil {
		t.Error("no guests: no error")
	}
}

// collect reads a stream that is expected to succeed.
func collect(t *testing.T, items iter.Seq2[int64, error], err error) []int64 {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for item, err := range items {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, item)
	}
	return got
}

func TestPayments(t *testing.T) {
	items, err := paymentsv1.Installments(250, 100)
	if got, want := collect(t, items, err), []int64{100, 100, 50}; !slices.Equal(got, want) {
		t.Errorf("Installments = %d; want %d", got, want)
	}
	items, err = paymentsv1.PaymentPlan(500, 300, 100)
	if got, want := collect(t, items, err), []int64{300, 100, 100}; !slices.Equal(got, want) {
		t.Errorf("PaymentPlan = %d; want %d", got, want)
	}
	if _, err := paymentsv1.PaymentPlan(100, 200, 50); err == nil {
		t.Error("a deposit above the price: no error")
	}
}

func TestInventory(t *testing.T) {
	stock := map[string]int64{"apple": 5, "pear": 1}
	order := map[string]int64{"pear": 2, "apple": 5, "fig": 1}
	if got, want := inventoryv1.Shortages(stock, order), []string{"fig", "pear"}; !slices.Equal(got, want) {
		t.Errorf("Shortages = %q; want %q", got, want)
	}
	prices := map[string]int64{"apple": 30, "pear": 40, "fig": 50}
	if got, err := inventoryv1.OrderValue(order, prices); err != nil || got != 280 {
		t.Errorf("OrderValue = %d, %v; want 280", got, err)
	}
	if _, err := inventoryv1.OrderValue(order, stock); err == nil {
		t.Error("a product without a price: no error")
	}
	got, err := inventoryv1.StockReport(stock)
	if want := map[string]int64{"products": 2, "units": 6}; err != nil || !maps.Equal(got, want) {
		t.Errorf("StockReport = %v, %v; want %v", got, err, want)
	}
}

func TestPermissions(t *testing.T) {
	granted := permissionsv1.MergeScopes([]string{"read", "list"}, []string{"read", "write"})
	if want := map[string]struct{}{"list": {}, "read": {}, "write": {}}; !maps.Equal(granted, want) {
		t.Errorf("MergeScopes = %v; want %v", granted, want)
	}
	needed := map[string]struct{}{"write": {}, "delete": {}, "admin": {}}
	if permissionsv1.IsAllowed(granted, needed) || !permissionsv1.IsAllowed(granted, nil) {
		t.Error("IsAllowed is wrong")
	}
	got := permissionsv1.MissingScopes(granted, needed)
	if want := []string{"admin", "delete"}; !slices.Equal(got, want) {
		t.Errorf("MissingScopes = %q; want %q", got, want)
	}
}
