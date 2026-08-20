// Copyright 2014 Google Inc. All rights reserved.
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

package pathtools

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var pwd, _ = os.Getwd()

type globTestCase struct {
	args    GlobArgs
	matches []string
	deps    []string
	err     error
}

var globTestCases = []globTestCase{
	// Current directory tests
	{
		args: GlobArgs{
			Pattern: "*",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/", "b/", "c/", "d.ext", "e.ext"},
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern: "*.ext",
			Follow:  FollowSymlinks,
		},
		matches: []string{"d.ext", "e.ext"},
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern: "*/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/", "b/a"},
		deps:    []string{".", "a", "b", "c"},
	},
	{
		args: GlobArgs{
			Pattern: "*/*/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/a"},
		deps:    []string{".", "a", "b", "c", "a/a", "a/b", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern: "*/a/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/a"},
		deps:    []string{".", "a", "b", "c", "a/a"},
	},
	{
		args: GlobArgs{
			Pattern: "c/*/?",
			Follow:  FollowSymlinks,
		},
		matches: []string{"c/h/h"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern: "c/*/[gh]*",
			Follow:  FollowSymlinks,
		},
		matches: []string{"c/g/g.ext", "c/h/h"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern: "c/*/[fgh]*",
			Follow:  FollowSymlinks,
		},
		matches: []string{"c/f/f.ext", "c/g/g.ext", "c/h/h"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern: "c/*/[f-h]*",
			Follow:  FollowSymlinks,
		},
		matches: []string{"c/f/f.ext", "c/g/g.ext", "c/h/h"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	// ./ directory tests
	{
		args: GlobArgs{
			Pattern: "./*",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/", "b/", "c/", "d.ext", "e.ext"},
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern: "./*.ext",
			Follow:  FollowSymlinks,
		},
		matches: []string{"d.ext", "e.ext"},
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern: "./*/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/", "b/a"},
		deps:    []string{".", "a", "b", "c"},
	},
	{
		args: GlobArgs{
			Pattern: "./[ac]/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/"},
		deps:    []string{".", "a", "c"},
	},

	// subdirectory tests
	{
		args: GlobArgs{
			Pattern: "c/*/*.ext",
			Follow:  FollowSymlinks,
		},
		matches: []string{"c/f/f.ext", "c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern: "a/*/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/a"},
		deps:    []string{"a", "a/a", "a/b"},
	},

	// absolute tests
	{
		args: GlobArgs{
			Pattern: filepath.Join(pwd, "testdata/glob/c/*/*.ext"),
			Follow:  FollowSymlinks,
		},
		matches: []string{
			filepath.Join(pwd, "testdata/glob/c/f/f.ext"),
			filepath.Join(pwd, "testdata/glob/c/g/g.ext"),
		},
		deps: []string{
			filepath.Join(pwd, "testdata/glob/c"),
			filepath.Join(pwd, "testdata/glob/c/f"),
			filepath.Join(pwd, "testdata/glob/c/g"),
			filepath.Join(pwd, "testdata/glob/c/h"),
		},
	},

	// no-wild tests
	{
		args: GlobArgs{
			Pattern: "a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/"},
		deps:    []string{"a"},
	},
	{
		args: GlobArgs{
			Pattern: "a/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/"},
		deps:    []string{"a/a"},
	},

	// clean tests
	{
		args: GlobArgs{
			Pattern: "./c/*/*.ext",
			Follow:  FollowSymlinks,
		},
		matches: []string{"c/f/f.ext", "c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern: "c/../c/*/*.ext",
			Follow:  FollowSymlinks,
		},
		matches: []string{"c/f/f.ext", "c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},

	// recursive tests
	{
		args: GlobArgs{
			Pattern: "**/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/", "a/a/", "a/a/a", "b/a"},
		deps:    []string{".", "a", "a/a", "a/b", "b", "c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern: "a/**/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/", "a/a/a"},
		deps:    []string{"a", "a/a", "a/b"},
	},
	{
		args: GlobArgs{
			Pattern: "a/**/*",
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/a/", "a/b/", "a/a/a", "a/b/b"},
		deps:    []string{"a", "a/a", "a/b"},
	},

	// absolute recursive tests
	{
		args: GlobArgs{
			Pattern: filepath.Join(pwd, "testdata/glob/**/*.ext"),
			Follow:  FollowSymlinks,
		},
		matches: []string{
			filepath.Join(pwd, "testdata/glob/d.ext"),
			filepath.Join(pwd, "testdata/glob/e.ext"),
			filepath.Join(pwd, "testdata/glob/c/f/f.ext"),
			filepath.Join(pwd, "testdata/glob/c/g/g.ext"),
		},
		deps: []string{
			filepath.Join(pwd, "testdata/glob"),
			filepath.Join(pwd, "testdata/glob/a"),
			filepath.Join(pwd, "testdata/glob/a/a"),
			filepath.Join(pwd, "testdata/glob/a/b"),
			filepath.Join(pwd, "testdata/glob/b"),
			filepath.Join(pwd, "testdata/glob/c"),
			filepath.Join(pwd, "testdata/glob/c/f"),
			filepath.Join(pwd, "testdata/glob/c/g"),
			filepath.Join(pwd, "testdata/glob/c/h"),
		},
	},

	// recursive error tests
	{
		args: GlobArgs{
			Pattern: "**/**/*",
			Follow:  FollowSymlinks,
		},
		err: GlobMultipleRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern: "a/**/**/*",
			Follow:  FollowSymlinks,
		},
		err: GlobMultipleRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern: "**/a/**/*",
			Follow:  FollowSymlinks,
		},
		err: GlobMultipleRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern: "**/**/a/*",
			Follow:  FollowSymlinks,
		},
		err: GlobMultipleRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern: "a/**",
			Follow:  FollowSymlinks,
		},
		err: GlobLastRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern: "**/**",
			Follow:  FollowSymlinks,
		},
		err: GlobLastRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern: "a**/",
			Follow:  FollowSymlinks,
		},
		err: GlobInvalidRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern: "**a/",
			Follow:  FollowSymlinks,
		},
		err: GlobInvalidRecursiveErr,
	},

	// exclude tests
	{
		args: GlobArgs{
			Pattern:  "*.ext",
			Excludes: []string{"d.ext"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"e.ext"},
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern:  "*/*",
			Excludes: []string{"a/b"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"a/a/", "b/a", "c/c", "c/f/", "c/g/", "c/h/"},
		deps:    []string{".", "a", "b", "c"},
	},
	{
		args: GlobArgs{
			Pattern:  "*/*",
			Excludes: []string{"a/b", "c/c"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"a/a/", "b/a", "c/f/", "c/g/", "c/h/"},
		deps:    []string{".", "a", "b", "c"},
	},
	{
		args: GlobArgs{
			Pattern:  "*/*",
			Excludes: []string{"c/*", "*/a"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"a/b/"},
		deps:    []string{".", "a", "b", "c"},
	},
	{
		args: GlobArgs{
			Pattern:  "*/*",
			Excludes: []string{"*/*"},
			Follow:   FollowSymlinks,
		},
		matches: nil,
		deps:    []string{".", "a", "b", "c"},
	},

	// absolute exclude tests
	{
		args: GlobArgs{
			Pattern:  filepath.Join(pwd, "testdata/glob/c/*/*.ext"),
			Excludes: []string{filepath.Join(pwd, "testdata/glob/c/*/f.ext")},
			Follow:   FollowSymlinks,
		},
		matches: []string{
			filepath.Join(pwd, "testdata/glob/c/g/g.ext"),
		},
		deps: []string{
			filepath.Join(pwd, "testdata/glob/c"),
			filepath.Join(pwd, "testdata/glob/c/f"),
			filepath.Join(pwd, "testdata/glob/c/g"),
			filepath.Join(pwd, "testdata/glob/c/h"),
		},
	},
	{
		args: GlobArgs{
			Pattern:  filepath.Join(pwd, "testdata/glob/c/*/*.ext"),
			Excludes: []string{filepath.Join(pwd, "testdata/glob/c/f/*.ext")},
			Follow:   FollowSymlinks,
		},
		matches: []string{
			filepath.Join(pwd, "testdata/glob/c/g/g.ext"),
		},
		deps: []string{
			filepath.Join(pwd, "testdata/glob/c"),
			filepath.Join(pwd, "testdata/glob/c/f"),
			filepath.Join(pwd, "testdata/glob/c/g"),
			filepath.Join(pwd, "testdata/glob/c/h"),
		},
	},

	// recursive exclude tests
	{
		args: GlobArgs{
			Pattern:  "*.ext",
			Excludes: []string{"**/*.ext"},
			Follow:   FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern:  "*/*",
			Excludes: []string{"**/b"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"a/a/", "b/a", "c/c", "c/f/", "c/g/", "c/h/"},
		deps:    []string{".", "a", "b", "c"},
	},
	{
		args: GlobArgs{
			Pattern:  "*/*",
			Excludes: []string{"a/**/*"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"b/a", "c/c", "c/f/", "c/g/", "c/h/"},
		deps:    []string{".", "a", "b", "c"},
	},
	{
		args: GlobArgs{
			Pattern:  "**/*",
			Excludes: []string{"**/*"},
			Follow:   FollowSymlinks,
		},
		matches: nil,
		deps:    []string{".", "a", "a/a", "a/b", "b", "c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:  "*/*/*",
			Excludes: []string{"a/**/a"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"a/b/b", "c/f/f.ext", "c/g/g.ext", "c/h/h"},
		deps:    []string{".", "a", "b", "c", "a/a", "a/b", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:  "*/*/*",
			Excludes: []string{"**/a"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"a/b/b", "c/f/f.ext", "c/g/g.ext", "c/h/h"},
		deps:    []string{".", "a", "b", "c", "a/a", "a/b", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:  "c/*/*.ext",
			Excludes: []string{"c/**/f.ext"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},

	// absoulte recursive exclude tests
	{
		args: GlobArgs{
			Pattern:  filepath.Join(pwd, "testdata/glob/c/*/*.ext"),
			Excludes: []string{filepath.Join(pwd, "testdata/glob/**/f.ext")},
			Follow:   FollowSymlinks,
		},
		matches: []string{
			filepath.Join(pwd, "testdata/glob/c/g/g.ext"),
		},
		deps: []string{
			filepath.Join(pwd, "testdata/glob/c"),
			filepath.Join(pwd, "testdata/glob/c/f"),
			filepath.Join(pwd, "testdata/glob/c/g"),
			filepath.Join(pwd, "testdata/glob/c/h"),
		},
	},

	// clean exclude tests
	{
		args: GlobArgs{
			Pattern:  "./c/*/*.ext",
			Excludes: []string{"./c/*/f.ext"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:  "c/*/*.ext",
			Excludes: []string{"./c/*/f.ext"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:  "./c/*/*.ext",
			Excludes: []string{"c/*/f.ext"},
			Follow:   FollowSymlinks,
		},
		matches: []string{"c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},

	// non-existant non-wild path tests
	{
		args: GlobArgs{
			Pattern: "d/*",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern: "d",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern: "a/d/*",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"a"},
	},
	{
		args: GlobArgs{
			Pattern: "a/d",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"a"},
	},
	{
		args: GlobArgs{
			Pattern: "a/a/d/*",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"a/a"},
	},
	{
		args: GlobArgs{
			Pattern: "a/a/d",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"a/a"},
	},
	{
		args: GlobArgs{
			Pattern: "a/d/a/*",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"a"},
	},
	{
		args: GlobArgs{
			Pattern: "a/d/a",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"a"},
	},
	{
		args: GlobArgs{
			Pattern: "a/d/a/*/a",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"a"},
	},
	{
		args: GlobArgs{
			Pattern: "a/d/a/**/a",
			Follow:  FollowSymlinks,
		},
		matches: nil,
		deps:    []string{"a"},
	},

	// recursive exclude error tests
	{
		args: GlobArgs{
			Pattern:  "**/*",
			Excludes: []string{"**/**/*"},
			Follow:   FollowSymlinks,
		},
		err: GlobMultipleRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern:  "**/*",
			Excludes: []string{"a/**/**/*"},
			Follow:   FollowSymlinks,
		},
		err: GlobMultipleRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern:  "**/*",
			Excludes: []string{"**/a/**/*"},
			Follow:   FollowSymlinks,
		},
		err: GlobMultipleRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern:  "**/*",
			Excludes: []string{"**/**/a/*"},
			Follow:   FollowSymlinks,
		},
		err: GlobMultipleRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern:  "**/*",
			Excludes: []string{"a/**"},
			Follow:   FollowSymlinks,
		},
		err: GlobLastRecursiveErr,
	},
	{
		args: GlobArgs{
			Pattern:  "**/*",
			Excludes: []string{"**/**"},
			Follow:   FollowSymlinks,
		},
		err: GlobLastRecursiveErr,
	},

	// If names are excluded by default, but referenced explicitly, they should return results
	{
		args: GlobArgs{
			Pattern: ".test/*",
			Follow:  FollowSymlinks,
		},
		matches: []string{".test/a"},
		deps:    []string{".test"},
	},
	{
		args: GlobArgs{
			Pattern: ".t*/a",
			Follow:  FollowSymlinks,
		},
		matches: []string{".test/a"},
		deps:    []string{".", ".test"},
	},
	{
		args: GlobArgs{
			Pattern: ".*/.*",
			Follow:  FollowSymlinks,
		},
		matches: []string{".test/.ing"},
		deps:    []string{".", ".test"},
	},
	{
		args: GlobArgs{
			Pattern: ".t*",
			Follow:  FollowSymlinks,
		},
		matches: []string{".test/", ".testing"},
		deps:    []string{"."},
	},
}

func TestMockGlob(t *testing.T) {
	files := []string{
		"a/a/a",
		"a/b/b",
		"b/a",
		"c/c",
		"c/f/f.ext",
		"c/g/g.ext",
		"c/h/h",
		"d.ext",
		"e.ext",
		".test/a",
		".testing",
		".test/.ing",
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
		mockFiles[filepath.Join(pwd, "testdata/glob", f)] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range globTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}
}

func TestGlob(t *testing.T) {
	os.Chdir("testdata/glob")
	defer os.Chdir("../..")
	for _, testCase := range globTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, OsFs, testCase)
		})
	}
}

var globEscapeTestCases = []globTestCase{
	{
		args: GlobArgs{
			Pattern: `**/*`,
			Follow:  FollowSymlinks,
		},
		matches: []string{`*`, `**/`, `?`, `a/`, `b`, `**/*`, `**/a`, `**/b/`, `**/b/b`, `a/a`},
		deps:    []string{`.`, `**`, `**/b`, `a`},
	},
	{
		args: GlobArgs{
			Pattern: `**/\*`,
			Follow:  FollowSymlinks,
		},
		matches: []string{`*`, `**/*`},
		deps:    []string{`.`, `**`, `**/b`, `a`},
	},
	{
		args: GlobArgs{
			Pattern: `\*\*/*`,
			Follow:  FollowSymlinks,
		},
		matches: []string{`**/*`, `**/a`, `**/b/`},
		deps:    []string{`.`, `**`},
	},
	{
		args: GlobArgs{
			Pattern: `\*\*/**/*`,
			Follow:  FollowSymlinks,
		},
		matches: []string{`**/*`, `**/a`, `**/b/`, `**/b/b`},
		deps:    []string{`.`, `**`, `**/b`},
	},
}

func TestMockGlobEscapes(t *testing.T) {
	files := []string{
		`*`,
		`**/*`,
		`**/a`,
		`**/b/b`,
		`?`,
		`a/a`,
		`b`,
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range globEscapeTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}

}

func TestGlobEscapes(t *testing.T) {
	os.Chdir("testdata/escapes")
	defer os.Chdir("../..")
	for _, testCase := range globEscapeTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, OsFs, testCase)
		})
	}

}

