// Copyright 2018 Google Inc. All rights reserved.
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

package blueprint

import (
	"slices"
	"testing"

	"github.com/google/blueprint/pathtools"
)

func TestGlobCache(t *testing.T) {
	ctx := NewContext()
	ctx.MockFileSystem(map[string][]byte{
		"Android.bp": nil,
		"a/a":        nil,
		"a/b":        nil,
	})

	// Test a simple glob with no excludes
	matches, err := ctx.glob(pathtools.GlobArgs{Pattern: "a/*"})
	if err != nil {
		t.Error("unexpected error", err)
	}
	if len(matches) != 2 || matches[0] != "a/a" || matches[1] != "a/b" {
		t.Error(`expected ["a/a", "a/b"], got`, matches)
	}

	// Test the same glob with an empty excludes array to make sure
	// excludes=nil does not conflict with excludes=[]string{} in the
	// cache.
	matches, err = ctx.glob(pathtools.GlobArgs{Pattern: "a/*"})
	if err != nil {
		t.Error("unexpected error", err)
	}
	if len(matches) != 2 || matches[0] != "a/a" || matches[1] != "a/b" {
		t.Error(`expected ["a/a", "a/b"], got`, matches)
	}

	// Test the same glob with a different excludes array
	matches, err = ctx.glob(pathtools.GlobArgs{Pattern: "a/*", Excludes: []string{"a/b"}})
	if err != nil {
		t.Error("unexpected error", err)
	}
	if len(matches) != 1 || matches[0] != "a/a" {
		t.Error(`expected ["a/a"], got`, matches)
	}
}

func TestFilterDanglingSymlinks(t *testing.T) {
	ctx := NewContext()
	ctx.MockFileSystem(map[string][]byte{
		"Android.bp": nil,
		"a/a":        nil,
		"a/b":        nil,
		"a/c -> b":   nil,
		"a/d -> e":   nil,
	})

	matches, err := ctx.glob(pathtools.GlobArgs{Pattern: "a/*"})
	if err != nil {
		t.Error("unexpected error", err)
	}
	if !slices.Equal(matches, []string{"a/a", "a/b", "a/c", "a/d"}) {
		t.Error(`expected ["a/a", "a/b", "a/c", "a/d"], got`, matches)
	}

	matches2, err := ctx.glob(pathtools.GlobArgs{Pattern: "a/*", FilterDanglingSymlinks: true})
	if err != nil {
		t.Error("unexpected error", err)
	}
	if !slices.Equal(matches2, []string{"a/a", "a/b", "a/c"}) {
		t.Error(`expected ["a/a", "a/b", "a/c"], got`, matches2)
	}
}

func TestExpandBraces(t *testing.T) {
	ctx := NewContext()
	ctx.SetIsUnitTest(true)
	ctx.MockFileSystem(map[string][]byte{
		"Android.bp":      nil,
		"a/foo.rs":        nil,
		"a/bar.h":         nil,
		"a/baz.md":        nil,
		"a/qux.txt":       nil,
		"b/sub/test.rs":   nil,
		"b/sub/header.h":  nil,
		"b/sub/readme.md": nil,
		"b/sub/other.txt": nil,
	})

	// Test ExpandBraces = true matches rs, h, and md files
	matches, err := ctx.glob(pathtools.GlobArgs{Pattern: "a/*.{rs,h,md}", ExpandBraces: true})
	if err != nil {
		t.Fatal("unexpected error", err)
	}
	if !slices.Equal(matches, []string{"a/foo.rs", "a/bar.h", "a/baz.md"}) {
		t.Errorf(`expected ["a/foo.rs", "a/bar.h", "a/baz.md"], got %v`, matches)
	}

	// Test ExpandBraces = false does not expand
	matchesNoExpand, err := ctx.glob(pathtools.GlobArgs{Pattern: "a/*.{rs,h,md}", ExpandBraces: false})
	if err != nil {
		t.Fatal("unexpected error", err)
	}
	if len(matchesNoExpand) != 0 {
		t.Errorf(`expected [], got %v`, matchesNoExpand)
	}

	// Test recursive glob with braces
	matchesRecursive, err := ctx.glob(pathtools.GlobArgs{Pattern: "**/*.{rs,h,md}", ExpandBraces: true})
	if err != nil {
		t.Fatal("unexpected error", err)
	}
	expectedRecursive := []string{
		"a/foo.rs", "a/bar.h", "a/baz.md",
		"b/sub/test.rs", "b/sub/header.h", "b/sub/readme.md",
	}
	if !slices.Equal(matchesRecursive, expectedRecursive) {
		t.Errorf(`expected %v, got %v`, expectedRecursive, matchesRecursive)
	}

	// Test multiple directory components with braces
	matchesMultiDir, err := ctx.glob(pathtools.GlobArgs{Pattern: "b/{sub,other}/*.rs", ExpandBraces: true})
	if err != nil {
		t.Fatal("unexpected error", err)
	}
	if !slices.Equal(matchesMultiDir, []string{"b/sub/test.rs"}) {
		t.Errorf(`expected ["b/sub/test.rs"], got %v`, matchesMultiDir)
	}

	// Test error when braces cross path components
	_, err = ctx.glob(pathtools.GlobArgs{Pattern: "{a/b,c}", ExpandBraces: true})
	if err == nil {
		t.Error("expected error for braces crossing path components, got nil")
	}
}
