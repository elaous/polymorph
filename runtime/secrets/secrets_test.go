package secrets_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/elaous/polymorph/runtime/secrets"
)

type handle struct{ provider, service, region, kms string }

func (h handle) Location() (string, string, string, string) {
	return h.provider, h.service, h.region, h.kms
}

func open(t *testing.T) *secrets.Store {
	t.Helper()
	secrets.ResetMemory()
	store, err := secrets.Open(context.Background(), secrets.MemoryOpener("aws"), handle{provider: "aws"})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestParsePath(t *testing.T) {
	good := map[string][2]any{
		"/app":         {"/app", false},
		"/app/prod":    {"/app/prod", false},
		"/app/prod/":   {"/app/prod", false},
		"/app/prod/*":  {"/app/prod", true},
		"/a.b/c_d-e/*": {"/a.b/c_d-e", true},
	}
	for in, want := range good {
		prefix, all, err := secrets.ParsePath(in)
		if err != nil || prefix != want[0] || all != want[1] {
			t.Errorf("ParsePath(%q) = %q, %v, %v", in, prefix, all, err)
		}
	}
	for _, in := range []string{"", "/", "app", "/app//x", "/app/..", "/app/a b", "/app/a*", "/" + strings.Repeat("a/", 15)} {
		if _, _, err := secrets.ParsePath(in); err == nil {
			t.Errorf("ParsePath(%q) accepted", in)
		}
	}
}

func TestCheckName(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "a/b", "a b", "é"} {
		if secrets.CheckName(bad) == nil {
			t.Errorf("CheckName(%q) accepted", bad)
		}
	}
	if err := secrets.CheckName("DATABASE_URL.v-2"); err != nil {
		t.Error(err)
	}
}

func TestReadingAndWritingSecrets(t *testing.T) {
	ctx := context.Background()
	p, _ := open(t).Path("/app/prod")
	if _, err := p.Get(ctx, "MISSING_ONE"); !errors.Is(err, secrets.ErrNotFound) || !strings.Contains(err.Error(), "/app/prod/MISSING_ONE") {
		t.Fatalf("got %v", err)
	}
	for name, value := range map[string]string{"B": "2", "A": "1"} {
		if err := p.Put(ctx, name, value); err != nil {
			t.Fatal(err)
		}
	}
	if value, err := p.Get(ctx, "A"); err != nil || value != "1" {
		t.Fatalf("%q %v", value, err)
	}
}

func TestListAndNamesAreDirectChildrenRelativeToThePath(t *testing.T) {
	ctx := context.Background()
	store := open(t)
	p, _ := store.Path("/app/prod")
	nested, _ := store.Path("/app/prod/deep")
	sibling, _ := store.Path("/app/production")
	_ = p.Put(ctx, "B", "2")
	_ = p.Put(ctx, "A", "1")
	_ = nested.Put(ctx, "C", "3")
	_ = sibling.Put(ctx, "D", "4")
	names, _ := p.Names(ctx)
	if !reflect.DeepEqual(names, []string{"A", "B"}) {
		t.Fatalf("names %v", names)
	}
	values, _ := p.List(ctx)
	if !reflect.DeepEqual(values, map[string]string{"A": "1", "B": "2"}) {
		t.Fatalf("list %v", values)
	}
}

func TestTheEnvironmentComesFirstUnlessAnotherSecretFilledIt(t *testing.T) {
	ctx := context.Background()
	p, _ := open(t).Path("/app/prod")
	_ = p.Put(ctx, "TOKEN_X", "from-store")
	t.Setenv("TOKEN_X", "from-env")
	if value, _ := p.Get(ctx, "TOKEN_X"); value != "from-env" {
		t.Fatalf("got %q", value)
	}
	secrets.MarkHydrated("TOKEN_X", "/app/other/TOKEN_X")
	if value, _ := p.Get(ctx, "TOKEN_X"); value != "from-store" {
		t.Fatalf("a variable another secret filled was used: %q", value)
	}
	secrets.MarkHydrated("TOKEN_X", "/app/prod/TOKEN_X")
	if value, _ := p.Get(ctx, "TOKEN_X"); value != "from-env" {
		t.Fatalf("got %q", value)
	}
}

func TestEnvReadsNamedSecretsAndListsEveryMissingOne(t *testing.T) {
	ctx := context.Background()
	p, _ := open(t).Path("/app/prod")
	_ = p.Put(ctx, "DB", "postgres://")
	got, err := p.Env(ctx, map[string]string{"DATABASE_URL": "DB"})
	if err != nil || got["DATABASE_URL"] != "postgres://" {
		t.Fatalf("%v %v", got, err)
	}
	_, err = p.Env(ctx, map[string]string{"A_ENV": "NOPE_B", "B_ENV": "NOPE_A", "C_ENV": "DB"})
	if !errors.Is(err, secrets.ErrNotFound) || !strings.Contains(err.Error(), "/app/prod/NOPE_A, /app/prod/NOPE_B") {
		t.Fatalf("got %v", err)
	}
	if _, err := p.Env(ctx, map[string]string{"1BAD": "DB"}); err == nil {
		t.Fatal("a bad variable name was accepted")
	}
}

func TestOpenDefaultsAndRefusals(t *testing.T) {
	ctx := context.Background()
	if _, err := secrets.Open(ctx, secrets.MemoryOpener("gcp"), handle{provider: "aws"}); err == nil || !strings.Contains(err.Error(), "is on aws, but the opener is for gcp") {
		t.Fatalf("got %v", err)
	}
	if _, err := secrets.Open(ctx, nil, handle{provider: "aws"}); err == nil {
		t.Fatal("no opener was accepted")
	}
	t.Setenv("CLOUDGEAR_SECRETS_DRIVER", "memory")
	if _, err := secrets.Open(ctx, nil, handle{provider: "aws"}); err != nil {
		t.Fatal(err)
	}
}
