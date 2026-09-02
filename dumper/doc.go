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

// Package dumper writes configuration to a destination such as a file.
//
// Types implement [gopherly.dev/synthra.Dumper] for
// [gopherly.dev/synthra.WithDumper] and related options.
//
// # Dumpers
//
//   - File: write a file in JSON, YAML, or TOML
//
// # Example
//
//	fileDumper := dumper.NewFile("output.yaml", codec.YAML)
//	err := fileDumper.Dump(context.Background(), &configMap)
//
// With explicit permissions (0600 for secrets):
//
//	fileDumper := dumper.NewFileWithPermissions("output.yaml", codec.YAML, 0600)
package dumper