var globSymlinkTestCases = []globTestCase{
	{
		args: GlobArgs{
			Pattern: `**/*`,
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/", "b/", "c/", "d/", "e", "a/a/", "a/a/a", "b/a/", "b/a/a", "c/a", "d/a"},
		deps:    []string{".", "a", "a/a", "b", "b/a", "c", "d"},
	},
	{
		args: GlobArgs{
			Pattern: `b/**/*`,
			Follow:  FollowSymlinks,
		},
		matches: []string{"b/a/", "b/a/a"},
		deps:    []string{"b", "b/a"},
	},
}

func TestMockGlobSymlinks(t *testing.T) {
	files := []string{
		"a/a/a",
		"b -> a",
		"c -> a/a",
		"d -> c",
		"e -> a/a/a",
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range globSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}
}

func TestGlobSymlinks(t *testing.T) {
	os.Chdir("testdata/symlinks")
	defer os.Chdir("../..")

	for _, testCase := range globSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, OsFs, testCase)
		})
	}
}

var globDontFollowSymlinkTestCases = []globTestCase{
	{
		args: GlobArgs{
			Pattern: `**/*`,
			Follow:  DontFollowSymlinks,
		},
		matches: []string{"a/", "b", "c", "d", "e", "a/a/", "a/a/a"},
		deps:    []string{".", "a", "a/a"},
	},
	{
		args: GlobArgs{
			Pattern: `b/**/*`,
			Follow:  DontFollowSymlinks,
		},
		matches: []string{"b/a/", "b/a/a"},
		deps:    []string{"b", "b/a"},
	},
}

