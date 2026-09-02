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

//go:build !integration

package synthra

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gopherly.dev/synthra/source"
)

func TestWithTransform_NilRejected(t *testing.T) {
	t.Parallel()

	_, err := New(WithTransform(nil))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transform function cannot be nil")
}

func TestWithTransform_Single(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"log_level": "WARN",
		})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			if level, err := v.Get[string]("log_level"); err == nil {
				return v.Set("log_level", strings.ToLower(level))
			}
			return nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	level, err := cfg.Get[string]("log_level")
	require.NoError(t, err)
	assert.Equal(t, "warn", level)
}

func TestWithTransform_GetSetWithFoldMatch(t *testing.T) {
	t.Parallel()

	// Source uses mixed-case key; transform reads via fold-insensitive Get.
	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"LogLevel": "DEBUG",
		})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			level := v.GetOr("loglevel", "")
			if level != "" {
				return v.Set("loglevel", strings.ToLower(level))
			}
			return nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	// Both casings should return the lowercased value.
	level, err := cfg.Get[string]("LogLevel")
	require.NoError(t, err)
	assert.Equal(t, "debug", level)
}

func TestWithTransform_WalkReplacesValues(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"env": "PROD",
		})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			v.Walk(func(_ string, val any) (any, bool) {
				if s, ok := val.(string); ok {
					return strings.ToLower(s), true
				}
				return nil, false
			})
			return nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	env, err := cfg.Get[string]("env")
	require.NoError(t, err)
	assert.Equal(t, "prod", env)
}

func TestWithTransform_Chained(t *testing.T) {
	t.Parallel()

	// First transform lowercases; second appends a suffix.
	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"env": "PROD",
		})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			if s, err := v.Get[string]("env"); err == nil {
				return v.Set("env", strings.ToLower(s))
			}
			return nil
		}),
		WithTransform(func(_ context.Context, v *Configurable) error {
			if s, err := v.Get[string]("env"); err == nil {
				return v.Set("env", s+"-cluster")
			}
			return nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	env, err := cfg.Get[string]("env")
	require.NoError(t, err)
	assert.Equal(t, "prod-cluster", env)
}

func TestWithTransform_NilFunctionRejected(t *testing.T) {
	t.Parallel()

	_, err := New(WithTransform(nil))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

func TestWithTransform_ErrorAbortsLoad(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("transform failed")

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{"key": "value"})),
		WithTransform(func(_ context.Context, _ *Configurable) error {
			return sentinel
		}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)

	var ce *ConfigError
	require.ErrorAs(t, loadErr, &ce)
	assert.Equal(t, OpLoad, ce.Op)
	assert.Equal(t, "step[0]:transform", ce.Path)
	assert.ErrorIs(t, loadErr, sentinel)
}

func TestWithTransform_SecondTransformErrorHasCorrectIndex(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("second transform failed")

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{"key": "value"})),
		WithTransform(func(_ context.Context, _ *Configurable) error {
			return nil
		}),
		WithTransform(func(_ context.Context, _ *Configurable) error {
			return sentinel
		}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)

	var ce *ConfigError
	require.ErrorAs(t, loadErr, &ce)
	assert.Equal(t, "step[1]:transform", ce.Path)
}

func TestWithTransform_NilReturnTreatedAsEmpty(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{"key": "value"})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			// Delete everything to simulate an effectively empty result.
			_ = v.Delete("key")
			return nil
		}),
	)
	require.NoError(t, err)
	// Load should succeed; deleted key is simply gone.
	require.NoError(t, cfg.Load(context.Background()))
	assert.False(t, cfg.Configuration().Has("key"))
}

func TestWithTransform_AddsNewKey(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"host": "example.com",
			"port": "443",
		})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			host := v.GetOr("host", "")
			port := v.GetOr("port", "")
			if host == "" || port == "" {
				return errors.New("host or port missing")
			}
			return v.Set("address", host+":"+port)
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	addr, err := cfg.Get[string]("address")
	require.NoError(t, err)
	assert.Equal(t, "example.com:443", addr)
}

func TestWithTransform_RemovesKey(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"keep":   "yes",
			"remove": "gone",
		})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			v.Delete("remove")
			return nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	keep, err := cfg.Get[string]("keep")
	require.NoError(t, err)
	assert.Equal(t, "yes", keep)
	assert.False(t, cfg.Configuration().Has("remove"))
}

func TestWithTransform_PipelineSeesAddedKey(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"base": "value",
		})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			return v.Set("derived", "from-first")
		}),
		WithTransform(func(_ context.Context, v *Configurable) error {
			existing := v.GetOr("derived", "")
			if existing != "" {
				return v.Set("derived", existing+"-modified")
			}
			return nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	derived, err := cfg.Get[string]("derived")
	require.NoError(t, err)
	assert.Equal(t, "from-first-modified", derived)
}

func TestWithTransform_EmptySourceMap(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{})),
		WithTransform(func(_ context.Context, v *Configurable) error {
			return v.Set("injected", "hello")
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	val, err := cfg.Get[string]("injected")
	require.NoError(t, err)
	assert.Equal(t, "hello", val)
}

func TestWithEnvSubstFunc_SubstitutionError(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"key": "${UNCLOSED",
		})),
		WithEnvSubstFunc(func(_ context.Context, _ *Configurable) (func(string) (string, bool), error) {
			return func(string) (string, bool) { return "", false }, nil
		}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)

	var ce *ConfigError
	require.ErrorAs(t, loadErr, &ce)
	assert.Equal(t, OpLoad, ce.Op)
	assert.Contains(t, ce.Path, "transform")
}

func TestWithTransform_RunsAfterSchemaDefaults(t *testing.T) {
	t.Parallel()

	// Schema provides default "info" for log_level.
	// Transform should see that default and can modify it.
	schema := []byte(`{
		"type": "object",
		"properties": {
			"log_level": {"type": "string", "default": "info"}
		}
	}`)

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{})),
		WithJSONSchema(schema),
		WithTransform(func(_ context.Context, v *Configurable) error {
			if level, err := v.Get[string]("log_level"); err == nil {
				return v.Set("log_level", strings.ToUpper(level))
			}
			return nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	level, err := cfg.Get[string]("log_level")
	require.NoError(t, err)
	assert.Equal(t, "INFO", level)
}

func TestWithEnvSubst_SingleMap(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"greeting": "hello ${NAME}",
		})),
		WithEnvSubstMap(map[string]string{"NAME": "world"}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	greeting, err := cfg.Get[string]("greeting")
	require.NoError(t, err)
	assert.Equal(t, "hello world", greeting)
}

func TestWithEnvSubstFunc_ReceivesTypedValues(t *testing.T) {
	t.Parallel()

	var gotEnv string

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"env":     "production",
			"cluster": "${REGION}-cluster",
		})),
		WithEnvSubstFunc(func(_ context.Context, v *Configurable) (func(string) (string, bool), error) {
			gotEnv = v.GetOr("env", "")
			return func(name string) (string, bool) {
				if name == "REGION" {
					return "eu-west-1", true
				}
				return "", false
			}, nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	assert.Equal(t, "production", gotEnv)

	cluster, err := cfg.Get[string]("cluster")
	require.NoError(t, err)
	assert.Equal(t, "eu-west-1-cluster", cluster)
}
