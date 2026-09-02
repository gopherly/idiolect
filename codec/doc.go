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

// Package codec encodes and decodes configuration data.
//
// [Encoder] and [Decoder] convert between JSON, YAML, TOML, and similar
// formats and Go values. Built-in codecs are package-level values:
// [JSON], [YAML], [TOML], and [EnvVar].
//
// # Built-in codecs
//
//   - [JSON]
//   - [YAML]
//   - [TOML]
//   - [EnvVar]
//
// # Custom codecs
//
// Implement [Codec] (or [Decoder] alone when you only load) and pass the
// value to [gopherly.dev/synthra.WithFileAs],
// [gopherly.dev/synthra.WithFileFS], [gopherly.dev/synthra.WithFileFSAs],
// [gopherly.dev/synthra.WithContent],
// [gopherly.dev/synthra/source.NewFile], or
// [gopherly.dev/synthra/source.NewFileFS].
//
// Example with an explicit decoder and no file extension:
//
//	cfg, err := synthra.New(
//	    synthra.WithFileAs("settings.dat", myCodec),
//	)
//
// where myCodec implements [Codec].
//
// # Scalar decoders
//
// Parse a single value into a map key:
//
//	decoder := codec.ParseInt("port")
//	var m map[string]any
//	decoder.Decode([]byte("8080"), &m)  // m["port"] is int(8080)
//
// Parsers include ParseBool, ParseString, ParseInt, ParseUint,
// ParseFloat, ParseDuration, ParseTime, and ParseAs for custom types.
package codec
