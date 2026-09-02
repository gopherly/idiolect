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
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigurable_Get_ExactMatch(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"port": 8080})
	assert.Equal(t, 8080, anyVal(t, &v.Configuration, "port"))
}

func TestConfigurable_Get_FoldMatch(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"apiVersion": "v1"})
	assert.Equal(t, "v1", anyVal(t, &v.Configuration, "apiversion"))
	assert.Equal(t, "v1", anyVal(t, &v.Configuration, "APIVERSION"))
	assert.Equal(t, "v1", anyVal(t, &v.Configuration, "ApiVersion"))
}

func TestConfigurable_Get_NestedExact(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{
		"server": map[string]any{"port": 9090},
	})
	assert.Equal(t, 9090, anyVal(t, &v.Configuration, "server.port"))
}

func TestConfigurable_Get_NestedFoldMatch(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{
		"Server": map[string]any{"Port": 9090},
	})
	assert.Equal(t, 9090, anyVal(t, &v.Configuration, "server.port"))
}

func TestConfigurable_Get_MissingKey(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"foo": "bar"})
	assert.False(t, v.Has("missing"))
	assert.False(t, v.Has("foo.missing"))
	assert.False(t, v.Has("missing.nested"))
}

func TestConfigurable_Get_LiteralDotKey(t *testing.T) {
	t.Parallel()
	// A key that literally contains a dot takes precedence over traversal.
	v := newConfigurable(map[string]any{"a.b": "literal"})
	assert.Equal(t, "literal", anyVal(t, &v.Configuration, "a.b"))
}

func TestConfigurable_Get_EmptyValues(t *testing.T) {
	t.Parallel()
	v := newConfigurable(nil)
	assert.False(t, v.Has("anything"))
}

func TestConfigurable_Has_ExistingKey(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"host": "localhost"})
	assert.True(t, v.Has("host"))
	assert.True(t, v.Has("HOST"))
}

func TestConfigurable_Has_MissingKey(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"host": "localhost"})
	assert.False(t, v.Has("port"))
}

func TestConfigurable_StoredNil(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{
		"empty": nil,
		"db":    map[string]any{"host": nil},
	})
	tests := []struct {
		name       string
		path       string
		wantInKeys bool
	}{
		{"top-level nil", "empty", true},
		{"nested nil", "db.host", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.False(t, v.Has(tt.path))
			_, err := v.Get[string](tt.path)
			require.ErrorIs(t, err, ErrKeyNotFound)
			assert.Equal(t, "fallback", v.GetOr(tt.path, "fallback"))
			if tt.wantInKeys {
				assert.Contains(t, v.Keys(), tt.path)
			}
		})
	}
}

func TestConfigurable_Has_NestedKey(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{
		"db": map[string]any{"name": "prod"},
	})
	assert.True(t, v.Has("db.name"))
	assert.True(t, v.Has("DB.NAME"))
	assert.False(t, v.Has("db.missing"))
}

func TestConfigurable_Set_TopLevelNew(t *testing.T) {
	t.Parallel()
	v := newConfigurable(nil)
	require.NoError(t, v.Set("port", 8080))
	assert.Equal(t, 8080, anyVal(t, &v.Configuration, "port"))
}

func TestConfigurable_Set_TopLevelOverwrite(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"port": 8080})
	require.NoError(t, v.Set("PORT", 9090))
	// Key casing is preserved as-is for the matching key.
	assert.Equal(t, 9090, anyVal(t, &v.Configuration, "port"))
}

func TestConfigurable_Set_CreatesIntermediateMaps(t *testing.T) {
	t.Parallel()
	v := newConfigurable(nil)
	require.NoError(t, v.Set("server.port", 1234))
	assert.Equal(t, 1234, anyVal(t, &v.Configuration, "server.port"))
}

func TestConfigurable_Set_ErrorOnNonMapIntermediate(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"server": "not-a-map"})
	err := v.Set("server.port", 8080)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "server")
}

func TestConfigurable_Set_ThenGetViaDifferentCase(t *testing.T) {
	t.Parallel()
	v := newConfigurable(nil)
	require.NoError(t, v.Set("LogLevel", "info"))
	assert.Equal(t, "info", anyVal(t, &v.Configuration, "loglevel"))
	assert.Equal(t, "info", anyVal(t, &v.Configuration, "LOGLEVEL"))
}

func TestConfigurable_Delete_MissingKey(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"foo": "bar"})
	assert.False(t, v.Delete("missing"))
}