func TestMockGlobDontFollowSymlinks(t *testing.T) {
	files := []string{
		"a/a/a",
		"b -> a",
		"c -> a/a",
		"d -> c",
		"e -> a/a/a",
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range globDontFollowSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}
}

func TestGlobDontFollowSymlinks(t *testing.T) {
	os.Chdir("testdata/symlinks")
	defer os.Chdir("../..")

	for _, testCase := range globDontFollowSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, OsFs, testCase)
		})
	}
}

var globDontFollowDanglingSymlinkTestCases = []globTestCase{
	{
		args: GlobArgs{
			Pattern: `**/*`,
			Follow:  DontFollowSymlinks,
		},
		matches: []string{"a/", "b", "c", "d", "dangling", "e", "f", "a/a/", "a/a/a", "a/a/f"},
		deps:    []string{".", "a", "a/a"},
	},
	{
		args: GlobArgs{
			Pattern: `dangling`,
			Follow:  DontFollowSymlinks,
		},
		matches: []string{"dangling"},
		deps:    []string{"dangling"},
	},
}

func TestMockGlobDontFollowDanglingSymlinks(t *testing.T) {
	files := []string{
		"a/a/a",
		"a/a/f -> ../../f",
		"b -> a",
		"c -> a/a",
		"d -> c",
		"e -> a/a/a",
		"f",
		"dangling -> missing",
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range globDontFollowDanglingSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}
}

