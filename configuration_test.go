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
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func conf(m map[string]any) *Configuration { return &Configuration{m: m} }

func anyVal(t *testing.T, c *Configuration, path string) any {
	t.Helper()
	v, err := c.Get[any](path)
	require.NoError(t, err)
	return v
}

func TestConfiguration_Get_ExactMatch(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"port": 8080})
	assert.Equal(t, 8080, anyVal(t, s, "port"))
}

func TestConfiguration_Get_FoldMatch(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"apiVersion": "v1"})
	assert.Equal(t, "v1", anyVal(t, s, "apiversion"))
	assert.Equal(t, "v1", anyVal(t, s, "APIVERSION"))
}

func TestConfiguration_Get_Nested(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"db": map[string]any{"host": "localhost"}})
	assert.Equal(t, "localhost", anyVal(t, s, "db.host"))
}

func TestConfiguration_Has_MissingNestedThroughScalar(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"a": 1})
	assert.False(t, s.Has("a.missing"))
}

func TestConfiguration_Has_ExistingKey(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"host": "localhost"})
	assert.True(t, s.Has("host"))
	assert.True(t, s.Has("HOST"))
}

func TestConfiguration_Has_NestedKey(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"db": map[string]any{"port": 5432}})
	assert.True(t, s.Has("db.port"))
	assert.False(t, s.Has("db.missing"))
}

func TestConfiguration_Has_NestedNonMapIntermediate(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"a": "scalar"})
	assert.False(t, s.Has("a.b"))
}

func TestConfiguration_Has_MissingKey(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"host": "localhost"})
	assert.False(t, s.Has("missing"))
}

func TestConfiguration_StoredNil(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{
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
			assert.False(t, s.Has(tt.path))
			_, err := s.Get[string](tt.path)
			require.ErrorIs(t, err, ErrKeyNotFound)
			assert.Equal(t, "fallback", s.GetOr(tt.path, "fallback"))
			if tt.wantInKeys {
				assert.Contains(t, s.Keys(), tt.path)
			}
		})
	}
}

func TestConfiguration_Has_ZeroValue(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{
		"debug": false,
		"port":  0,
		"name":  "",
	})
	tests := []struct {
		name  string
		path  string
		get   func(*Configuration) (any, error)
		getOr func(*Configuration) any
		want  any
	}{
		{
			name:  "bool false",
			path:  "debug",
			get:   func(c *Configuration) (any, error) { return c.Get[bool]("debug") },
			getOr: func(c *Configuration) any { return c.GetOr("debug", true) },
			want:  false,
		},
		{
			name:  "int zero",
			path:  "port",
			get:   func(c *Configuration) (any, error) { return c.Get[int]("port") },
			getOr: func(c *Configuration) any { return c.GetOr("port", 9090) },
			want:  0,
		},
		{
			name:  "empty string",
			path:  "name",
			get:   func(c *Configuration) (any, error) { return c.Get[string]("name") },
			getOr: func(c *Configuration) any { return c.GetOr("name", "fallback") },
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.True(t, s.Has(tt.path))
			got, err := tt.get(s)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.want, tt.getOr(s))
		})
	}
}

func TestConfiguration_EmptyPath(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"foo": "bar"})
	tests := []struct {
		name string
		get  func(*Configuration) (any, error)
	}{
		{"any", func(c *Configuration) (any, error) { return c.Get[any]("") }},
		{"string", func(c *Configuration) (any, error) { return c.Get[string]("") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.False(t, s.Has(""))
			_, err := tt.get(s)
			require.ErrorIs(t, err, ErrKeyNotFound)
			ce, isConfigErr := errors.AsType[*ConfigError](err)
			assert.False(t, isConfigErr)
			assert.Nil(t, ce)
		})
	}
}

func TestConfiguration_Get_MissingIsKeyNotFound(t *testing.T) {
	t.Parallel()
	c := conf(map[string]any{"foo": "bar"})
	tests := []struct {
		name string
		get  func(*Configuration) (any, error)
	}{
		{"missing", func(c *Configuration) (any, error) { return c.Get[int]("missing") }},
		{"empty path", func(c *Configuration) (any, error) { return c.Get[string]("") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.get(c)
			require.ErrorIs(t, err, ErrKeyNotFound)
			ce, isConfigErr := errors.AsType[*ConfigError](err)
			assert.False(t, isConfigErr)
			assert.Nil(t, ce)
		})
	}
}