func TestConfigurable_Delete_ExistingKey(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"foo": "bar"})
	assert.True(t, v.Delete("foo"))
	assert.False(t, v.Has("foo"))
}

func TestConfigurable_Delete_FoldMatch(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"apiVersion": "v1"})
	assert.True(t, v.Delete("apiversion"))
	assert.False(t, v.Has("apiVersion"))
}

func TestConfigurable_Delete_NestedKey(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{
		"db": map[string]any{"host": "localhost", "port": 5432},
	})
	assert.True(t, v.Delete("db.port"))
	assert.False(t, v.Has("db.port"))
	assert.Equal(t, "localhost", anyVal(t, &v.Configuration, "db.host"))
}

func TestConfigurable_Keys_TopLevel(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"apiVersion": "v1", "port": 8080})
	keys := v.Keys()
	sort.Strings(keys)
	assert.Equal(t, []string{"apiVersion", "port"}, keys)
}

func TestConfigurable_Keys_Empty(t *testing.T) {
	t.Parallel()
	v := newConfigurable(nil)
	assert.Empty(t, v.Keys())
}

func TestConfigurable_Walk_VisitsAllNodes(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{
		"a": map[string]any{
			"b": 1,
			"c": []any{"x", "y"},
		},
	})

	var visited []string
	v.Walk(func(path string, _ any) (any, bool) {
		visited = append(visited, path)
		return nil, false
	})

	sort.Strings(visited)
	assert.Contains(t, visited, "a")
	assert.Contains(t, visited, "a.b")
	assert.Contains(t, visited, "a.c")
	assert.Contains(t, visited, "a.c[0]")
	assert.Contains(t, visited, "a.c[1]")
}

func TestConfigurable_Walk_ReplacesValue(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"level": "DEBUG"})
	v.Walk(func(_ string, val any) (any, bool) {
		if s, ok := val.(string); ok {
			return s + "-replaced", true
		}
		return nil, false
	})
	assert.Equal(t, "DEBUG-replaced", anyVal(t, &v.Configuration, "level"))
}

func TestConfigurable_Walk_SliceIndexFormat(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{
		"items": []any{
			map[string]any{"name": "first"},
			map[string]any{"name": "second"},
		},
	})

	var nestedPaths []string
	v.Walk(func(path string, _ any) (any, bool) {
		nestedPaths = append(nestedPaths, path)
		return nil, false
	})

	assert.Contains(t, nestedPaths, "items[0]")
	assert.Contains(t, nestedPaths, "items[0].name")
	assert.Contains(t, nestedPaths, "items[1]")
	assert.Contains(t, nestedPaths, "items[1].name")
}

func TestConfigurable_Raw_ReturnsSameMap(t *testing.T) {
	t.Parallel()
	m := map[string]any{"x": 1}
	v := newConfigurable(m)
	assert.Equal(t, m, v.Raw())
}

func TestConfigurable_Raw_MutationsVisibleThroughGet(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"a": 1})
	v.Raw()["b"] = 2
	assert.Equal(t, 2, anyVal(t, &v.Configuration, "b"))
}

func TestConfigurable_Set_VisibleThroughRaw(t *testing.T) {
	t.Parallel()
	v := newConfigurable(nil)
	require.NoError(t, v.Set("key", "val"))
	assert.Equal(t, "val", v.Raw()["key"])
}