// setupDanglingTempDir instantiates a dynamic dangling symlink structure inside a temporary
// directory at runtime.
//
// Rationale: Due to b/469500408, Siso's dangling symlink behavior is different from Ninja; Siso
// explicitly does not support dangling symlinks for checked-in source files. To prevent Siso build
// and scheduling failures, we avoid tracking static dangling symlinks in version control and instead
// dynamically construct them in a temporary directory at runtime.
func setupDanglingTempDir(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "testdata", "dangling")

	must := func(err error) {
		if err != nil {
			t.Fatalf("failed to setup dangling symlinks: %v", err)
		}
	}

	must(os.MkdirAll(filepath.Join(dir, "a", "a"), 0755))
	must(os.WriteFile(filepath.Join(dir, "a", "a", "a"), nil, 0644))
	must(os.WriteFile(filepath.Join(dir, "f"), nil, 0644))
	must(os.Symlink("a", filepath.Join(dir, "b")))
	must(os.Symlink(filepath.Join("a", "a"), filepath.Join(dir, "c")))
	must(os.Symlink("c", filepath.Join(dir, "d")))
	must(os.Symlink(filepath.Join("a", "a", "a"), filepath.Join(dir, "e")))
	must(os.Symlink("../../f", filepath.Join(dir, "a", "a", "f")))
	must(os.Symlink("missing", filepath.Join(dir, "dangling")))
	return tmp
}

