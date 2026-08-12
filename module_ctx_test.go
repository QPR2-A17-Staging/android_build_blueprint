// Copyright 2019 Google Inc. All rights reserved.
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
	"reflect"
	"strings"
	"testing"
)

type moduleCtxTestModule struct {
	ModuleBase
	SimpleName
}

func newModuleCtxTestModule() (Module, []interface{}) {
	m := &moduleCtxTestModule{}
	return m, []interface{}{&m.SimpleName.Properties}
}

func (f *moduleCtxTestModule) GenerateBuildActions(ModuleContext) {
}

func addVariantDepsResultMutator(variants []Variation, tag DependencyTag, from, to string, results map[string][]ModuleProxy) func(ctx BottomUpMutatorContext) {
	return func(ctx BottomUpMutatorContext) {
		if ctx.ModuleName() == from {
			ret := ctx.AddVariationDependencies(variants, tag, to)
			results[ctx.ModuleName()] = ret
		}
	}
}

func expectedErrors(t *testing.T, errs []error, expectedMessages ...string) {
	t.Helper()
	if len(errs) != len(expectedMessages) {
		t.Errorf("expected %d error, found: %q", len(expectedMessages), errs)
	} else {
		for i, expected := range expectedMessages {
			err := errs[i]
			if err.Error() != expected {
				t.Errorf("expected error %q found %q", expected, err)
			}
		}
	}
}

func runModuleCtxTestWithFailures(t *testing.T, ctx *Context, expectedErr string) {
	t.Helper()
	bp := `
		test {
			name: "foo",
		}

		test {
			name: "bar",
		}

		test {
			name: "bar_other",
		}
	`

	mockFS := map[string][]byte{
		"Android.bp": []byte(bp),
	}

	ctx.MockFileSystem(mockFS)

	_, errs := ctx.ParseFileList(".", []string{"Android.bp"}, nil)
	if len(errs) > 0 {
		t.Errorf("unexpected parse errors:")
		for _, err := range errs {
			t.Errorf("  %s", err)
		}
	}

	_, errs = ctx.ResolveDependencies(nil)
	if len(errs) > 0 {
		if expectedErr == "" {
			t.Errorf("unexpected dep errors:")
			for _, err := range errs {
				t.Errorf("  %s", err)
			}
		} else {
			for _, err := range errs {
				if strings.Contains(err.Error(), expectedErr) {
					continue
				} else {
					t.Errorf("unexpected dep error: %s", err)
				}
			}
		}
	} else if expectedErr != "" {
		t.Errorf("missing dep error: %s", expectedErr)
	}
}

func runModuleCtxTest(t *testing.T, ctx *Context) {
	t.Helper()
	runModuleCtxTestWithFailures(t, ctx, "")
}