func TestConfigurable_Get(t *testing.T) {
	t.Parallel()

	ts := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		conf map[string]any
		get  func(*Configurable) (any, error)
		want any
	}{
		{
			name: "string",
			conf: map[string]any{"msg": "hello"},
			get:  func(c *Configurable) (any, error) { return c.Get[string]("msg") },
			want: "hello",
		},
		{
			name: "int from string",
			conf: map[string]any{"port": "8080"},
			get:  func(c *Configurable) (any, error) { return c.Get[int]("port") },
			want: 8080,
		},
		{
			name: "int64",
			conf: map[string]any{"big": int64(1e12)},
			get:  func(c *Configurable) (any, error) { return c.Get[int64]("big") },
			want: int64(1e12),
		},
		{
			name: "float64",
			conf: map[string]any{"ratio": 0.5},
			get:  func(c *Configurable) (any, error) { return c.Get[float64]("ratio") },
			want: 0.5,
		},
		{
			name: "bool",
			conf: map[string]any{"debug": true},
			get:  func(c *Configurable) (any, error) { return c.Get[bool]("debug") },
			want: true,
		},
		{
			name: "duration",
			conf: map[string]any{"timeout": "30s"},
			get:  func(c *Configurable) (any, error) { return c.Get[time.Duration]("timeout") },
			want: 30 * time.Second,
		},
		{
			name: "time",
			conf: map[string]any{"ts": "2023-01-01T12:00:00Z"},
			get:  func(c *Configurable) (any, error) { return c.Get[time.Time]("ts") },
			want: ts,
		},
		{
			name: "string slice",
			conf: map[string]any{"tags": []any{"a", "b", "c"}},
			get:  func(c *Configurable) (any, error) { return c.Get[[]string]("tags") },
			want: []string{"a", "b", "c"},
		},
		{
			name: "int slice",
			conf: map[string]any{"ports": []any{80, 443, 8080}},
			get:  func(c *Configurable) (any, error) { return c.Get[[]int]("ports") },
			want: []int{80, 443, 8080},
		},
		{
			name: "string map string",
			conf: map[string]any{"labels": map[string]any{"env": "prod", "region": "eu"}},
			get:  func(c *Configurable) (any, error) { return c.Get[map[string]string]("labels") },
			want: map[string]string{"env": "prod", "region": "eu"},
		},
		{
			name: "string map",
			conf: map[string]any{"labels": map[string]any{"env": "prod"}},
			get:  func(c *Configurable) (any, error) { return c.Get[map[string]any]("labels") },
			want: map[string]any{"env": "prod"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := tt.get(newConfigurable(tt.conf))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConfigurable_Get_Missing(t *testing.T) {
	t.Parallel()

	v := newConfigurable(nil)
	tests := []struct {
		name string
		get  func(*Configurable) (any, error)
	}{
		{"string", func(c *Configurable) (any, error) { return c.Get[string]("missing") }},
		{"int", func(c *Configurable) (any, error) { return c.Get[int]("missing") }},
		{"int64", func(c *Configurable) (any, error) { return c.Get[int64]("missing") }},
		{"float64", func(c *Configurable) (any, error) { return c.Get[float64]("missing") }},
		{"bool", func(c *Configurable) (any, error) { return c.Get[bool]("missing") }},
		{"duration", func(c *Configurable) (any, error) { return c.Get[time.Duration]("missing") }},
		{"time", func(c *Configurable) (any, error) { return c.Get[time.Time]("missing") }},
		{"string slice", func(c *Configurable) (any, error) { return c.Get[[]string]("missing") }},
		{"int slice", func(c *Configurable) (any, error) { return c.Get[[]int]("missing") }},
		{"string map", func(c *Configurable) (any, error) { return c.Get[map[string]any]("missing") }},
		{"string map string", func(c *Configurable) (any, error) { return c.Get[map[string]string]("missing") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.get(v)
			require.ErrorIs(t, err, ErrKeyNotFound)
		})
	}
}

func TestConfigurable_Get_WrongType(t *testing.T) {
	t.Parallel()

	v := newConfigurable(map[string]any{"nested": map[string]any{"a": 1}})
	tests := []struct {
		name string
		get  func(*Configurable) (any, error)
	}{
		{"int", func(c *Configurable) (any, error) { return c.Get[int]("nested") }},
		{"bool", func(c *Configurable) (any, error) { return c.Get[bool]("nested") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.get(v)
			require.Error(t, err)
		})
	}
}

func TestConfigurable_GetOr(t *testing.T) {
	t.Parallel()

	ts := time.Date(2023, 6, 15, 10, 0, 0, 0, time.UTC)
	defTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		conf map[string]any
		get  func(*Configurable) any
		want any
	}{
		{
			name: "int",
			conf: map[string]any{"port": 3000},
			get:  func(c *Configurable) any { return c.GetOr("port", 9090) },
			want: 3000,
		},
		{
			name: "int64",
			conf: map[string]any{"n": int64(42)},
			get:  func(c *Configurable) any { return c.GetOr("n", int64(0)) },
			want: int64(42),
		},
		{
			name: "float64",
			conf: map[string]any{"r": 0.25},
			get:  func(c *Configurable) any { return c.GetOr("r", 1.0) },
			want: 0.25,
		},
		{
			name: "bool",
			conf: map[string]any{"flag": false},
			get:  func(c *Configurable) any { return c.GetOr("flag", true) },
			want: false,
		},
		{
			name: "duration",
			conf: map[string]any{"ttl": "2m"},
			get:  func(c *Configurable) any { return c.GetOr("ttl", time.Hour) },
			want: 2 * time.Minute,
		},
		{
			name: "time",
			conf: map[string]any{"ts": "2023-06-15T10:00:00Z"},
			get:  func(c *Configurable) any { return c.GetOr("ts", defTime) },
			want: ts,
		},
		{
			name: "string slice",
			conf: map[string]any{"tags": []any{"x", "y"}},
			get:  func(c *Configurable) any { return c.GetOr[[]string]("tags", nil) },
			want: []string{"x", "y"},
		},
		{
			name: "int slice",
			conf: map[string]any{"ports": []any{80, 443}},
			get:  func(c *Configurable) any { return c.GetOr[[]int]("ports", nil) },
			want: []int{80, 443},
		},
		{
			name: "string map",
			conf: map[string]any{"m": map[string]any{"a": "b"}},
			get:  func(c *Configurable) any { return c.GetOr[map[string]any]("m", nil) },
			want: map[string]any{"a": "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.get(newConfigurable(tt.conf)))
		})
	}
}

func TestConfigurable_GetOr_Default(t *testing.T) {
	t.Parallel()

	v := newConfigurable(nil)
	defTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	defMap := map[string]any{"x": "y"}
	tests := []struct {
		name string
		get  func(*Configurable) any
		want any
	}{
		{"string", func(c *Configurable) any { return c.GetOr("missing", "default") }, "default"},
		{"int", func(c *Configurable) any { return c.GetOr("missing", 9090) }, 9090},
		{"int64", func(c *Configurable) any { return c.GetOr("missing", int64(99)) }, int64(99)},
		{"float64", func(c *Configurable) any { return c.GetOr("missing", 1.5) }, 1.5},
		{"bool", func(c *Configurable) any { return c.GetOr("missing", true) }, true},
		{"duration", func(c *Configurable) any { return c.GetOr("missing", time.Minute) }, time.Minute},
		{"time", func(c *Configurable) any { return c.GetOr("missing", defTime) }, defTime},
		{"string slice", func(c *Configurable) any { return c.GetOr("missing", []string{"a"}) }, []string{"a"}},
		{"int slice", func(c *Configurable) any { return c.GetOr("missing", []int{1, 2}) }, []int{1, 2}},
		{"string map", func(c *Configurable) any { return c.GetOr("missing", defMap) }, defMap},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.get(v))
		})
	}
}