func TestGlobDontFollowDanglingSymlinks(t *testing.T) {
	tmp := setupDanglingTempDir(t)
	os.Chdir(filepath.Join(tmp, "testdata", "dangling"))
	defer os.Chdir(pwd)

	for _, testCase := range globDontFollowDanglingSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, OsFs, testCase)
		})
	}
}

var globFollowDanglingSymlinkTestCases = []globTestCase{
	{
		args: GlobArgs{
			Pattern: `**/*`,
			Follow:  FollowSymlinks,
		},
		matches: []string{"a/", "b/", "c/", "d/", "dangling", "e", "f", "a/a/", "a/a/a", "a/a/f", "b/a/", "b/a/a", "b/a/f", "c/a", "c/f", "d/a", "d/f"},
		deps:    []string{".", "a", "a/a", "b", "b/a", "c", "d"},
	},
	{
		args: GlobArgs{
			Pattern: `dangling`,
			Follow:  FollowSymlinks,
		},
		matches: []string{"dangling"},
		deps:    []string{"dangling"},
	},
}

func TestMockGlobFollowDanglingSymlinks(t *testing.T) {
	files := []string{
		"a/a/a",
		"a/a/f -> ../../f",
		"b -> a",
		"c -> a/a",
		"d -> c",
		"e -> a/a/a",
		"f",
		"dangling -> missing",
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range globFollowDanglingSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}
}

func testGlob(t *testing.T, fs FileSystem, testCase globTestCase) {
	t.Helper()
	result, err := fs.Glob(testCase.args)
	if err != testCase.err {
		if err == nil {
			t.Fatalf("missing error: %s", testCase.err)
		} else {
			t.Fatalf("error: %s", err)
		}
		return
	}

	if !reflect.DeepEqual(result.Matches, testCase.matches) {
		t.Errorf("incorrect matches list:")
		t.Errorf(" pattern: %q", testCase.args.Pattern)
		if testCase.args.Excludes != nil {
			t.Errorf("excludes: %q", testCase.args.Excludes)
		}
		t.Errorf("     got: %#v", result.Matches)
		t.Errorf("expected: %#v", testCase.matches)
	}
	if !reflect.DeepEqual(result.Deps, testCase.deps) {
		t.Errorf("incorrect deps list:")
		t.Errorf(" pattern: %q", testCase.args.Pattern)
		if testCase.args.Excludes != nil {
			t.Errorf("excludes: %q", testCase.args.Excludes)
		}
		t.Errorf("     got: %#v", result.Deps)
		t.Errorf("expected: %#v", testCase.deps)
	}
}

