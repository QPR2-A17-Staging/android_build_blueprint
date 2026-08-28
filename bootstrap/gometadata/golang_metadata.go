// Copyright 2026 Google Inc. All rights reserved.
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

package gometadata

// This is the JSON schema for a manifest file that's passed to the gob_gen tool.
// It's used both by the gob_gen verify action run during the build, and also
// found by gob_gen when run with `go generate`.
type GoPackageMetadata struct {
	// The path to this metadata file, mostly for convenience.
	MetadataPath string
	// The go package path
	PkgPath string
	// The source files, but not the generated or test source files.
	Sources []string
	// A stamp file to that is touched when verify serializers completes
	VerifySerializersStamp string
	// The checked-in destination location of the generated serializers.
	// This field may be non-empty but the file may not exist on disk if
	// it's not necessary.
	SerializersDestinationFile string
	// Paths to other GoPackageMetadata JSON files describing the direct deps
	// of this package.
	Deps []string
}