func TestConfiguration_Get_ConversionIsConfigError(t *testing.T) {
	t.Parallel()
	c := conf(map[string]any{"nested": map[string]any{"a": 1}})
	tests := []struct {
		name string
		get  func(*Configuration) (any, error)
	}{
		{"int from map", func(c *Configuration) (any, error) { return c.Get[int]("nested") }},
		{"bool from map", func(c *Configuration) (any, error) { return c.Get[bool]("nested") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.get(c)
			ce, ok := errors.AsType[*ConfigError](err)
			require.True(t, ok)
			assert.Equal(t, OpGet, ce.Op)
		})
	}
}

func TestConfiguration_GetOr_UnknownType(t *testing.T) {
	t.Parallel()
	type myType struct{ X int }
	s := conf(map[string]any{"key": "value", "port": "9090"})
	tests := []struct {
		name string
		get  func(*Configuration) any
		want any
	}{
		{
			name: "unknown T uses def",
			get:  func(c *Configuration) any { return c.GetOr("key", myType{X: 1}) },
			want: myType{X: 1},
		},
		{
			name: "known T converts",
			get:  func(c *Configuration) any { return c.GetOr("port", 8080) },
			want: 9090,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.get(s))
		})
	}
}

func TestConfiguration_Keys(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"b": 2, "a": 1})
	keys := s.Keys()
	sort.Strings(keys)
	assert.Equal(t, []string{"a", "b"}, keys)
}

func TestConfiguration_Keys_Empty(t *testing.T) {
	t.Parallel()
	s := emptyConfiguration()
	assert.Empty(t, s.Keys())
}

func TestConfiguration_Raw_IsClone(t *testing.T) {
	t.Parallel()
	s := conf(map[string]any{"x": 1})
	raw := s.Raw()
	assert.Equal(t, 1, raw["x"])
	raw["x"] = 99
	assert.Equal(t, 1, anyVal(t, s, "x"), "Raw must return a clone; mutation must not affect Configuration")
}