func TestMatch(t *testing.T) {
	testCases := []struct {
		pattern, name string
		match         bool
	}{
		{"a/*", "b/", false},
		{"a/*", "b/a", false},
		{"a/*", "b/b/", false},
		{"a/*", "b/b/c", false},
		{"a/**/*", "b/", false},
		{"a/**/*", "b/a", false},
		{"a/**/*", "b/b/", false},
		{"a/**/*", "b/b/c", false},

		{"a/*", "a/", false},
		{"a/*", "a/a", true},
		{"a/*", "a/b/", false},
		{"a/*", "a/b/c", false},

		{"a/*/", "a/", false},
		{"a/*/", "a/a", false},
		{"a/*/", "a/b/", true},
		{"a/*/", "a/b/c", false},

		{"a/**/*", "a/", false},
		{"a/**/*", "a/a", true},
		{"a/**/*", "a/b/", false},
		{"a/**/*", "a/b/c", true},

		{"a/**/*/", "a/", false},
		{"a/**/*/", "a/a", false},
		{"a/**/*/", "a/b/", true},
		{"a/**/*/", "a/b/c", false},

		{"**/*", "a/", false},
		{"**/*", "a/a", true},
		{"**/*", "a/b/", false},
		{"**/*", "a/b/c", true},

		{"**/*/", "a/", true},
		{"**/*/", "a/a", false},
		{"**/*/", "a/b/", true},
		{"**/*/", "a/b/c", false},

		{`a/\*\*/\*`, `a/**/*`, true},
		{`a/\*\*/\*`, `a/a/*`, false},
		{`a/\*\*/\*`, `a/**/a`, false},
		{`a/\*\*/\*`, `a/a/a`, false},

		{`a/**/\*`, `a/**/*`, true},
		{`a/**/\*`, `a/a/*`, true},
		{`a/**/\*`, `a/**/a`, false},
		{`a/**/\*`, `a/a/a`, false},

		{`a/\*\*/*`, `a/**/*`, true},
		{`a/\*\*/*`, `a/a/*`, false},
		{`a/\*\*/*`, `a/**/a`, true},
		{`a/\*\*/*`, `a/a/a`, false},

		{`*/**/a`, `a/a/a`, true},
		{`*/**/a`, `*/a/a`, true},
		{`*/**/a`, `a/**/a`, true},
		{`*/**/a`, `*/**/a`, true},

		{`\*/\*\*/a`, `a/a/a`, false},
		{`\*/\*\*/a`, `*/a/a`, false},
		{`\*/\*\*/a`, `a/**/a`, false},
		{`\*/\*\*/a`, `*/**/a`, true},

		{`a/?`, `a/?`, true},
		{`a/?`, `a/a`, true},
		{`a/\?`, `a/?`, true},
		{`a/\?`, `a/a`, false},

		{`a/?`, `a/?`, true},
		{`a/?`, `a/a`, true},
		{`a/\?`, `a/?`, true},
		{`a/\?`, `a/a`, false},

		{`a/[a-c]`, `a/b`, true},
		{`a/[abc]`, `a/b`, true},

		{`a/\[abc]`, `a/b`, false},
		{`a/\[abc]`, `a/[abc]`, true},

		{`a/\[abc\]`, `a/b`, false},
		{`a/\[abc\]`, `a/[abc]`, true},

		{`a/?`, `a/?`, true},
		{`a/?`, `a/a`, true},
		{`a/\?`, `a/?`, true},
		{`a/\?`, `a/a`, false},

		{"/a/*", "/a/", false},
		{"/a/*", "/a/a", true},
		{"/a/*", "/a/b/", false},
		{"/a/*", "/a/b/c", false},

		{"/a/*/", "/a/", false},
		{"/a/*/", "/a/a", false},
		{"/a/*/", "/a/b/", true},
		{"/a/*/", "/a/b/c", false},

		{"/a/**/*", "/a/", false},
		{"/a/**/*", "/a/a", true},
		{"/a/**/*", "/a/b/", false},
		{"/a/**/*", "/a/b/c", true},

		{"/**/*", "/a/", false},
		{"/**/*", "/a/a", true},
		{"/**/*", "/a/b/", false},
		{"/**/*", "/a/b/c", true},

		{"/**/*/", "/a/", true},
		{"/**/*/", "/a/a", false},
		{"/**/*/", "/a/b/", true},
		{"/**/*/", "/a/b/c", false},

		{`a`, `/a`, false},
		{`/a`, `a`, false},
		{`*`, `/a`, false},
		{`/*`, `a`, false},
		{`**/*`, `/a`, false},
		{`/**/*`, `a`, false},
	}

	for _, test := range testCases {
		t.Run(test.pattern+","+test.name, func(t *testing.T) {
			match, err := Match(test.pattern, test.name)
			if err != nil {
				t.Fatal(err)
			}
			if match != test.match {
				t.Errorf("want: %v, got %v", test.match, match)
			}
		})
	}

	// Run the same test cases through Glob
	for _, test := range testCases {
		// Glob and Match disagree on matching directories
		if strings.HasSuffix(test.name, "/") || strings.HasSuffix(test.pattern, "/") {
			continue
		}
		t.Run("glob:"+test.pattern+","+test.name, func(t *testing.T) {
			mockFiles := map[string][]byte{
				test.name: nil,
			}

			mock := MockFs(mockFiles)

			result, err := mock.Glob(GlobArgs{Pattern: test.pattern})
			t.Log(test.name, test.pattern, result.Matches)
			if err != nil {
				t.Fatal(err)
			}

			match := false
			for _, x := range result.Matches {
				if x == test.name {
					match = true
				}
			}

			if match != test.match {
				t.Errorf("want: %v, got %v", test.match, match)
			}
		})
	}
}

var filterDanglingSymlinkTestCases = []globTestCase{
	{
		args: GlobArgs{
			Pattern:                `**/*`,
			Follow:                 DontFollowSymlinks,
			FilterDanglingSymlinks: true,
		},
		matches: []string{"a/", "b", "c", "d", "e", "f", "a/a/", "a/a/a", "a/a/f"},
		deps:    []string{".", "a", "a/a"},
	},
	{
		args: GlobArgs{
			Pattern:                `dangling`,
			Follow:                 DontFollowSymlinks,
			FilterDanglingSymlinks: true,
		},
		matches: nil,
		deps:    []string{"dangling"},
	},
}

func TestFilterDanglingSymlink(t *testing.T) {
	files := []string{
		"a/a/a",
		"a/a/f -> ../../f",
		"b -> a",
		"c -> a/a",
		"d -> c",
		"e -> a/a/a",
		"f",
		"dangling -> missing",
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range filterDanglingSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}
}