func TestAddVariationDependencies(t *testing.T) {
	t.Run("parallel", func(t *testing.T) {
		ctx := NewContext()
		ctx.RegisterModuleType("test", newModuleCtxTestModule)
		results := make(map[string][]ModuleProxy)
		depsMutator := addVariantDepsResultMutator(nil, nil, "foo", "bar", results)
		ctx.RegisterBottomUpMutator("deps", depsMutator)

		runModuleCtxTest(t, ctx)

		foo := ctx.moduleGroupFromName("foo", nil).moduleByVariantName("")
		bar := ctx.moduleGroupFromName("bar", nil).moduleByVariantName("")

		if g, w := foo.forwardDeps, []*moduleInfo{bar}; !reflect.DeepEqual(g, w) {
			t.Fatalf("expected foo deps to be %q, got %q", w, g)
		}

		if g, w := results["foo"], []ModuleProxy{{bar}}; !reflect.DeepEqual(g, w) {
			t.Fatalf("expected AddVariationDependencies return value to be %q, got %q", w, g)
		}
	})

	t.Run("missing", func(t *testing.T) {
		ctx := NewContext()
		ctx.RegisterModuleType("test", newModuleCtxTestModule)
		results := make(map[string][]ModuleProxy)
		depsMutator := addVariantDepsResultMutator(nil, nil, "foo", "baz", results)
		ctx.RegisterBottomUpMutator("deps", depsMutator)
		runModuleCtxTestWithFailures(t, ctx, `"foo" depends on undefined module "baz"`)

		foo := ctx.moduleGroupFromName("foo", nil).moduleByVariantName("")

		if g, w := foo.forwardDeps, []*moduleInfo(nil); !reflect.DeepEqual(g, w) {
			t.Fatalf("expected foo deps to be %q, got %q", w, g)
		}

		if g, w := results["foo"], []ModuleProxy{{nil}}; !reflect.DeepEqual(g, w) {
			t.Fatalf("expected AddVariationDependencies return value to be %q, got %q", w, g)
		}
	})

	t.Run("allow missing", func(t *testing.T) {
		ctx := NewContext()
		ctx.SetAllowMissingDependencies(true)
		ctx.RegisterModuleType("test", newModuleCtxTestModule)
		results := make(map[string][]ModuleProxy)
		depsMutator := addVariantDepsResultMutator(nil, nil, "foo", "baz", results)
		ctx.RegisterBottomUpMutator("deps", depsMutator)
		runModuleCtxTest(t, ctx)

		foo := ctx.moduleGroupFromName("foo", nil).moduleByVariantName("")

		if g, w := foo.forwardDeps, []*moduleInfo(nil); !reflect.DeepEqual(g, w) {
			t.Fatalf("expected foo deps to be %q, got %q", w, g)
		}

		if g, w := results["foo"], []ModuleProxy{{nil}}; !reflect.DeepEqual(g, w) {
			t.Fatalf("expected AddVariationDependencies return value to be %q, got %q", w, g)
		}
	})

}

