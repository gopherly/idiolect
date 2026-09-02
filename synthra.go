// Copyright 2026 The Gopherly Authors
// Copyright 2025 Company.info B.V.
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
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sync"
	"sync/atomic"

	"gopherly.dev/synthra/codec"
	"gopherly.dev/synthra/source"
)

// Option configures a [Synthra] at construction.
// Options apply to an internal config; [New] validates and builds the
// public [Synthra] from it. A nil option is a validation error.
type Option func(cfg *config)

// config holds construction-time configuration. Options mutate config;
// New() validates and builds Synthra from it.
type config struct {
	sources          []Source
	dumpers          []Dumper
	binding          any
	bindingHooks     []func(any) error
	tagName          string
	steps            []step
	validationErrors []error
	consulFactory    func(string, codec.Decoder, source.ConsulKV) (Source, error)
}

// Synthra is the runtime object returned by [New] and [MustNew].
// Call Load, then [Synthra.Get], [Synthra.GetOr], or Dump.
// [Synthra.Configuration] returns a lock-free snapshot.
//
// Synthra is safe for concurrent use by multiple goroutines.
type Synthra struct {
	config       atomic.Pointer[Configuration]
	loadMu       sync.Mutex // serializes Load + binding writes
	sources      []Source
	dumpers      []Dumper
	binding      any
	bindingHooks []func(any) error
	tagName      string
	steps        []step
}

// validate reports any errors collected during option application.
func (cfg *config) validate() error {
	if len(cfg.validationErrors) == 0 {
		return nil
	}
	return errors.Join(cfg.validationErrors...)
}

// defaultConfig returns a config with default values.
func defaultConfig() *config {
	return &config{
		sources: []Source{},
		tagName: "synthra",
		consulFactory: func(path string, decoder codec.Decoder, kv source.ConsulKV) (Source, error) {
			return source.NewConsul(path, decoder, kv)
		},
	}
}

// build constructs a Synthra from a validated config.
func (cfg *config) build() *Synthra {
	s := &Synthra{
		sources:      cfg.sources,
		dumpers:      cfg.dumpers,
		binding:      cfg.binding,
		bindingHooks: cfg.bindingHooks,
		tagName:      cfg.tagName,
		steps:        cfg.steps,
	}
	s.config.Store(emptyConfiguration())
	return s
}