func TestGlobDontFollowFilterDanglingSymlinks(t *testing.T) {
	tmp := setupDanglingTempDir(t)
	os.Chdir(filepath.Join(tmp, "testdata", "dangling"))
	defer os.Chdir(pwd)

	for _, testCase := range filterDanglingSymlinkTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, OsFs, testCase)
		})
	}
}

var globFollowDanglingSymlinkFilteredTestCases = []globTestCase{
	{
		args: GlobArgs{
			Pattern:                `**/*`,
			Follow:                 FollowSymlinks,
			FilterDanglingSymlinks: true,
		},
		matches: []string{"a/", "b/", "c/", "d/", "e", "f", "a/a/", "a/a/a", "a/a/f", "b/a/", "b/a/a", "b/a/f", "c/a", "c/f", "d/a", "d/f"},
		deps:    []string{".", "a", "a/a", "b", "b/a", "c", "d"},
	},
	{
		args: GlobArgs{
			Pattern:                `dangling`,
			Follow:                 FollowSymlinks,
			FilterDanglingSymlinks: true,
		},
		matches: nil,
		deps:    []string{"dangling"},
	},
}

func TestMockGlobFollowFilterDanglingSymlinks(t *testing.T) {
	files := []string{
		"a/a/a",
		"a/a/f -> ../../f",
		"b -> a",
		"c -> a/a",
		"d -> c",
		"e -> a/a/a",
		"f",
		"dangling -> missing",
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range globFollowDanglingSymlinkFilteredTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}
}

func TestGlobFollowFilterDanglingSymlinks(t *testing.T) {
	tmp := setupDanglingTempDir(t)
	os.Chdir(filepath.Join(tmp, "testdata", "dangling"))
	defer os.Chdir(pwd)

	for _, testCase := range globFollowDanglingSymlinkFilteredTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, OsFs, testCase)
		})
	}
}