// TestAddExactDependencyIf tests adding dependencies conditionally without applying transition mutator transformations.
func TestAddExactDependencyIf(t *testing.T) {
	// Tests that when predicate returns true and an exact matching variant exists, the dependency is added.
	t.Run("parallel", func(t *testing.T) {
		ctx := NewContext()
		ctx.RegisterModuleType("test", newModuleCtxTestModule)
		results := make(map[string][]ModuleProxy)
		predicateCalled := false
		depsMutator := func(mctx BottomUpMutatorContext) {
			if mctx.ModuleName() == "foo" {
				ret := mctx.AddExactDependencyIf(mctx.Module(), nil, func(from Module, to Module) bool {
					predicateCalled = true
					return true
				}, "bar")
				results[mctx.ModuleName()] = ret
			}
		}
		ctx.RegisterBottomUpMutator("deps", depsMutator)

		runModuleCtxTest(t, ctx)

		// Verify that predicate was evaluated
		if !predicateCalled {
			t.Errorf("expected predicate to be called")
		}

		foo := ctx.moduleGroupFromName("foo", nil).moduleByVariantName("")
		bar := ctx.moduleGroupFromName("bar", nil).moduleByVariantName("")

		// Verify that dependency was added to module's forwardDeps
		if g, w := foo.forwardDeps, []*moduleInfo{bar}; !reflect.DeepEqual(g, w) {
			t.Fatalf("expected foo deps to be %q, got %q", w, g)
		}

		// Verify that AddExactDependencyIf returned a slice containing the resolved ModuleProxy
		if g, w := results["foo"], []ModuleProxy{{bar}}; !reflect.DeepEqual(g, w) {
			t.Fatalf("expected AddExactDependencyIf return value to be %q, got %q", w, g)
		}
	})

	// Tests that when predicate returns false, the dependency is not added to forwardDeps.
	t.Run("predicate false", func(t *testing.T) {
		ctx := NewContext()
		ctx.RegisterModuleType("test", newModuleCtxTestModule)
		results := make(map[string][]ModuleProxy)
		predicateCalled := false
		depsMutator := func(mctx BottomUpMutatorContext) {
			if mctx.ModuleName() == "foo" {
				ret := mctx.AddExactDependencyIf(mctx.Module(), nil, func(from Module, to Module) bool {
					predicateCalled = true
					return false
				}, "bar")
				results[mctx.ModuleName()] = ret
			}
		}
		ctx.RegisterBottomUpMutator("deps", depsMutator)

		runModuleCtxTest(t, ctx)

		// Verify that predicate was evaluated
		if !predicateCalled {
			t.Errorf("expected predicate to be called")
		}

		foo := ctx.moduleGroupFromName("foo", nil).moduleByVariantName("")

		// Verify that dependency was NOT added to module's forwardDeps since predicate returned false
		if g, w := foo.forwardDeps, []*moduleInfo(nil); !reflect.DeepEqual(g, w) {
			t.Fatalf("expected foo deps to be %q, got %q", w, g)
		}

		// Verify that AddExactDependencyIf returned ModuleProxy{nil} for the unadded dependency
		if g, w := results["foo"], []ModuleProxy{{nil}}; !reflect.DeepEqual(g, w) {
			t.Fatalf("expected AddExactDependencyIf return value to be %q, got %q", w, g)
		}
	})

	// Tests that AddExactDependencyIf skips transition mutator transformations and fails if no exact variant match exists.
	t.Run("no exact match", func(t *testing.T) {
		ctx := NewContext()
		ctx.RegisterModuleType("test", newModuleCtxTestModule)
		ctx.RegisterTransitionMutator("trans", mockDifferentTransitionMutator{})

		results := make(map[string][]ModuleProxy)
		predicateCalled := false
		depsMutator := func(mctx BottomUpMutatorContext) {
			if mctx.ModuleName() == "foo" {
				ret := mctx.AddExactDependencyIf(mctx.Module(), nil, func(from Module, to Module) bool {
					predicateCalled = true
					return true
				}, "bar")
				results[mctx.ModuleName()] = ret
			}
		}
		ctx.RegisterBottomUpMutator("deps", depsMutator)

		runModuleCtxTestWithFailures(t, ctx, `dependency "bar" of "foo" missing variant:`)

		// Verify that predicate was NOT called because no matching variant was found
		if predicateCalled {
			t.Errorf("expected predicate to not be called when no exact variant match exists")
		}

		foo := ctx.moduleGroupFromName("foo", nil).moduleByVariantName("foo_variant")

		// Verify that dependency was NOT added to module's forwardDeps
		if g, w := foo.forwardDeps, []*moduleInfo(nil); !reflect.DeepEqual(g, w) {
			t.Fatalf("expected foo deps to be %q, got %q", w, g)
		}

		// Verify that AddExactDependencyIf returned ModuleProxy{nil} due to missing matching variant
		if g, w := results["foo"], []ModuleProxy{{nil}}; !reflect.DeepEqual(g, w) {
			t.Fatalf("expected AddExactDependencyIf return value to be %q, got %q", w, g)
		}
	})
}

func TestAddDependenciesIgnoringNamespacesIf(t *testing.T) {
	ctx := NewContext()
	ctx.RegisterModuleType("test", newModuleCtxTestModule)
	predicateCalled := false
	depsMutator := func(mctx BottomUpMutatorContext) {
		if mctx.ModuleName() == "foo" {
			mctx.AddDependenciesIgnoringNamespacesIf([]string{"test"}, nil, func(from Module, to Module) bool {
				predicateCalled = true
				return to.Name() == "bar" || to.Name() == "bar_other"
			})
		}
	}
	ctx.RegisterBottomUpMutator("deps", depsMutator)

	runModuleCtxTest(t, ctx)

	if !predicateCalled {
		t.Errorf("expected predicate to be called")
	}

	foo := ctx.moduleGroupFromName("foo", nil).moduleByVariantName("")
	bar := ctx.moduleGroupFromName("bar", nil).moduleByVariantName("")
	barOther := ctx.moduleGroupFromName("bar_other", nil).moduleByVariantName("")

	if g, w := foo.forwardDeps, []*moduleInfo{bar, barOther}; !reflect.DeepEqual(g, w) {
		t.Fatalf("expected foo deps to be %q, got %q", w, g)
	}
}