func TestConfigurable_Has_LiteralDotKey(t *testing.T) {
	t.Parallel()
	// A key that literally contains a dot must be found by Has, exercising the
	// top-level findKeyFold hit before dot-traversal is attempted.
	v := newConfigurable(map[string]any{"a.b": "literal"})
	assert.True(t, v.Has("a.b"))
}

func TestConfigurable_Has_NestedMissingIntermediate(t *testing.T) {
	t.Parallel()
	// Multi-segment path where the first intermediate segment does not exist
	// at all, exercising the k=="" early-return inside the traversal loop.
	v := newConfigurable(map[string]any{"other": "val"})
	assert.False(t, v.Has("nonexistent.sub"))
}

func TestConfigurable_Has_NestedNonMapIntermediate(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"a": "scalar-not-map"})
	assert.False(t, v.Has("a.b"))
}

func TestConfigurable_Delete_NestedMissingIntermediate(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"other": "val"})
	assert.False(t, v.Delete("missing.key"))
}

func TestConfigurable_Delete_NestedMissingFinalKey(t *testing.T) {
	t.Parallel()
	// Intermediate map exists but the final key does not.
	v := newConfigurable(map[string]any{"db": map[string]any{"host": "localhost"}})
	assert.False(t, v.Delete("db.nonexistent"))
}

func TestConfigurable_Delete_NestedNonMapIntermediate(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"a": "scalar"})
	assert.False(t, v.Delete("a.b"))
}

func TestConfigurable_Walk_ReplacesSliceElement(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{"tags": []any{"old"}})
	v.Walk(func(path string, val any) (any, bool) {
		if path == "tags[0]" {
			return "new", true
		}
		return nil, false
	})
	got, err := v.Get[[]string]("tags")
	require.NoError(t, err)
	assert.Equal(t, []string{"new"}, got)
}

func TestConfigurable_Walk_NestedSliceInSlice(t *testing.T) {
	t.Parallel()
	v := newConfigurable(map[string]any{
		"matrix": []any{
			[]any{1, 2},
			[]any{3, 4},
		},
	})
	var paths []string
	v.Walk(func(path string, _ any) (any, bool) {
		paths = append(paths, path)
		return nil, false
	})
	assert.Contains(t, paths, "matrix[0]")
	assert.Contains(t, paths, "matrix[0][0]")
	assert.Contains(t, paths, "matrix[1][1]")
}