func TestConfiguration_Get(t *testing.T) {
	t.Parallel()

	ts := time.Date(2023, 6, 15, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		conf map[string]any
		get  func(*Configuration) (any, error)
		want any
	}{
		{
			name: "string",
			conf: map[string]any{"msg": "hello"},
			get:  func(c *Configuration) (any, error) { return c.Get[string]("msg") },
			want: "hello",
		},
		{
			name: "int",
			conf: map[string]any{"port": 8080},
			get:  func(c *Configuration) (any, error) { return c.Get[int]("port") },
			want: 8080,
		},
		{
			name: "int64",
			conf: map[string]any{"big": int64(1e12)},
			get:  func(c *Configuration) (any, error) { return c.Get[int64]("big") },
			want: int64(1e12),
		},
		{
			name: "float64",
			conf: map[string]any{"rate": 0.75},
			get:  func(c *Configuration) (any, error) { return c.Get[float64]("rate") },
			want: 0.75,
		},
		{
			name: "bool",
			conf: map[string]any{"debug": true},
			get:  func(c *Configuration) (any, error) { return c.Get[bool]("debug") },
			want: true,
		},
		{
			name: "duration",
			conf: map[string]any{"timeout": "5s"},
			get:  func(c *Configuration) (any, error) { return c.Get[time.Duration]("timeout") },
			want: 5 * time.Second,
		},
		{
			name: "time",
			conf: map[string]any{"ts": "2023-06-15T10:00:00Z"},
			get:  func(c *Configuration) (any, error) { return c.Get[time.Time]("ts") },
			want: ts,
		},
		{
			name: "string slice",
			conf: map[string]any{"tags": []any{"a", "b"}},
			get:  func(c *Configuration) (any, error) { return c.Get[[]string]("tags") },
			want: []string{"a", "b"},
		},
		{
			name: "int slice",
			conf: map[string]any{"ports": []any{80, 443}},
			get:  func(c *Configuration) (any, error) { return c.Get[[]int]("ports") },
			want: []int{80, 443},
		},
		{
			name: "string map",
			conf: map[string]any{"labels": map[string]any{"env": "prod"}},
			get:  func(c *Configuration) (any, error) { return c.Get[map[string]any]("labels") },
			want: map[string]any{"env": "prod"},
		},
		{
			name: "string map string",
			conf: map[string]any{"meta": map[string]any{"k": "v"}},
			get:  func(c *Configuration) (any, error) { return c.Get[map[string]string]("meta") },
			want: map[string]string{"k": "v"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := tt.get(conf(tt.conf))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConfiguration_Get_Missing(t *testing.T) {
	t.Parallel()

	c := emptyConfiguration()
	tests := []struct {
		name string
		get  func(*Configuration) (any, error)
	}{
		{"string", func(c *Configuration) (any, error) { return c.Get[string]("nope") }},
		{"int", func(c *Configuration) (any, error) { return c.Get[int]("port") }},
		{"int64", func(c *Configuration) (any, error) { return c.Get[int64]("big") }},
		{"float64", func(c *Configuration) (any, error) { return c.Get[float64]("rate") }},
		{"bool", func(c *Configuration) (any, error) { return c.Get[bool]("debug") }},
		{"duration", func(c *Configuration) (any, error) { return c.Get[time.Duration]("timeout") }},
		{"time", func(c *Configuration) (any, error) { return c.Get[time.Time]("ts") }},
		{"string slice", func(c *Configuration) (any, error) { return c.Get[[]string]("tags") }},
		{"int slice", func(c *Configuration) (any, error) { return c.Get[[]int]("ports") }},
		{"string map", func(c *Configuration) (any, error) { return c.Get[map[string]any]("labels") }},
		{"string map string", func(c *Configuration) (any, error) { return c.Get[map[string]string]("meta") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.get(c)
			require.ErrorIs(t, err, ErrKeyNotFound)
		})
	}
}

func TestConfiguration_GetOr(t *testing.T) {
	t.Parallel()

	ts := time.Date(2023, 6, 15, 10, 0, 0, 0, time.UTC)
	defTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		conf map[string]any
		get  func(*Configuration) any
		want any
	}{
		{
			name: "string",
			conf: map[string]any{"msg": "hello"},
			get:  func(c *Configuration) any { return c.GetOr("msg", "default") },
			want: "hello",
		},
		{
			name: "int",
			conf: map[string]any{"port": 8080},
			get:  func(c *Configuration) any { return c.GetOr("port", 9090) },
			want: 8080,
		},
		{
			name: "int64",
			conf: map[string]any{"n": int64(42)},
			get:  func(c *Configuration) any { return c.GetOr("n", int64(0)) },
			want: int64(42),
		},
		{
			name: "float64",
			conf: map[string]any{"rate": 0.5},
			get:  func(c *Configuration) any { return c.GetOr("rate", 1.0) },
			want: 0.5,
		},
		{
			name: "bool",
			conf: map[string]any{"debug": false},
			get:  func(c *Configuration) any { return c.GetOr("debug", true) },
			want: false,
		},
		{
			name: "duration",
			conf: map[string]any{"timeout": "10s"},
			get:  func(c *Configuration) any { return c.GetOr("timeout", time.Minute) },
			want: 10 * time.Second,
		},
		{
			name: "time",
			conf: map[string]any{"ts": "2023-06-15T10:00:00Z"},
			get:  func(c *Configuration) any { return c.GetOr("ts", defTime) },
			want: ts,
		},
		{
			name: "string slice",
			conf: map[string]any{"tags": []any{"x"}},
			get:  func(c *Configuration) any { return c.GetOr[[]string]("tags", nil) },
			want: []string{"x"},
		},
		{
			name: "int slice",
			conf: map[string]any{"ports": []any{8080}},
			get:  func(c *Configuration) any { return c.GetOr[[]int]("ports", nil) },
			want: []int{8080},
		},
		{
			name: "string map",
			conf: map[string]any{"m": map[string]any{"a": "b"}},
			get:  func(c *Configuration) any { return c.GetOr[map[string]any]("m", nil) },
			want: map[string]any{"a": "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.get(conf(tt.conf)))
		})
	}
}

func TestConfiguration_GetOr_Default(t *testing.T) {
	t.Parallel()

	c := emptyConfiguration()
	defTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	defMap := map[string]any{"x": "y"}
	tests := []struct {
		name string
		get  func(*Configuration) any
		want any
	}{
		{"string", func(c *Configuration) any { return c.GetOr("missing", "default") }, "default"},
		{"int", func(c *Configuration) any { return c.GetOr("missing", 9090) }, 9090},
		{"int64", func(c *Configuration) any { return c.GetOr("missing", int64(99)) }, int64(99)},
		{"float64", func(c *Configuration) any { return c.GetOr("missing", 1.0) }, 1.0},
		{"bool", func(c *Configuration) any { return c.GetOr("missing", true) }, true},
		{"duration", func(c *Configuration) any { return c.GetOr("missing", time.Minute) }, time.Minute},
		{"time", func(c *Configuration) any { return c.GetOr("missing", defTime) }, defTime},
		{"string slice", func(c *Configuration) any { return c.GetOr("missing", []string{"default"}) }, []string{"default"}},
		{"int slice", func(c *Configuration) any { return c.GetOr("missing", []int{3000}) }, []int{3000}},
		{"string map", func(c *Configuration) any { return c.GetOr("missing", defMap) }, defMap},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.get(c))
		})
	}
}

