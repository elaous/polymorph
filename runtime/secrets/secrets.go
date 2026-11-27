// Package secrets reads and writes the secrets of a polymorph setup.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// ErrNotFound is returned by Get for a secret that does not exist; errors.Is finds it behind the longer messages.
var ErrNotFound = errors.New("secrets: not found")

// notFound carries the message of the TypeScript library and matches ErrNotFound.
type notFound struct{ message string }

func (e *notFound) Error() string        { return e.message }
func (e *notFound) Is(target error) bool { return target == ErrNotFound }

// DefaultService is the service of a store that does not name one.
const DefaultService = "ssm"

// Handle is what a generated SecretStore offers.
type Handle interface {
	Location() (provider, service, region, kmsKey string)
}

// Driver reads and writes secrets by their full names, such as /app/DATABASE_URL.
type Driver interface {
	// Get returns ErrNotFound for a missing secret.
	Get(ctx context.Context, name string) (string, error)
	// GetMany returns the secrets that exist; a missing name is left out.
	GetMany(ctx context.Context, names []string) (map[string]string, error)
	// List returns the secrets directly under prefix.
	List(ctx context.Context, prefix string) (map[string]string, error)
	// Names returns the names directly under prefix, sorted.
	Names(ctx context.Context, prefix string) ([]string, error)
	Put(ctx context.Context, name, value string) error
}

// Opener makes the Driver for a service of one provider.
type Opener interface {
	Provider() string
	OpenStore(ctx context.Context, service, region, kmsKey string) (Driver, error)
}

// Store is a secret store.
type Store struct {
	driver Driver
}

// Open opens the store. CLOUDGEAR_SECRETS_DRIVER=memory swaps in the in-memory driver, whatever the opener.
func Open(ctx context.Context, opener Opener, h Handle) (*Store, error) {
	if h == nil {
		return nil, errors.New("secrets: no store given")
	}
	provider, service, region, kmsKey := h.Location()
	if service == "" {
		service = DefaultService
	}
	if provider != "aws" {
		return nil, fmt.Errorf(`secrets: provider "%s" is not supported yet (supported: aws)`, provider)
	}
	if os.Getenv("CLOUDGEAR_SECRETS_DRIVER") == "memory" {
		return &Store{driver: NewMemory()}, nil
	}
	if opener == nil {
		return nil, errors.New("secrets: no opener given")
	}
	if opener.Provider() != provider {
		return nil, fmt.Errorf("secrets: the store is on %s, but the opener is for %s", provider, opener.Provider())
	}
	driver, err := opener.OpenStore(ctx, service, region, kmsKey)
	if err != nil {
		return nil, err
	}
	return &Store{driver: driver}, nil
}

// New builds a Store over a driver, for tests and for providers without an Opener.
func New(driver Driver) *Store { return &Store{driver: driver} }

