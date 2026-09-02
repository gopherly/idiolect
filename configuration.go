// Copyright 2026 The Gopherly Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package synthra

import (
	"fmt"
	"iter"
	"maps"
	"strings"
)

// Configuration is the public, immutable read view of the merged configuration.
// It is returned by [Synthra.Configuration] and also embedded inside the
// mutable [Configurable] that pipeline callbacks receive.
//
// All accessors are case-insensitive and use dot-notation for nested paths.
// [Configuration.GetOr] is nil-safe: calling it on a nil *Configuration
// returns the supplied default rather than panicking. [Configuration.Get]
// returns [ErrNilConfig] on a nil receiver.
type Configuration struct {
	m map[string]any
}

func emptyConfiguration() *Configuration {
	return &Configuration{m: map[string]any{}}
}

// lookupPath resolves a dot-separated path in a map using case-insensitive
// matching at each segment. A top-level key containing a literal dot is
// checked first before falling back to dot-notation traversal.
func lookupPath(m map[string]any, path string) any {
	if k := findKeyFold(m, path); k != "" {
		return m[k]
	}
	segments := strings.Split(path, ".")
	if len(segments) == 1 {
		return nil
	}
	current := m
	for _, seg := range segments[:len(segments)-1] {
		k := findKeyFold(current, seg)
		if k == "" {
			return nil
		}
		nested, ok := current[k].(map[string]any)
		if !ok {
			return nil
		}
		current = nested
	}
	k := findKeyFold(current, segments[len(segments)-1])
	if k == "" {
		return nil
	}
	return current[k]
}

// hasPath reports whether path has a non-nil value. A stored nil is
// treated as missing, matching [Configuration.Get].
func hasPath(m map[string]any, path string) bool {
	return lookupPath(m, path) != nil
}

// requirePath returns the raw value at path or an error wrapping ErrKeyNotFound.
func requirePath(m map[string]any, path string) (any, error) {
	raw := lookupPath(m, path)
	if raw == nil {
		return nil, fmt.Errorf("%w: %q", ErrKeyNotFound, path)
	}
	return raw, nil
}

// Get returns the value at path as T.
// T is unconstrained. An exact type match is used first. If the stored
// value is not T, [github.com/spf13/cast] converts primitives, slices,
// maps, [time.Duration], and [time.Time].
//
// It returns [ErrNilConfig] if c is nil. It returns an error wrapping
// [ErrKeyNotFound] if path is empty or missing. A stored nil is treated
// as missing. A failed conversion is a [*ConfigError] with [OpGet].
func (c *Configuration) Get[T any](path string) (T, error) {
	var zero T
	if c == nil {
		return zero, NewConfigError(OpGet, path, ErrNilConfig)
	}
	if path == "" {
		return zero, fmt.Errorf("%w: empty key", ErrKeyNotFound)
	}
	raw, err := requirePath(c.m, path)
	if err != nil {
		return zero, err
	}
	if typed, ok := raw.(T); ok {
		return typed, nil
	}
	converted, convErr := convertToTypeE[T](raw)
	if convErr != nil {
		return zero, NewConfigError(OpGet, path, convErr)
	}
	return converted, nil
}

// GetOr returns the value at path as T, or def if c is nil or path is
// missing. A stored nil is treated as missing.
//
// When path exists and T is a type [github.com/spf13/cast] can convert,
// a value that cannot be coerced yields the cast zero (for example 0),
// not def. When T is not a cast-supported type, GetOr returns def.
// T is inferred from def when the type argument is omitted.
func (c *Configuration) GetOr[T any](path string, def T) T {
	if c == nil {
		return def
	}
	raw := lookupPath(c.m, path)
	if raw == nil {
		return def
	}
	if typed, ok := raw.(T); ok {
		return typed
	}
	converted, ok := convertToType[T](raw)
	if ok {
		return converted
	}
	return def
}

// Has reports whether path has a non-nil value.
// A missing path and a stored nil are both false, matching [Get].
func (c *Configuration) Has(path string) bool {
	if c == nil {
		return false
	}
	return hasPath(c.m, path)
}

// Keys returns the top-level names in their stored casing.
// A key whose value is nil is still listed; [Has] is false for that path.
func (c *Configuration) Keys() []string {
	if c == nil {
		return nil
	}
	keys := make([]string, 0, len(c.m))
	for k := range c.m {
		keys = append(keys, k)
	}
	return keys
}

// Raw returns a shallow copy of the underlying map.
func (c *Configuration) Raw() map[string]any {
	if c == nil {
		return nil
	}
	return maps.Clone(c.m)
}

// SliceLen returns the length of the slice at path.
// Returns 0 if the path is missing, the value is not a slice, or the
// receiver is nil.
func (c *Configuration) SliceLen(path string) int {
	if c == nil {
		return 0
	}
	raw := lookupPath(c.m, path)
	if slice, ok := raw.([]any); ok {
		return len(slice)
	}
	return 0
}

// EachMap returns an iterator over map elements at path. Non-map elements in
// the slice are skipped. Missing path or non-slice values yield nothing. The
// returned [Configuration] shares the underlying map: mutations through a
// [Configurable] wrapper (see [Configurable.EachMap]) reach back to the parent.
func (c *Configuration) EachMap(path string) iter.Seq2[int, *Configuration] {
	return func(yield func(int, *Configuration) bool) {
		if c == nil {
			return
		}
		slice, ok := lookupPath(c.m, path).([]any)
		if !ok {
			return
		}
		for i, elem := range slice {
			m, isMap := elem.(map[string]any)
			if !isMap {
				continue
			}
			if !yield(i, &Configuration{m: m}) {
				return
			}
		}
	}
}

// FindFunc returns the first map element at path for which pred returns true,
// or nil if no element matches. Non-map elements in the slice are skipped.
// Because the returned *Configuration shares the underlying map, nil-safe
// [Configuration.GetOr] calls on it compose cleanly without guards.
func (c *Configuration) FindFunc(path string, pred func(*Configuration) bool) *Configuration {
	for _, entry := range c.EachMap(path) {
		if pred(entry) {
			return entry
		}
	}
	return nil
}

// Find returns the first map element at path where field equals match
// (case-insensitive). Returns nil if no element matches.
func (c *Configuration) Find(path, field, match string) *Configuration {
	return c.FindFunc(path, func(e *Configuration) bool {
		return e.GetOr(field, "") == match
	})
}
