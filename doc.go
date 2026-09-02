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

// Package synthra builds one configuration from files, environment
// variables, Consul, and other sources.
//
// Later sources override earlier ones. After the merge, optional pipeline
// steps can validate, fill schema defaults, expand ${VAR} placeholders,
// and transform values. [Synthra] is the runtime object: call Load, then
// [Synthra.Get], [Synthra.GetOr], or Dump.
//
// # Key casing
//
// Synthra keeps the casing your config sources use. If your file says
// `apiVersion`, the loaded map will have `apiVersion` too. This applies to all
// sources (YAML, JSON, TOML, Consul, embedded files, inline content, and any
// custom source you write). Only the matching is case-insensitive: you can read
// the same key as `apiVersion` or `APIVERSION` and get the same value.
//
// The one exception is environment variables. Environment variables are
// uppercase by convention (`APP_API_VERSION`), so the env source lowercases
// them to produce a nested map. A [WithEnv]("APP_") source always contributes
// lowercase keys like `apiversion`. When env meets another source that already
// has the same key in a different casing, the case-insensitive merge keeps the
// first source's casing and overrides only the value. So if your YAML says
// `apiVersion: v1` and `APP_APIVERSION=v2` is set, the final map has
// `apiVersion: v2`.
//
// When two non-env sources use different casings for the same key, the first
// source wins for the name and the last source wins for the value. So if
// `base.yaml` has `ApiVersion: v1` and `override.yaml` has `apiVersion: v2`,
// the final map looks like `ApiVersion: v2`. The typo in the base file is
// preserved.
//
// To avoid that, register a JSON Schema. Before validation runs, Synthra renames
// any case-different keys in the data to match the schema. So `ApiVersion: v2`
// becomes `apiVersion: v2` if your schema says
// `"properties": {"apiVersion": ...}`.
//
//	a, _ := cfg.Get[string]("apiVersion")
//	b, _ := cfg.Get[string]("apiversion")
//	a == b  // both work
//
//	// base.yaml -> ApiVersion: v1
//	// override.yaml -> apiVersion: v2
//	// result: ApiVersion: v2  (first writer's casing wins)
//
//	// Same files, with a schema declaring apiVersion:
//	// result: apiVersion: v2  (schema is the authority)
//
//	// config.yaml -> apiVersion: v1
//	// APP_APIVERSION=v2
//	// result: apiVersion: v2  (YAML casing wins, env overrides value)
//
// Keys without a schema declaration keep whatever casing the first source
// provided. The env source always produces lowercase keys. `patternProperties`
// and `additionalProperties` dynamic keys are not renamed by the schema. Keys
// inside list elements are only renamed when the schema declares an `items`
// object for that list.
//
// [New] and [MustNew] take options in order. A nil option is a validation
// error. Construction errors are reported before any [Synthra] is returned.
//
// # Quick Start
//
// Build a [Synthra] with sources:
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithEnv("APP_"),
//	)
//
// Load the configuration:
//
//	if err := cfg.Load(context.Background()); err != nil {
//	    log.Fatal(err)
//	}
//
// [Synthra.Get] returns an error if the key is missing or the value
// cannot be coerced. [Synthra.GetOr] returns a default instead:
//
//	port, err := cfg.Get[int]("server.port")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	host := cfg.GetOr("server.host", "localhost")
//	debug, err := cfg.Get[bool]("debug")
//	if err != nil {
//	    log.Fatal(err)
//	}
//
// # Configuration Sources
//
// Combine sources as needed. The codec for a file path comes from the
// extension:
//
//	synthra.WithFile("config.yaml")     // Detects YAML
//	synthra.WithFile("config.json")     // Detects JSON
//	synthra.WithFile("config.toml")     // Detects TOML
//
// Files with explicit format:
//
//	synthra.WithFileAs("config", codec.YAML)
//
// Virtual files inside an [io/fs.FS] (tests, [embed.FS], etc.):
//
//	synthra.WithFileFS(fsys, "config.yaml")
//	synthra.WithFileFSAs(fsys, "config", codec.YAML)
//
// Environment variables with prefix:
//
//	synthra.WithEnv("APP_")  // Loads APP_SERVER_PORT as server.port
//
// Consul key-value store (CONSUL_HTTP_ADDR required; construction fails if unset):
//
//	synthra.WithConsul("production/service.yaml")
//
// Conditional Consul (e.g. for local dev without Consul):
//
//	synthra.WithIf(os.Getenv("CONSUL_HTTP_ADDR") != "",
//	    synthra.WithConsul("production/service.yaml"),
//	)
//
// Raw content:
//
//	yamlData := []byte("port: 8080")
//	synthra.WithContent(yamlData, codec.YAML)
//
// # Struct Binding
//
// Bind configuration to a struct for type-safe access:
//
//	type AppConfig struct {
//	    Port    int           `synthra:"port"`
//	    Host    string        `synthra:"host"`
//	    Timeout time.Duration `synthra:"timeout"`
//	    Debug   bool          `synthra:"debug" default:"false"`
//	}
//
//	var appConfig AppConfig
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithBinding(&appConfig),
//	)
//
//	if err := cfg.Load(context.Background()); err != nil {
//	    log.Fatal(err)
//	}
//
//	// Access typed fields directly
//	fmt.Printf("Server: %s:%d\n", appConfig.Host, appConfig.Port)
//
// # Validation
//
// Validate configuration using struct methods:
//
//	type Config struct {
//	    Port int `synthra:"port"`
//	}
//
//	func (c *Config) Validate() error {
//	    if c.Port < 1 || c.Port > 65535 {
//	        return fmt.Errorf("port must be between 1 and 65535")
//	    }
//	    return nil
//	}
//
// Validate with JSON Schema. Missing keys take the schema "default":
//
//	schema := []byte(`{
//	    "type": "object",
//	    "properties": {
//	        "port": {"type": "integer", "minimum": 1, "maximum": 65535, "default": 8080}
//	    },
//	    "required": ["port"]
//	}`)
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithJSONSchema(schema), // validates AND fills in "default" values
//	)
//	// If config.yaml omits "port", Load sets it to 8080 before validating.
//
// # Pipeline
//
// After all sources are merged, Synthra executes pipeline steps in the order
// they were registered. Steps are added by:
//
//   - [WithJSONSchema]: validates against a static schema and applies its
//     declared default values.
//   - [WithJSONSchemaFunc]: same as [WithJSONSchema], but the schema bytes are
//     returned by a callback that receives the current values map. Use this when
//     the schema depends on a value inside the config (e.g. an apiVersion field).
//   - [WithTransform]: arbitrary map mutation step.
//   - [WithEnvSubst]: expands ${VAR} placeholders from the OS environment.
//   - [WithEnvSubstMap]: expands ${VAR} placeholders from a static map.
//   - [WithEnvSubstFunc]: same as [WithEnvSubst], but the lookup function is
//     built by a callback at Load time.
//   - [WithValidator]: read-only check that may return an error.
//
// Steps run in registration order, so a schema check can run before
// substitution and another after.
//
// Example: dynamic schema selection based on apiVersion:
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("manifest.yaml"),
//	    synthra.WithJSONSchemaFunc(func(ctx context.Context, v *synthra.Configurable) ([]byte, error) {
//	        version, err := v.Get[string]("apiVersion")
//	        if err != nil || version == "" {
//	            return nil, errors.New("apiVersion is required")
//	        }
//	        return schemaRegistry.Get(version)
//	    }),
//	)
//
// Example: two-phase validation (validate before and after substitution):
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("manifest.yaml"),
//	    // Step 1: validate the raw "environments" block before substitution.
//	    synthra.WithJSONSchemaFunc(environmentsSchema),
//	    // Step 2: expand ${VAR} placeholders.
//	    synthra.WithEnvSubst(),
//	    // Step 3: validate the fully-substituted manifest.
//	    synthra.WithJSONSchemaFunc(manifestSchema),
//	)
//
// Each [WithJSONSchema] or [WithJSONSchemaFunc] call adds its own step at
// the point it was registered.
//
// Sources layer in registration order: the last source to provide a key
// wins.
//
// [WithEnv] and [WithEnvSubst] solve different problems and work well together:
//
//   - [WithEnv] is a source. It reads environment variables and adds them to
//     the config map. For example, APP_SERVER_PORT=8080 becomes server.port.
//   - [WithEnvSubst] is a transform. It expands ${VAR} placeholders that are
//     already present in string values loaded from files or other sources.
//
// Example: expand placeholders from a static map:
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithEnvSubstMap(map[string]string{
//	        "ENV": "production",
//	    }),
//	)
//
// Example: custom transform to normalize values before schema validation:
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithTransform(func(_ context.Context, v *synthra.Configurable) error {
//	        if level := v.GetOr("logLevel", ""); level != "" {
//	            return v.Set("logLevel", strings.ToLower(level))
//	        }
//	        return nil
//	    }),
//	    synthra.WithJSONSchema(schema), // validates the normalized values
//	)
//
// Validate using custom functions:
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithValidator(func(_ context.Context, c *synthra.Configuration) error {
//	        if port := c.GetOr("port", 0); port < 1 {
//	            return fmt.Errorf("invalid port: %d", port)
//	        }
//	        return nil
//	    }),
//	)
//
// To accumulate multiple validation errors in one pass, use [errors.Join] inside
// a single [WithValidator] callback:
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithValidator(func(_ context.Context, c *synthra.Configuration) error {
//	        var errs []error
//	        if c.GetOr("app.env", "") == "" {
//	            errs = append(errs, errors.New("app.env is required"))
//	        }
//	        if c.GetOr("port", 0) < 1 {
//	            errs = append(errs, errors.New("port must be positive"))
//	        }
//	        return errors.Join(errs...)
//	    }),
//	)
//
// Error paths for pipeline failures follow the pattern "step[N]:kind" where N
// is the zero-based step index and kind is "schema", "transform", or "validator".
//
// # Pipeline callbacks and Configuration/Configurable
//
// Synthra's pipeline callbacks receive either a [*Configurable] or a
// [*Configuration], depending on the callback type:
//
//   - [WithTransform] and [WithEnvSubstFunc] receive a [*Configurable]: a
//     mutable wrapper around the live map. Use Set, Delete, Walk, and Raw to
//     modify the configuration as it flows through the pipeline.
//   - [WithValidator] and [WithJSONSchemaFunc] receive a [*Configuration]: a
//     read-only view. This enforces at the type level that validators must not
//     mutate the map.
//
// [Configurable] embeds [Configuration], so all read methods are available on
// both types. All methods are case-insensitive; dot notation addresses nested
// maps.
//
// Pipeline callbacks take [context.Context] first, so cancel, deadline,
// and tracing apply to transforms, validators, envsubst, and schema
// selectors.
//
// Reading:
//
//	c.Get[string]("metadata.name")  // case-insensitive
//	c.Has("server.tls.enabled")     // bool
//	c.GetOr("server.port", 8080)    // int with default
//
// Writing (only on *Configurable):
//
//	v.Set("metadata.region", "eu-west-1")  // creates intermediate maps
//	v.Delete("debug.experimental")
//
// Walking the tree (only on *Configurable):
//
//	v.Walk(func(path string, val any) (any, bool) {
//	    if s, ok := val.(string); ok && strings.HasPrefix(s, "${") {
//	        return strings.TrimPrefix(s, "${"), true
//	    }
//	    return val, false
//	})
//
// When you must hand the underlying map to code that expects a plain
// `map[string]any`, call `v.Raw()` on [*Configurable]. Mutations on the
// returned map are visible through the same [*Configurable].
//
// # Array-of-object navigation
//
// When a configuration key holds a slice of objects (e.g. an "environments"
// array), use the following methods to avoid `.([]any)` / `.(map[string]any)`
// type assertions in user code. All four methods are nil-safe.
//
//   - [*Configuration.SliceLen]: returns the length of the slice at path (0 if
//     missing or non-slice).
//   - [*Configuration.EachMap]: returns an iterator over map elements; non-map
//     elements in the slice are silently skipped.
//   - [*Configuration.Find]: returns the first map element where a named field
//     equals a match string (case-insensitive via GetOr).
//   - [*Configuration.FindFunc]: returns the first map element for which a
//     predicate returns true; short-circuits as soon as a match is found.
//
// [*Configurable] shadows EachMap, Find, and FindFunc to return [*Configurable]
// wrappers instead of [*Configuration]. Mutations on an element returned by
// Find or iterated by EachMap reach back into the parent's underlying map.
//
// Example: pick an environment by name:
//
//	selected := v.Find("environments", "name", envName)
//	if selected == nil {
//	    return nil, fmt.Errorf("environment %q not found", envName)
//	}
//
// [WithTransform], [WithValidator], [WithEnvSubstFunc], and
// [WithJSONSchemaFunc] run at the map stage, before binding, on the merged
// [*Configurable] or [*Configuration].
//
// [OnBound] is a binding-scoped option that goes inside [WithBinding]. It runs
// at the binding stage: after the bound struct is decoded and defaults applied,
// but before its `Validate()` method (if it implements [Validator]). The type
// parameter is inferred from the closure, and the compiler enforces that it
// matches the binding target.
//
// Example combining both stages:
//
//	synthra.WithFile("config.yaml"),
//	synthra.WithTransform(func(_ context.Context, v *synthra.Configurable) error {
//	    if v.GetOr("env", "dev") == "prod" {
//	        return v.Set("logging.level", "warn")
//	    }
//	    return nil
//	}),
//	synthra.WithBinding(&app,
//	    synthra.OnBound(func(a *App) error {
//	        a.Logging.Level = strings.ToLower(a.Logging.Level)
//	        return nil
//	    }),
//	),
//
// Because [OnBound] is a sub-option of [WithBinding], Go infers the same T for
// both. If the closure type does not match the binding target, you get a compile
// error, not a runtime panic:
//
//	var server Server
//	synthra.WithBinding(&server,
//	    synthra.OnBound(func(a *App) error { ... }),  // compile error
//	)
//
// [*Configurable] is not safe for concurrent use. Each Load creates
// its own; do not share one across goroutines. Only one [WithBinding]
// per Synthra instance is supported.
//
// # Accessing Configuration Values
//
// [Configuration.Get] and [Synthra.Get] return (value, error). Missing keys
// and failed coercions are errors; use [errors.Is] with [ErrKeyNotFound] or
// [ErrNilConfig]. A nil receiver on either Get returns [ErrNilConfig].
//
//	port, err := cfg.Get[int]("server.port")
//	if err != nil {
//	    return err
//	}
//	host := cfg.GetOr("server.host", "localhost")
//
// # Configuration Dumping
//
// Save the current configuration to a file:
//
//	cfg := synthra.MustNew(
//	    synthra.WithFile("config.yaml"),
//	    synthra.WithFileDumper("output.yaml"),
//	)
//
//	cfg.Load(context.Background())
//	cfg.Dump(context.Background())  // Writes to output.yaml
//
// # Thread Safety
//
// Synthra is safe for concurrent use by multiple goroutines.
// [Synthra.Load] serializes binding and the snapshot store. Source load
// and pipeline steps can overlap across concurrent Load calls. The
// snapshot is replaced atomically on success. [Synthra.Get],
// [Synthra.GetOr], and [Synthra.Values] read the current snapshot and
// do not take a lock. Multiple goroutines can call Load and read
// values at the same time.
//
// # Escape hatches
//
// For debugging or custom serialization, [*Synthra.Values] returns a shallow
// copy of the merged top-level map. Nested maps, slices, and pointers are not
// deep-copied; do not mutate nested values. Treat the result as read-only.
// To get the live configuration as a [*Configuration], use
// [Synthra.Configuration].
//
// # Error Handling
//
// Construction failures, load/dump failures, and accessor type-conversion
// failures are returned as [*ConfigError], shaped like [os.PathError]:
// Op names the entrypoint ([OpNew], [OpLoad], [OpDump], or [OpGet]); Path is
// a diagnostic locator whose meaning depends on Op; Err is the cause for
// [errors.Unwrap], [errors.Is], and [errors.AsType].
//
// Use [errors.AsType] to inspect the structured error and switch on Op:
//
//	if err := cfg.Load(ctx); err != nil {
//	    if ce, ok := errors.AsType[*synthra.ConfigError](err); ok {
//	        switch ce.Op {
//	        case synthra.OpLoad:
//	            log.Error("load failed", "path", ce.Path, "err", ce.Err)
//	        }
//	    }
//	    return err
//	}
//
// Use [errors.Is] for fixed outcomes such as a missing key, nil receiver,
// or nil context:
//
//	_, err := cfg.Get[int]("server.port")
//	if errors.Is(err, synthra.ErrKeyNotFound) {
//	    return useDefaultPort()
//	}
//
// [New] may return [errors.Join] of multiple [*ConfigError] values. A single
// [errors.AsType] finds the first in the tree; to log every construction error,
// iterate using the [errors.Join] unwrap slice (see [errors.Join]).
//
// # Examples
//
// Working programs live in examples/:
//
//   - examples/basic: YAML file and struct binding
//   - examples/webapp: YAML defaults, env overrides, binding, and Validate
//   - examples/testing: synthratest helpers and source.NewMap
//   - examples/schema: WithJSONSchema defaults and patternProperties
//   - examples/casing: case-insensitive merge and schema as casing authority
//   - examples/hooks: WithTransform, WithValidator, and OnBound[T] in one pipeline
//   - examples/codecs: WithFileAs (JSON, TOML) and WithFileDumperAs (YAML dump)
//   - examples/multi-schema: two-phase validation with WithJSONSchemaFunc
//     and EachMap
//   - examples/consul: optional Consul source with WithIf
package synthra