var (
	pathSegment = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	dots        = regexp.MustCompile(`^\.+$`)
	envName     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

const maxDepth = 15

// ParsePath splits "/app/prefix" or "/app/prefix/*" into its prefix and whether it ends in the wildcard.
func ParsePath(path string) (prefix string, all bool, err error) {
	all = strings.HasSuffix(path, "/*")
	trimmed := path
	if all {
		trimmed = path[:len(path)-2]
	}
	prefix = strings.TrimRight(trimmed, "/")
	segments := strings.Split(prefix, "/")
	if len(segments) > 0 {
		segments = segments[1:]
	}
	bad := !strings.HasPrefix(prefix, "/") || len(segments) == 0 || len(segments) > maxDepth-1
	for _, segment := range segments {
		if !pathSegment.MatchString(segment) || dots.MatchString(segment) {
			bad = true
		}
	}
	if bad {
		return "", false, fmt.Errorf(`secrets: invalid path %q: expected "/segment/segment" using letters, digits, "_", "." and "-"`, path)
	}
	return prefix, all, nil
}

// CheckName reports whether name is a usable secret name.
func CheckName(name string) error {
	if !pathSegment.MatchString(name) || dots.MatchString(name) {
		return fmt.Errorf(`secrets: invalid name %q: use letters, digits, "_", "." and "-"`, name)
	}
	return nil
}

// Path is a store path such as /app/prod.
type Path struct {
	store  *Store
	prefix string
	all    bool
}

// Path binds the store to a path; "/app/prod/*" says every secret under it is meant.
func (s *Store) Path(path string) (*Path, error) {
	prefix, all, err := ParsePath(path)
	if err != nil {
		return nil, err
	}
	return &Path{store: s, prefix: prefix, all: all}, nil
}

// Prefix is the path without a trailing slash or wildcard.
func (p *Path) Prefix() string { return p.prefix }

// All reports whether the path ended in "/*".
func (p *Path) All() bool { return p.all }

var (
	hydratedMu sync.Mutex
	hydrated   = map[string]string{}
)

// MarkHydrated records that the environment variable env holds the secret fullName, as a runtime that
// loads secrets into the environment does; Get then prefers the variable only for that secret.
func MarkHydrated(env, fullName string) {
	hydratedMu.Lock()
	defer hydratedMu.Unlock()
	hydrated[env] = fullName
}

// Get reads a secret: the environment variable of that name first, then the store.
func (p *Path) Get(ctx context.Context, name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	full := p.prefix + "/" + name
	if local, ok := os.LookupEnv(name); ok {
		hydratedMu.Lock()
		from, tracked := hydrated[name]
		hydratedMu.Unlock()
		if !tracked || from == full {
			return local, nil
		}
	}
	value, err := p.store.driver.Get(ctx, full)
	if errors.Is(err, ErrNotFound) {
		return "", &notFound{fmt.Sprintf("Secret %s was not found; set it with `cloudgear secrets set`", full)}
	}
	return value, err
}

// Put writes a secret.
func (p *Path) Put(ctx context.Context, name, value string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	return p.store.driver.Put(ctx, p.prefix+"/"+name, value)
}

// List returns the secrets directly under the path, by name relative to it.
func (p *Path) List(ctx context.Context) (map[string]string, error) {
	found, err := p.store.driver.List(ctx, p.prefix)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(found))
	for name, value := range found {
		out[strings.TrimPrefix(name, p.prefix+"/")] = value
	}
	return out, nil
}

// Names returns the names directly under the path, relative to it and sorted.
func (p *Path) Names(ctx context.Context) ([]string, error) {
	names, err := p.store.driver.Names(ctx, p.prefix)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = strings.TrimPrefix(name, p.prefix+"/")
	}
	return out, nil
}

// Env reads the named secrets into a map keyed by environment variable name.
// names maps each variable to the secret it takes; a missing secret is an error that lists every one.
func (p *Path) Env(ctx context.Context, names map[string]string) (map[string]string, error) {
	var full []string
	seen := map[string]bool{}
	for env, name := range names {
		if !envName.MatchString(env) {
			return nil, fmt.Errorf("secrets: invalid environment variable name %q", env)
		}
		if err := CheckName(name); err != nil {
			return nil, err
		}
		if !seen[name] {
			seen[name] = true
			full = append(full, p.prefix+"/"+name)
		}
	}
	found, err := p.store.driver.GetMany(ctx, full)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(names))
	var missing []string
	for env, name := range names {
		value, ok := found[p.prefix+"/"+name]
		if !ok {
			missing = append(missing, p.prefix+"/"+name)
			continue
		}
		out[env] = value
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, &notFound{fmt.Sprintf("Secrets not found: %s; set them with `cloudgear secrets set`", strings.Join(dedupe(missing), ", "))}
	}
	return out, nil
}

func dedupe(sorted []string) []string {
	var out []string
	for i, name := range sorted {
		if i == 0 || name != sorted[i-1] {
			out = append(out, name)
		}
	}
	return out
}
