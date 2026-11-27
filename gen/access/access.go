// Package access checks the access lists of function routes, which the schema cannot express.
package access

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/elaous/polymorph/eval"
)

// Check reports the first access list that breaks a rule. A generator that cannot express access
// passes supported=false and refuses any route that declares some.
func Check(result *eval.Result, supported bool) error {
	for _, res := range result.Resources {
		if res.Kind != "function_router" {
			continue
		}
		routes, _ := res.Fields.Values["routes"].([]any)
		for i, r := range routes {
			route, ok := r.(*eval.Map)
			if !ok {
				continue
			}
			list, _ := route.Values["access"].([]any)
			if len(list) == 0 {
				continue
			}
			where := fmt.Sprintf("function_router %s routes[%d]", res.Name, i)
			if !supported {
				return fmt.Errorf("%s: access is not supported by this generator; TypeScript handlers get their permissions from the calls the analyzer reads", where)
			}
			for j, a := range list {
				entry, ok := a.(*eval.Map)
				if !ok {
					continue
				}
				if err := checkEntry(entry); err != nil {
					return fmt.Errorf("%s access[%d]: %w", where, j, err)
				}
			}
		}
	}
	return nil
}

func checkEntry(entry *eval.Map) error {
	intents, _ := entry.Values["intents"].([]any)
	if len(intents) == 0 {
		return fmt.Errorf("give at least one intent")
	}
	seen := map[string]bool{}
	for _, v := range intents {
		name, _ := v.(string)
		if seen[name] {
			return fmt.Errorf("intent %q is listed twice", name)
		}
		seen[name] = true
	}
	path, hasPath := entry.Values["path"]
	if !hasPath {
		return nil
	}
	literal, ok := path.(string)
	if !ok {
		return fmt.Errorf("path must be a literal string")
	}
	want, err := normalize(literal)
	if err != nil {
		return err
	}
	store, _ := entry.Values["store"].(*eval.Resource)
	if store == nil {
		return nil
	}
	own := ""
	if raw, set := store.Fields.Values["path"]; set {
		text, ok := raw.(string)
		if !ok {
			return fmt.Errorf("the path of store %s must be a literal string to check access against it", store.Name)
		}
		if own, err = normalize(text); err != nil {
			return fmt.Errorf("store %s: %w", store.Name, err)
		}
	}
	if !strings.HasPrefix(want, own) {
		return fmt.Errorf("path %q is not inside the path %q of store %s; access narrows a store's path, it cannot widen it", literal, own, store.Name)
	}
	return nil
}

var wildcards = regexp.MustCompile(`[*?$]`)

// normalize applies the rules of cloudgear's normalizeBlobPath: a trailing slash, no empty, "." or ".." segment, none of *?$.
func normalize(path string) (string, error) {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return "", nil
	}
	for _, segment := range strings.Split(trimmed, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf(`invalid path %q: empty, "." and ".." segments are not allowed`, path)
		}
	}
	if wildcards.MatchString(trimmed) {
		return "", fmt.Errorf(`invalid path %q: "*", "?" and "$" are not allowed`, path)
	}
	return trimmed + "/", nil
}
