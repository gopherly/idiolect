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
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gopherly.dev/synthra/source"
)

func mapLookup(m map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := m[name]
		return v, ok
	}
}

func TestWithEnvSubst_VarsMap(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"envFile": ".env.${NAME}",
			"cluster": "${REGION}-cluster",
		})),
		WithEnvSubstMap(map[string]string{
			"NAME":   "production",
			"REGION": "eu-west-1",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	envFile, err := cfg.Get[string]("envfile")
	require.NoError(t, err)
	assert.Equal(t, ".env.production", envFile)

	cluster, err := cfg.Get[string]("cluster")
	require.NoError(t, err)
	assert.Equal(t, "eu-west-1-cluster", cluster)
}

func TestWithEnvSubst_DefaultFallback(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"port": "${PORT:-3000}",
		})),
		WithEnvSubstMap(map[string]string{}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	port, err := cfg.Get[string]("port")
	require.NoError(t, err)
	assert.Equal(t, "3000", port)
}

func TestWithEnvSubst_DefaultFallbackOverriddenByVar(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"port": "${PORT:-3000}",
		})),
		WithEnvSubstMap(map[string]string{
			"PORT": "9090",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	port, err := cfg.Get[string]("port")
	require.NoError(t, err)
	assert.Equal(t, "9090", port)
}

func TestWithEnvSubst_OSEnv(t *testing.T) {
	t.Setenv("SYNTHRA_ENVSUBST_HOST", "os.example.com")

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"host": "${SYNTHRA_ENVSUBST_HOST}",
		})),
		WithEnvSubst(),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	host, err := cfg.Get[string]("host")
	require.NoError(t, err)
	assert.Equal(t, "os.example.com", host)
}

func TestWithEnvSubst_NestedMap(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"server": map[string]any{
				"host": "${HOST}.example.com",
				"port": "${PORT:-8080}",
			},
		})),
		WithEnvSubstMap(map[string]string{
			"HOST": "api",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	host, err := cfg.Get[string]("server.host")
	require.NoError(t, err)
	assert.Equal(t, "api.example.com", host)

	port, err := cfg.Get[string]("server.port")
	require.NoError(t, err)
	assert.Equal(t, "8080", port)
}

func TestWithEnvSubst_SliceValues(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"files": []any{".env.${NAME}", "config.${NAME}.yaml"},
		})),
		WithEnvSubstMap(map[string]string{
			"NAME": "staging",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	files, err := cfg.Get[[]string]("files")
	require.NoError(t, err)
	assert.Equal(t, []string{".env.staging", "config.staging.yaml"}, files)
}

func TestWithEnvSubst_NestedSliceAndMapInSlice(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"items": []any{
				map[string]any{"dsn": "postgres://${HOST}"},
				[]any{"${ENV}-node1", "${ENV}-node2"},
			},
		})),
		WithEnvSubstMap(map[string]string{
			"ENV":  "prod",
			"HOST": "db.prod.local",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	outerSlice, err := cfg.Get[[]any]("items")
	require.NoError(t, err)
	require.Len(t, outerSlice, 2)

	mapElem, ok := outerSlice[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "postgres://db.prod.local", mapElem["dsn"])

	innerSlice, ok := outerSlice[1].([]any)
	require.True(t, ok)
	require.Len(t, innerSlice, 2)
	assert.Equal(t, "prod-node1", innerSlice[0])
	assert.Equal(t, "prod-node2", innerSlice[1])
}

func TestWithEnvSubst_UnknownVarWithoutDefaultErrors(t *testing.T) {
	t.Parallel()

	// ${VAR} without a default causes an error when VAR is not resolved.
	// This is standard POSIX strict-mode behavior.
	// Use ${VAR:-} for optional vars that should be empty when unset,
	// or ${VAR:-fallback} for a non-empty fallback.
	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"path": "/var/${UNKNOWN_VAR_XYZ_STRICT}/config",
		})),
		WithEnvSubstMap(map[string]string{}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)
	assert.Contains(t, loadErr.Error(), "UNKNOWN_VAR_XYZ_STRICT")
}