var globBraceTestCases = []globTestCase{
	// Current directory tests with braces
	{
		args: GlobArgs{
			Pattern:      "*.{ext,nonexist}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"d.ext", "e.ext"},
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern:      "{d,e}.ext",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"d.ext", "e.ext"},
		deps:    []string{"."},
	},
	{
		args: GlobArgs{
			Pattern:      "{d,e}.{ext,other}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"d.ext", "e.ext"},
		deps:    []string{"."},
	},

	// Subdirectory tests with braces
	{
		args: GlobArgs{
			Pattern:      "c/*/*.{ext,other}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"c/f/f.ext", "c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:      "c/{f,g}/*.ext",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"c/f/f.ext", "c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g"},
	},
	{
		args: GlobArgs{
			Pattern:      "c/{f,h}/*",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"c/f/f.ext", "c/h/h"},
		deps:    []string{"c", "c/f", "c/h"},
	},

	// Recursive tests with braces
	{
		args: GlobArgs{
			Pattern:      "**/*.{ext,other}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"d.ext", "e.ext", "c/f/f.ext", "c/g/g.ext"},
		deps:    []string{".", "a", "a/a", "a/b", "b", "c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:      "**/{a,h}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"a/", "a/a/", "a/a/a", "b/a", "c/h/", "c/h/h"},
		deps:    []string{".", "a", "a/a", "a/b", "b", "c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:      "a/**/{a,b}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"a/a/", "a/b/", "a/a/a", "a/b/b"},
		deps:    []string{"a", "a/a", "a/b"},
	},

	// Advanced brace syntax
	{
		args: GlobArgs{
			Pattern:      "c/h/{h,}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"c/h/h", "c/h/"},
		deps:    []string{"c/h"},
	},
	{
		args: GlobArgs{
			Pattern:      "c/*/{f,g}.{ext,other}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"c/f/f.ext", "c/g/g.ext"},
		deps:    []string{"c", "c/f", "c/g", "c/h"},
	},
	// Error cases: meta-characters in braces
	{
		args: GlobArgs{
			Pattern:      "c/*/{f*,g}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobBraceMetaErr,
	},
	{
		args: GlobArgs{
			Pattern:      "c/*/{f?,g}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobBraceMetaErr,
	},
	{
		args: GlobArgs{
			Pattern:      "c/*/{f[a-z],g}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobBraceMetaErr,
	},
	{
		args: GlobArgs{
			Pattern:      "c/*/{f,{g,h}}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobBraceMetaErr,
	},

	// Error cases: duplicate elements in braces
	{
		args: GlobArgs{
			Pattern:      "*.{ext,ext}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobBraceDuplicateErr,
	},
	{
		args: GlobArgs{
			Pattern:      "{d,d}.ext",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobBraceDuplicateErr,
	},
	{
		args: GlobArgs{
			Pattern:      "c/{f,f}/*.ext",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobBraceDuplicateErr,
	},
	// This glob could lead to duplicate matching of abc.
	// We deny it so that we don't have to do a deduplication
	// pass later.
	{
		args: GlobArgs{
			Pattern:      "{ab,a}{c,bc}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobBraceDuplicateErr,
	},

	// ExpandBraces = false should not expand braces
	{
		args: GlobArgs{
			Pattern:      "**/*.{ext,other}",
			Follow:       FollowSymlinks,
			ExpandBraces: false,
		},
		matches: nil,
		deps:    []string{".", "a", "a/a", "a/b", "b", "c", "c/f", "c/g", "c/h"},
	},

	// Excludes with ExpandBraces
	{
		args: GlobArgs{
			Pattern:      "**/*.{ext,other}",
			Excludes:     []string{"c/g/*"},
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: []string{"d.ext", "e.ext", "c/f/f.ext"},
		deps:    []string{".", "a", "a/a", "a/b", "b", "c", "c/f", "c/g", "c/h"},
	},
	{
		args: GlobArgs{
			Pattern:      "**/*.{ext,other}",
			Excludes:     []string{"**/*.{ext,nonexist}"},
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		matches: nil,
		deps:    []string{".", "a", "a/a", "a/b", "b", "c", "c/f", "c/g", "c/h"},
	},

	// Error cases: braces crossing path components
	{
		args: GlobArgs{
			Pattern:      "{a/b,c}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobInvalidBracesErr,
	},
	{
		args: GlobArgs{
			Pattern:      "a/{b,c/d}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobInvalidBracesErr,
	},
	{
		args: GlobArgs{
			Pattern:      "**/{a,b/c}/*.rs",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobInvalidBracesErr,
	},
	{
		args: GlobArgs{
			Pattern:      "a/{b/c}",
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobInvalidBracesErr,
	},
	{
		args: GlobArgs{
			Pattern:      "**/*",
			Excludes:     []string{"{a/b,c}"},
			Follow:       FollowSymlinks,
			ExpandBraces: true,
		},
		err: GlobInvalidBracesErr,
	},
}

func TestMockGlobBraces(t *testing.T) {
	files := []string{
		"a/a/a",
		"a/b/b",
		"b/a",
		"c/c",
		"c/f/f.ext",
		"c/g/g.ext",
		"c/h/h",
		"d.ext",
		"e.ext",
		".test/a",
		".testing",
		".test/.ing",
	}

	mockFiles := make(map[string][]byte)

	for _, f := range files {
		mockFiles[f] = nil
		mockFiles[filepath.Join(pwd, "testdata/glob", f)] = nil
	}

	mock := MockFs(mockFiles)

	for _, testCase := range globBraceTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, mock, testCase)
		})
	}
}

func TestGlobBraces(t *testing.T) {
	os.Chdir(filepath.Join(pwd, "testdata/glob"))
	defer os.Chdir(pwd)
	for _, testCase := range globBraceTestCases {
		t.Run(testCase.args.Pattern, func(t *testing.T) {
			testGlob(t, OsFs, testCase)
		})
	}
}

func TestExpandBracesFunction(t *testing.T) {
	testCases := []struct {
		input    string
		expected []string
		err      error
	}{
		{input: "a{b,c}d", expected: []string{"abd", "acd"}},
		{input: "a{b,c}{d,e}", expected: []string{"abd", "abe", "acd", "ace"}},
		{input: "a{,b}c", expected: []string{"ac", "abc"}},
		{input: "a{b,}c", expected: []string{"abc", "ac"}},
		{input: "a{b}c", expected: []string{"a{b}c"}},
		{input: "a{1..5}c", expected: []string{"a{1..5}c"}},
		{input: "a{}c", expected: []string{"a{}c"}},
		{input: "a{b,c", expected: []string{"a{b,c"}},
		{input: "a}b", expected: []string{"a}b"}},
		{input: "a\\{b,c\\}d", expected: []string{"a\\{b,c\\}d"}},
		{input: "**/*.{rs,h,md}", expected: []string{"**/*.rs", "**/*.h", "**/*.md"}},
		{input: "a{b/c,d}", err: GlobInvalidBracesErr},
		{input: "a{b,c/d}", err: GlobInvalidBracesErr},
		{input: "{a/b}", err: GlobInvalidBracesErr},
		{input: "a{b*,c}", err: GlobBraceMetaErr},
		{input: "a{b?,c}", err: GlobBraceMetaErr},
		{input: "a{b[0-9],c}", err: GlobBraceMetaErr},
		{input: "a{b,c{d,e}}f", err: GlobBraceMetaErr},
		{input: "a{b,b}", err: GlobBraceDuplicateErr},
		{input: "a{b,c,b}", err: GlobBraceDuplicateErr},
		{input: "a{,}c", err: GlobBraceDuplicateErr},
		{input: "{ab,a}{c,bc}", err: GlobBraceDuplicateErr},
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			actual, err := expandBraces(tc.input)
			if err != tc.err {
				t.Fatalf("expected error %v, got %v", tc.err, err)
			}
			if tc.err == nil && !reflect.DeepEqual(actual, tc.expected) {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}