// New creates a new [Synthra] instance with the provided options.
// Options are applied in order to an internal config. Validation errors
// are collected and reported after all options are applied, so callers
// never receive a partially-initialized instance. A nil option is
// treated as a validation error.
//
// Use [MustNew] in main() or initialization code where a panic on error
// is acceptable.
//
// Example:
//
//	cfg, err := synthra.New(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithEnv("APP_"),
//	    synthra.WithBinding(&appCfg),
//	)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	if err := cfg.Load(context.Background()); err != nil {
//	    log.Fatal(err)
//	}
//	port, err := cfg.Get[int]("server.port")
//	if err != nil {
//	    log.Fatal(err)
//	}
func New(opts ...Option) (*Synthra, error) {
	cfg := defaultConfig()
	for i, opt := range opts {
		if opt == nil {
			cfg.validationErrors = append(cfg.validationErrors, NewConfigError(OpNew, fmt.Sprintf("option[%d]", i), errors.New("cannot be nil")))
			continue
		}
		opt(cfg)
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg.build(), nil
}

// MustNew is like [New] but panics if validation fails.
// Use it in main() or package-level initialization where a panic is
// acceptable. For explicit error handling, use [New] instead.
//
// Example:
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithEnv("APP_"),
//	    synthra.WithBinding(&appCfg),
//	)
//	if err := cfg.Load(context.Background()); err != nil {
//	    log.Fatal(err)
//	}
//	port, err := cfg.Get[int]("server.port")
//	if err != nil {
//	    log.Fatal(err)
//	}
func MustNew(opts ...Option) *Synthra {
	cfg, err := New(opts...)
	if err != nil {
		panic(fmt.Sprintf("synthra: validation failed: %v", err))
	}
	return cfg
}

// Configuration returns the current immutable configuration snapshot. After Load
// completes successfully, this returns the loaded values. Before Load (or if
// Load has never been called), it returns an empty configuration.
//
// Configuration is nil-safe: calling it on a nil *Synthra returns an
// empty configuration.
//
// The returned *Configuration is safe to hold and read from any goroutine without
// additional synchronization. Successive calls to Load atomically replace
// the configuration; callers holding an older *Configuration continue to see their
// point-in-time view.
func (c *Synthra) Configuration() *Configuration {
	if c == nil {
		return emptyConfiguration()
	}
	if p := c.config.Load(); p != nil {
		return p
	}
	return emptyConfiguration()
}

// deepMerge merges src into dst recursively. When both dst and src have a map
// value for the same key (matched case-insensitively), the maps are merged
// recursively and the first writer's key casing is kept. For all other value
// types the src value overrides the dst value under the existing dst key.
func deepMerge(dst, src map[string]any) {
	for srcKey, srcVal := range src {
		dstKey := findKeyFold(dst, srcKey)
		if dstKey == "" {
			if srcMap, ok := srcVal.(map[string]any); ok {
				nested := make(map[string]any)
				deepMerge(nested, srcMap)
				dst[srcKey] = nested
			} else {
				dst[srcKey] = srcVal
			}
			continue
		}
		if srcMap, srcIsMap := srcVal.(map[string]any); srcIsMap {
			if dstMap, dstIsMap := dst[dstKey].(map[string]any); dstIsMap {
				deepMerge(dstMap, srcMap)
				continue
			}
		}
		dst[dstKey] = srcVal
	}
}

// loadSourcesSequential loads configuration data from all sources
// sequentially to avoid race conditions.
func (c *Synthra) loadSourcesSequential(ctx context.Context) (map[string]any, error) {
	if len(c.sources) == 0 {
		return make(map[string]any), nil
	}

	newValues := make(map[string]any)
	for i, src := range c.sources {
		if ctx.Err() != nil {
			return nil, NewConfigError(OpLoad, fmt.Sprintf("source[%d]", i), ctx.Err())
		}

		conf, err := src.Load(ctx)
		if err != nil {
			return nil, NewConfigError(OpLoad, fmt.Sprintf("source[%d]", i), err)
		}

		if conf == nil {
			conf = make(map[string]any)
		}

		deepMerge(newValues, conf)
	}

	return newValues, nil
}

// Load merges registered sources, runs pipeline steps in registration
// order, then stores the result as the current snapshot. Later sources
// override earlier ones. Binding and the snapshot store are serialized.
// Source load and pipeline steps can overlap across concurrent Load
// calls.
//
// After the merge, each registered step runs ([WithJSONSchema],
// [WithJSONSchemaFunc], [WithTransform], [WithEnvSubst], [WithValidator]).
// Then Load decodes into the bound struct ([WithBinding]), applies
// struct-tag defaults, and calls Validate if the target implements
// [Validator].
//
// It returns a [*ConfigError] with [OpLoad] and [ErrNilContext] if ctx
// is nil. Source, step, binding, and validation failures are also
// [*ConfigError] with [OpLoad]. Pipeline step paths use
// "step[N]:schema", "step[N]:transform", or "step[N]:validator".
func (c *Synthra) Load(ctx context.Context) error {
	if ctx == nil {
		return NewConfigError(OpLoad, "", ErrNilContext)
	}

	newValues, err := c.loadSourcesSequential(ctx)
	if err != nil {
		return err
	}

	for i, s := range c.steps {
		newValues, err = s.run(ctx, newValues)
		if err != nil {
			return NewConfigError(OpLoad, fmt.Sprintf("step[%d]:%s", i, s.kind()), err)
		}
		if newValues == nil {
			newValues = make(map[string]any)
		}
	}

	c.loadMu.Lock()
	defer c.loadMu.Unlock()

	if c.binding != nil {
		bindingType := reflect.TypeOf(c.binding)
		if bindingType.Kind() == reflect.Pointer {
			bindingType = bindingType.Elem()
		}
		tempBinding := reflect.New(bindingType).Interface()

		if bindErr := c.decodeBindingInto(tempBinding, &newValues); bindErr != nil {
			return NewConfigError(OpLoad, "binding-decode", bindErr)
		}
		if bindErr := applyDefaults(tempBinding); bindErr != nil {
			return NewConfigError(OpLoad, "binding-defaults", bindErr)
		}
		for i, hook := range c.bindingHooks {
			if hookErr := hook(tempBinding); hookErr != nil {
				return NewConfigError(OpLoad, fmt.Sprintf("binding-hook[%d]", i), hookErr)
			}
		}
		if v, ok := tempBinding.(Validator); ok {
			if validateErr := v.Validate(); validateErr != nil {
				return NewConfigError(OpLoad, "binding-validate", validateErr)
			}
		}

		reflect.ValueOf(c.binding).Elem().Set(reflect.ValueOf(tempBinding).Elem())
	}

	c.config.Store(&Configuration{m: newValues})

	return nil
}

// Dump writes the current snapshot to the registered dumpers.
// It returns a [*ConfigError] with [OpDump] and [ErrNilContext] if ctx
// is nil, or if a dumper fails.
func (c *Synthra) Dump(ctx context.Context) error {
	if ctx == nil {
		return NewConfigError(OpDump, "", ErrNilContext)
	}

	valuesCopy := maps.Clone(c.Configuration().m)

	for i, d := range c.dumpers {
		if err := d.Dump(ctx, valuesCopy); err != nil {
			return NewConfigError(OpDump, fmt.Sprintf("dumper[%d]", i), err)
		}
	}

	return nil
}

// Values returns a pointer to a shallow copy of the loaded configuration map.
// If Load has not run yet, it returns a pointer to a new empty map.
func (c *Synthra) Values() *map[string]any {
	m := maps.Clone(c.Configuration().m)
	return &m
}

// Get returns the value at key as T from the current snapshot.
// T is unconstrained; conversion behavior matches [Configuration.Get].
// For a non-nil *Synthra this is c.Configuration().Get[T](key).
// A nil receiver returns a [*ConfigError] wrapping [ErrNilConfig].
func (c *Synthra) Get[T any](key string) (T, error) {
	if c == nil {
		var zero T
		return zero, NewConfigError(OpGet, key, ErrNilConfig)
	}
	return c.Configuration().Get[T](key)
}

// GetOr returns the value at key as T, or def if the key is missing
// or c is nil. T is unconstrained; conversion behavior matches
// [Configuration.GetOr]. It is equivalent to
// c.Configuration().GetOr[T](key, def).
func (c *Synthra) GetOr[T any](key string, def T) T {
	if c == nil {
		return def
	}
	return c.Configuration().GetOr[T](key, def)
}