func TestConfiguration_NilReceiver(t *testing.T) {
	t.Parallel()

	var s *Configuration
	path := "any.key"

	assert.False(t, s.Has(path))
	assert.Nil(t, s.Keys())
	assert.Nil(t, s.Raw())
	assert.Equal(t, 0, s.SliceLen(path))
}

func TestConfiguration_NilReceiver_Get(t *testing.T) {
	t.Parallel()

	var s *Configuration
	path := "any.key"
	tests := []struct {
		name string
		get  func(*Configuration) (any, error)
	}{
		{"string", func(c *Configuration) (any, error) { return c.Get[string](path) }},
		{"int", func(c *Configuration) (any, error) { return c.Get[int](path) }},
		{"int64", func(c *Configuration) (any, error) { return c.Get[int64](path) }},
		{"float64", func(c *Configuration) (any, error) { return c.Get[float64](path) }},
		{"bool", func(c *Configuration) (any, error) { return c.Get[bool](path) }},
		{"duration", func(c *Configuration) (any, error) { return c.Get[time.Duration](path) }},
		{"time", func(c *Configuration) (any, error) { return c.Get[time.Time](path) }},
		{"string slice", func(c *Configuration) (any, error) { return c.Get[[]string](path) }},
		{"int slice", func(c *Configuration) (any, error) { return c.Get[[]int](path) }},
		{"string map", func(c *Configuration) (any, error) { return c.Get[map[string]any](path) }},
		{"string map string", func(c *Configuration) (any, error) { return c.Get[map[string]string](path) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.get(s)
			require.ErrorIs(t, err, ErrNilConfig)
		})
	}
}

func TestConfiguration_NilReceiver_GetOr(t *testing.T) {
	t.Parallel()

	var s *Configuration
	path := "any.key"
	defTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	defMap := map[string]any{"k": "v"}
	tests := []struct {
		name string
		get  func(*Configuration) any
		want any
	}{
		{"string", func(c *Configuration) any { return c.GetOr(path, "def") }, "def"},
		{"int", func(c *Configuration) any { return c.GetOr(path, 1) }, 1},
		{"int64", func(c *Configuration) any { return c.GetOr(path, int64(2)) }, int64(2)},
		{"float64", func(c *Configuration) any { return c.GetOr(path, 3.0) }, 3.0},
		{"bool", func(c *Configuration) any { return c.GetOr(path, true) }, true},
		{"duration", func(c *Configuration) any { return c.GetOr(path, time.Second) }, time.Second},
		{"time", func(c *Configuration) any { return c.GetOr(path, defTime) }, defTime},
		{"string slice", func(c *Configuration) any { return c.GetOr(path, []string{"a"}) }, []string{"a"}},
		{"int slice", func(c *Configuration) any { return c.GetOr(path, []int{4}) }, []int{4}},
		{"string map", func(c *Configuration) any { return c.GetOr(path, defMap) }, defMap},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.get(s))
		})
	}
}