func TestAddFarVariationDependenciesIgnoringNamespacesIf(t *testing.T) {
	ctx := NewContext()
	ctx.RegisterModuleType("test", newModuleCtxTestModule)
	ctx.RegisterTransitionMutator("trans", mockDifferentTransitionMutator{})
	predicateCalled := false
	depsMutator := func(mctx BottomUpMutatorContext) {
		if mctx.ModuleName() == "foo" {
			mctx.AddFarVariationDependenciesIgnoringNamespacesIf([]Variation{
				{Mutator: "trans", Variation: "bar_variant"},
			}, []string{"test"}, nil, func(from Module, to Module) bool {
				predicateCalled = true
				return to.Name() == "bar"
			})
		}
	}
	ctx.RegisterBottomUpMutator("deps", depsMutator)

	runModuleCtxTest(t, ctx)

	if !predicateCalled {
		t.Errorf("expected predicate to be called")
	}

	foo := ctx.moduleGroupFromName("foo", nil).moduleByVariantName("foo_variant")
	bar := ctx.moduleGroupFromName("bar", nil).moduleByVariantName("bar_variant")

	if g, w := foo.forwardDeps, []*moduleInfo{bar}; !reflect.DeepEqual(g, w) {
		t.Fatalf("expected foo deps to be %q, got %q", w, g)
	}
}

type mockDifferentTransitionMutator struct {
	mockTransitionMutator
}

func (mockDifferentTransitionMutator) Split(ctx BaseModuleContext) []TransitionInfo {
	if ctx.ModuleName() == "bar" {
		return []TransitionInfo{testTransitionInfo{variation: "bar_variant"}}
	}
	return []TransitionInfo{testTransitionInfo{variation: "foo_variant"}}
}

func TestInvalidModuleNames(t *testing.T) {
	t.Helper()
	bp := `
		test {
			name: "fo o", // contains space
		}
	`

	mockFS := map[string][]byte{
		"Android.bp": []byte(bp),
	}

	ctx := NewContext()
	ctx.RegisterModuleType("test", newModuleCtxTestModule)

	ctx.MockFileSystem(mockFS)
	_, errs := ctx.ParseFileList(".", []string{"Android.bp"}, nil)

	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "should use a valid name") {
		t.Errorf("Expected invalid name exception, found %s", errs)
	}
}

func TestCheckBlueprintSyntax(t *testing.T) {
	factories := map[string]ModuleFactory{
		"test": newModuleCtxTestModule,
	}

	t.Run("valid", func(t *testing.T) {
		errs := CheckBlueprintSyntax(factories, "path/Blueprint", `
test {
	name: "test",
}
`)
		expectedErrors(t, errs)
	})

	t.Run("syntax error", func(t *testing.T) {
		errs := CheckBlueprintSyntax(factories, "path/Blueprint", `
test {
	name: "test",

`)

		expectedErrors(t, errs, `path/Blueprint:5:1: expected "}", found EOF`)
	})

	t.Run("unknown module type", func(t *testing.T) {
		errs := CheckBlueprintSyntax(factories, "path/Blueprint", `
test2 {
	name: "test",
}
`)

		expectedErrors(t, errs, `path/Blueprint:2:1: unrecognized module type "test2"`)
	})

	t.Run("unknown property name", func(t *testing.T) {
		errs := CheckBlueprintSyntax(factories, "path/Blueprint", `
test {
	nam: "test",
}
`)

		expectedErrors(t, errs, `path/Blueprint:3:5: unrecognized property "nam"`)
	})

	t.Run("invalid property type", func(t *testing.T) {
		errs := CheckBlueprintSyntax(factories, "path/Blueprint", `
test {
	name: false,
}
`)

		expectedErrors(t, errs, `path/Blueprint:3:8: can't assign bool value to string property "name"`)
	})

	t.Run("multiple failures", func(t *testing.T) {
		errs := CheckBlueprintSyntax(factories, "path/Blueprint", `
test {
	name: false,
}

test2 {
	name: false,
}
`)

		expectedErrors(t, errs,
			`path/Blueprint:3:8: can't assign bool value to string property "name"`,
			`path/Blueprint:6:1: unrecognized module type "test2"`,
		)
	})
}

