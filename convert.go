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
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cast"
)

// errCannotConvert marks a T that [github.com/spf13/cast] does not handle.
var errCannotConvert = errors.New("cannot convert")

// convertToTypeE converts val to T using the error-returning cast helpers.
// Unknown T returns an error wrapping [errCannotConvert].
func convertToTypeE[T any](val any) (T, error) {
	var zero T
	var result any
	var err error

	switch any(zero).(type) {
	case string:
		result, err = cast.ToStringE(val)
	case int:
		result, err = cast.ToIntE(val)
	case int64:
		result, err = cast.ToInt64E(val)
	case int32:
		result, err = cast.ToInt32E(val)
	case int16:
		result, err = cast.ToInt16E(val)
	case int8:
		result, err = cast.ToInt8E(val)
	case uint:
		result, err = cast.ToUintE(val)
	case uint64:
		result, err = cast.ToUint64E(val)
	case uint32:
		result, err = cast.ToUint32E(val)
	case uint16:
		result, err = cast.ToUint16E(val)
	case uint8:
		result, err = cast.ToUint8E(val)
	case float64:
		result, err = cast.ToFloat64E(val)
	case float32:
		result, err = cast.ToFloat32E(val)
	case bool:
		result, err = cast.ToBoolE(val)
	case []string:
		result, err = cast.ToStringSliceE(val)
	case []int:
		result, err = cast.ToIntSliceE(val)
	case map[string]any:
		result, err = cast.ToStringMapE(val)
	case map[string]string:
		result, err = cast.ToStringMapStringE(val)
	case map[string][]string:
		result, err = cast.ToStringMapStringSliceE(val)
	case time.Duration:
		result, err = cast.ToDurationE(val)
	case time.Time:
		result, err = cast.ToTimeE(val)
	default:
		return zero, fmt.Errorf("%w to %T", errCannotConvert, zero)
	}
	if err != nil {
		return zero, err
	}
	typed, ok := result.(T)
	if !ok {
		return zero, fmt.Errorf("%w to %T", errCannotConvert, zero)
	}
	return typed, nil
}

// convertToType converts val to T using [convertToTypeE].
// A cast-supported T that cannot be coerced still returns the cast zero
// and ok=true. Unknown T returns ok=false.
func convertToType[T any](val any) (T, bool) {
	var zero T
	converted, err := convertToTypeE[T](val)
	if err == nil {
		return converted, true
	}
	if errors.Is(err, errCannotConvert) {
		return zero, false
	}
	return zero, true
}