func TestWithEnvSubst_UnknownVarWithEmptyDefault(t *testing.T) {
	t.Parallel()

	// Use ${VAR:-} to make a variable optional (expands to empty string
	// when the variable is not set).
	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"path": "/var/${OPTIONAL_VAR:-}/config",
		})),
		WithEnvSubstMap(map[string]string{}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	path, err := cfg.Get[string]("path")
	require.NoError(t, err)
	assert.Equal(t, "/var//config", path)
}

func TestWithEnvSubst_EmptyStringValue(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"val": "${VAR}",
		})),
		WithEnvSubstMap(map[string]string{"VAR": ""}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	val, err := cfg.Get[string]("val")
	require.NoError(t, err)
	assert.Equal(t, "", val)
}

func TestWithEnvSubst_NilMapFindsNothing(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"port": "${PORT:-3000}",
		})),
		WithEnvSubstMap(nil),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	port, err := cfg.Get[string]("port")
	require.NoError(t, err)
	assert.Equal(t, "3000", port)
}

func TestWithEnvSubst_WorksWithSchemaDefaults(t *testing.T) {
	t.Parallel()

	// Schema default provides the template; envsubst fills it in.
	schema := []byte(`{
		"type": "object",
		"properties": {
			"envfile": {"type": "string", "default": ".env.${NAME}"}
		}
	}`)

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{})),
		WithJSONSchema(schema),
		WithEnvSubstMap(map[string]string{
			"NAME": "production",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	envFile, err := cfg.Get[string]("envfile")
	require.NoError(t, err)
	assert.Equal(t, ".env.production", envFile)
}

func TestWithEnvSubst_PosixUppercase(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"region": "${REGION^^}",
		})),
		WithEnvSubstMap(map[string]string{
			"REGION": "eu-west-1",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	region, err := cfg.Get[string]("region")
	require.NoError(t, err)
	assert.Equal(t, "EU-WEST-1", region)
}

func TestWithEnvSubst_NonStringValuesPassThrough(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"port":    8080,
			"enabled": true,
			"ratio":   0.75,
			"nothing": nil,
			"name":    "${NAME}",
		})),
		WithEnvSubstMap(map[string]string{
			"NAME": "test",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	port, err := cfg.Get[int]("port")
	require.NoError(t, err)
	assert.Equal(t, 8080, port)
	enabled, err := cfg.Get[bool]("enabled")
	require.NoError(t, err)
	assert.True(t, enabled)
	ratio, err := cfg.Get[float64]("ratio")
	require.NoError(t, err)
	assert.InDelta(t, 0.75, ratio, 0.0001)
	_, nothingErr := cfg.Get[any]("nothing")
	require.Error(t, nothingErr)
	assert.ErrorIs(t, nothingErr, ErrKeyNotFound)

	name, err := cfg.Get[string]("name")
	require.NoError(t, err)
	assert.Equal(t, "test", name)
}

func TestWithEnvSubst_NonStringValuesInSlicePassThrough(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"mixed": []any{42, true, 3.14, nil, "${TAG}"},
		})),
		WithEnvSubstMap(map[string]string{
			"TAG": "latest",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	slice, err := cfg.Get[[]any]("mixed")
	require.NoError(t, err)
	require.Len(t, slice, 5)
	assert.Equal(t, 42, slice[0])
	assert.Equal(t, true, slice[1])
	assert.Equal(t, 3.14, slice[2])
	assert.Nil(t, slice[3])
	assert.Equal(t, "latest", slice[4])
}

func TestWithEnvSubst_ErrorPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		data    map[string]any
		wantVar string
		wantKey string
	}{
		{
			name:    "slice string element",
			data:    map[string]any{"hosts": []any{"ok.example.com", "${MISSING_SLICE_VAR}"}},
			wantVar: "MISSING_SLICE_VAR",
			wantKey: `key "hosts[1]"`,
		},
		{
			name: "nested map in slice",
			data: map[string]any{
				"items": []any{map[string]any{"dsn": "${MISSING_DSN_VAR}"}},
			},
			wantVar: "MISSING_DSN_VAR",
			wantKey: `key "items[0].dsn"`,
		},
		{
			name: "nested slice in slice",
			data: map[string]any{
				"matrix": []any{[]any{"${MISSING_MATRIX_VAR}"}},
			},
			wantVar: "MISSING_MATRIX_VAR",
			wantKey: `key "matrix[0][0]"`,
		},
		{
			name: "nested map in map",
			data: map[string]any{
				"db": map[string]any{"primary": map[string]any{"host": "${MISSING_DB_HOST}"}},
			},
			wantVar: "MISSING_DB_HOST",
			wantKey: `key "db.primary.host"`,
		},
		{
			name:    "slice in map",
			data:    map[string]any{"tags": []any{"${MISSING_TAG_VAR}"}},
			wantVar: "MISSING_TAG_VAR",
			wantKey: `key "tags[0]"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := New(
				WithSource(source.NewMap(tt.data)),
				WithEnvSubstMap(map[string]string{}),
			)
			require.NoError(t, err)

			loadErr := cfg.Load(context.Background())
			require.Error(t, loadErr)
			assert.Contains(t, loadErr.Error(), tt.wantVar)
			assert.Contains(t, loadErr.Error(), tt.wantKey)
		})
	}
}

func TestWithEnvSubst_ErrorWrappedAsConfigError(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"path": "${MISSING_CFG_ERR_VAR}",
		})),
		WithEnvSubstMap(map[string]string{}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)

	var ce *ConfigError
	require.ErrorAs(t, loadErr, &ce)
	assert.Equal(t, OpLoad, ce.Op)
	assert.Equal(t, "step[0]:transform", ce.Path)
	assert.Contains(t, ce.Err.Error(), "envsubst:")
	assert.Contains(t, ce.Err.Error(), `key "path"`)
	assert.Contains(t, ce.Err.Error(), "MISSING_CFG_ERR_VAR")
}

func TestWithEnvSubst_ErrorIndexWhenCombinedWithTransform(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"host": "${MISSING_COMBINED_VAR}",
		})),
		WithTransform(func(_ context.Context, _ *Configurable) error {
			return nil
		}),
		WithEnvSubstMap(map[string]string{}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)

	var ce *ConfigError
	require.ErrorAs(t, loadErr, &ce)
	assert.Equal(t, OpLoad, ce.Op)
	assert.Equal(t, "step[1]:transform", ce.Path)
}

func TestWithEnvSubst_EmptyMapInput(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{})),
		WithEnvSubstMap(map[string]string{"KEY": "val"}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))
}

func TestWithEnvSubst_EmptySliceInMap(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"items": []any{},
		})),
		WithEnvSubstMap(map[string]string{"KEY": "val"}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	slice, err := cfg.Get[[]any]("items")
	require.NoError(t, err)
	assert.Empty(t, slice)
}

func TestWithEnvSubst_OSReadsLiveEnv(t *testing.T) {
	t.Setenv("SYNTHRA_LIVE_ENVSUBST", "first")

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"val": "${SYNTHRA_LIVE_ENVSUBST}",
		})),
		WithEnvSubst(),
	)
	require.NoError(t, err)

	require.NoError(t, cfg.Load(context.Background()))
	val, err := cfg.Get[string]("val")
	require.NoError(t, err)
	assert.Equal(t, "first", val)

	// Change the env var and reload.
	t.Setenv("SYNTHRA_LIVE_ENVSUBST", "second")
	require.NoError(t, cfg.Load(context.Background()))
	val, err = cfg.Get[string]("val")
	require.NoError(t, err)
	assert.Equal(t, "second", val)
}

func TestWithEnvSubstFunc_Success(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"greeting": "hello ${NAME}",
		})),
		WithEnvSubstFunc(func(_ context.Context, _ *Configurable) (func(string) (string, bool), error) {
			return mapLookup(map[string]string{"NAME": "world"}), nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	greeting, err := cfg.Get[string]("greeting")
	require.NoError(t, err)
	assert.Equal(t, "hello world", greeting)
}

func TestWithEnvSubstFunc_CallbackError(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("lookup setup failed")

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"val": "${X}",
		})),
		WithEnvSubstFunc(func(_ context.Context, _ *Configurable) (func(string) (string, bool), error) {
			return nil, sentinel
		}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)
	assert.ErrorIs(t, loadErr, sentinel)

	var ce *ConfigError
	require.ErrorAs(t, loadErr, &ce)
	assert.Equal(t, OpLoad, ce.Op)
	assert.Equal(t, "step[0]:transform", ce.Path)
}

func TestWithEnvSubstFunc_CustomLookup(t *testing.T) {
	t.Setenv("REGION", "us-east-1")

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"cluster": "${REGION}-cluster",
		})),
		WithEnvSubstFunc(func(_ context.Context, _ *Configurable) (func(string) (string, bool), error) {
			defaults := map[string]string{"REGION": "eu-west-1"}
			return func(name string) (string, bool) {
				if v, ok := os.LookupEnv(name); ok {
					return v, true
				}
				v, ok := defaults[name]
				return v, ok
			}, nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	cluster, err := cfg.Get[string]("cluster")
	require.NoError(t, err)
	assert.Equal(t, "us-east-1-cluster", cluster)
}

func TestWithEnvSubstFunc_ReceivesCurrentValues(t *testing.T) {
	t.Parallel()

	var gotValues map[string]any

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"env":  "production",
			"host": "${HOST}",
		})),
		WithEnvSubstFunc(func(_ context.Context, v *Configurable) (func(string) (string, bool), error) {
			gotValues = v.Raw()
			return mapLookup(map[string]string{"HOST": "api.example.com"}), nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, cfg.Load(context.Background()))

	require.NotNil(t, gotValues)
	assert.Equal(t, "production", gotValues["env"])

	host, err := cfg.Get[string]("host")
	require.NoError(t, err)
	assert.Equal(t, "api.example.com", host)
}

func TestWithEnvSubstFunc_NilFuncErrors(t *testing.T) {
	t.Parallel()

	_, err := New(
		WithSource(source.NewMap(map[string]any{})),
		WithEnvSubstFunc(nil),
	)
	require.Error(t, err)

	var ce *ConfigError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, OpNew, ce.Op)
	assert.Equal(t, "WithEnvSubstFunc", ce.Path)
}

func TestWithEnvSubstFunc_NilLookupErrors(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"val": "${X}",
		})),
		WithEnvSubstFunc(func(_ context.Context, _ *Configurable) (func(string) (string, bool), error) {
			var lookup func(string) (string, bool)
			return lookup, nil
		}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)
	assert.Contains(t, loadErr.Error(), "lookup function is nil")
}

func TestWithEnvSubstFunc_ErrorWrappedAsConfigError(t *testing.T) {
	t.Parallel()

	cfg, err := New(
		WithSource(source.NewMap(map[string]any{
			"val": "${X}",
		})),
		WithEnvSubstFunc(func(_ context.Context, _ *Configurable) (func(string) (string, bool), error) {
			return nil, fmt.Errorf("setup: %w", errors.New("connection refused"))
		}),
	)
	require.NoError(t, err)

	loadErr := cfg.Load(context.Background())
	require.Error(t, loadErr)

	var ce *ConfigError
	require.ErrorAs(t, loadErr, &ce)
	assert.Equal(t, OpLoad, ce.Op)
	assert.Contains(t, ce.Err.Error(), "envsubst:")
	assert.Contains(t, ce.Err.Error(), "connection refused")
}