type addNinjaDepsTestModule struct {
	ModuleBase
	SimpleName
}

func addNinjaDepsTestModuleFactory() (Module, []interface{}) {
	module := &addNinjaDepsTestModule{}
	AddLoadHook(module, func(ctx LoadHookContext) {
		ctx.AddNinjaFileDeps("LoadHookContext")
	})
	return module, []interface{}{&module.SimpleName.Properties}
}

func (m *addNinjaDepsTestModule) GenerateBuildActions(ctx ModuleContext) {
	ctx.AddNinjaFileDeps("GenerateBuildActions")
}

func addNinjaDepsTestBottomUpMutator(ctx BottomUpMutatorContext) {
	ctx.AddNinjaFileDeps("BottomUpMutator")
}

type addNinjaDepsTestSingleton struct{}

func addNinjaDepsTestSingletonFactory() Singleton {
	return &addNinjaDepsTestSingleton{}
}

func (s *addNinjaDepsTestSingleton) GenerateBuildActions(ctx SingletonContext) {
	ctx.AddNinjaFileDeps("Singleton")
}

func (s *addNinjaDepsTestSingleton) IncrementalSupported() bool {
	return false
}

func TestAddNinjaFileDeps(t *testing.T) {
	ctx := NewContext()
	ctx.MockFileSystem(map[string][]byte{
		"Android.bp": []byte(`
			test {
			    name: "test",
			}
		`),
	})

	ctx.RegisterModuleType("test", addNinjaDepsTestModuleFactory)
	ctx.RegisterBottomUpMutator("testBottomUpMutator", addNinjaDepsTestBottomUpMutator)
	ctx.RegisterSingletonType("sequentialSingleton", addNinjaDepsTestSingletonFactory, false)
	parseDeps, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	if len(errs) > 0 {
		t.Errorf("unexpected parse errors:")
		for _, err := range errs {
			t.Errorf("  %s", err)
		}
		t.FailNow()
	}

	resolveDeps, errs := ctx.ResolveDependencies(nil)
	if len(errs) > 0 {
		t.Errorf("unexpected dep errors:")
		for _, err := range errs {
			t.Errorf("  %s", err)
		}
		t.FailNow()
	}

	prepareDeps, errs := ctx.PrepareBuildActions(nil)
	if len(errs) > 0 {
		t.Errorf("unexpected prepare errors:")
		for _, err := range errs {
			t.Errorf("  %s", err)
		}
		t.FailNow()
	}

	if g, w := parseDeps, []string{"Android.bp", "LoadHookContext"}; !reflect.DeepEqual(g, w) {
		t.Errorf("ParseBlueprintsFiles: wanted deps %q, got %q", w, g)
	}

	if g, w := resolveDeps, []string{"BottomUpMutator"}; !reflect.DeepEqual(g, w) {
		t.Errorf("ResolveDependencies: wanted deps %q, got %q", w, g)
	}

	if g, w := prepareDeps, []string{"GenerateBuildActions", "Singleton"}; !reflect.DeepEqual(g, w) {
		t.Errorf("PrepareBuildActions: wanted deps %q, got %q", w, g)
	}

}
