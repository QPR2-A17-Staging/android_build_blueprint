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

package blueprint

import (
	"maps"
	"strings"
	"testing"
)

// Helper module types for passive tests
type partialModule struct {
	ModuleBase
	SimpleName
	properties struct {
		Prepartial_deps []string
		Deps            []string
	}
	visited    bool
	topVisited bool
	isVariant1 bool // true if the module is the "1" variation of partialTransitionMutator.
	isVariant2 bool // true if the module is the "2" variation of partialTransitionMutator.
}

func (m *partialModule) GenerateBuildActions(ctx ModuleContext) {
}

func partialDepsMutator(mctx BottomUpMutatorContext) {
	if m, ok := mctx.Module().(*partialModule); ok {
		mctx.AddDependency(mctx.Module(), nil, m.properties.Deps...)
		m.visited = true
	}
}

func preDepsMutator(mctx BottomUpMutatorContext) {
	if m, ok := mctx.Module().(*partialModule); ok {
		mctx.AddDependency(mctx.Module(), nil, m.properties.Prepartial_deps...)
	}
}

func prePartialMutator(mctx BottomUpMutatorContext) {
	// Marker mutator
}

func partialTopDownMutator(mctx BaseModuleContext) {
	if m, ok := mctx.Module().(*partialModule); ok {
		m.topVisited = true
	}
}

func newPartialModule() (Module, []interface{}) {
	m := &partialModule{}
	return m, []interface{}{&m.properties, &m.SimpleName.Properties}
}

func TestParallelVisit_PassiveModules(t *testing.T) {
	testCases := []struct {
		name                  string
		bp                    string
		activeGroups          []string
		expectedVisits        map[string]bool
		expectedTopDownVisits map[string]bool
		expectError           string
	}{
		{
			name: "default all visited",
			bp: `
				partial_module { name: "a1" }
				partial_module { name: "p1" }
			`,
			expectedVisits: map[string]bool{"a1": true, "p1": true},
		},
		{
			name: "all active visited",
			bp: `
				partial_module { name: "a1" }
				partial_module { name: "p1" }
			`,
			activeGroups:   []string{"a1", "p1"},
			expectedVisits: map[string]bool{"a1": true, "p1": true},
		},
		{
			name: "all passive report error",
			bp: `
				partial_module { name: "a1" }
				partial_module { name: "p1" }
			`,
			activeGroups: []string{"a2"},
			expectError:  "the requested targets are not found: [a2]",
		},
		{
			name: "passive activated by active",
			bp: `
				partial_module { name: "p1" }
				partial_module { name: "a1", deps: ["p1"] }
			`,
			activeGroups:   []string{"a1"},
			expectedVisits: map[string]bool{"a1": true, "p1": true},
		},
		{
			name: "passive not activated by active",
			bp: `
				partial_module { name: "p1" }
				partial_module { name: "a1" }
			`,
			activeGroups:   []string{"a1"},
			expectedVisits: map[string]bool{"a1": true, "p1": false},
		},
		{
			name: "transitive passive activation",
			bp: `
				partial_module { name: "p1", deps: ["p2"] }
				partial_module { name: "p2", deps: ["p3"] }
				partial_module { name: "p3" }
				partial_module { name: "a1", deps: ["p1"] }
			`,
			activeGroups:   []string{"a1"},
			expectedVisits: map[string]bool{"a1": true, "p1": true, "p2": true, "p3": true},
		},
		{
			name: "transitive passive activation with existing active dep",
			bp: `
				partial_module { name: "p1", prepartial_deps: ["p2"] }
				partial_module { name: "p2" }
				partial_module { name: "a1", deps: ["p1"] }
			`,
			activeGroups:   []string{"a1"},
			expectedVisits: map[string]bool{"a1": true, "p1": true, "p2": true},
		},
		{
			name: "pre-existing passive dependency active",
			bp: `
				partial_module { name: "a1", prepartial_deps: ["p1"] }
				partial_module { name: "p1" }
			`,
			activeGroups:   []string{"a1"},
			expectedVisits: map[string]bool{"a1": true, "p1": true},
		},
		{
			name: "passive rdep ignored",
			bp: `
				partial_module { name: "a1", deps: ["p1"] }
				partial_module { name: "r1", prepartial_deps: ["p1"] }
				partial_module { name: "p1" }
			`,
			activeGroups:          []string{"a1"},
			expectedVisits:        map[string]bool{"a1": true, "p1": true, "r1": false},
			expectedTopDownVisits: map[string]bool{"a1": true, "p1": true, "r1": false},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewContext()
			ctx.RegisterModuleType("partial_module", newPartialModule)

			ctx.RegisterBottomUpMutator("pre_deps", preDepsMutator).UsesCreateModule()
			ctx.RegisterBottomUpMutator("pre_partial", prePartialMutator).PrePartial()
			ctx.RegisterBottomUpMutator("partial_deps", partialDepsMutator)
			ctx.registerTransitionPropagateMutator("partial_topdown", partialTopDownMutator)

			mockFS := map[string][]byte{
				"Android.bp": []byte(tc.bp),
			}
			ctx.MockFileSystem(mockFS)

			ctx.partialAnalysisTargets = tc.activeGroups
			_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
			if len(errs) > 0 {
				t.Fatalf("ParseBlueprintsFiles failed: %v", errs)
			}

			_, resErrs := ctx.ResolveDependencies(nil)
			errs = append(errs, resErrs...)

			if len(errs) == 0 {
				visitedMap := make(map[string]bool)

				for _, group := range ctx.moduleGroups {
					if len(group.modules) > 0 {
						for _, module := range group.modules {
							visitedMap[module.Name()] = module.logicModule.(*partialModule).visited
						}
					} else {
						visitedMap[group.name] = false
					}
				}

				// Check visits
				if !maps.Equal(visitedMap, tc.expectedVisits) {
					t.Errorf("modules were not visited as expected: %v, %v", tc.expectedVisits, visitedMap)
				}

				if len(tc.expectedTopDownVisits) > 0 {
					visitedMap = make(map[string]bool)

					for _, group := range ctx.moduleGroups {
						if len(group.modules) > 0 {
							for _, module := range group.modules {
								visitedMap[module.Name()] = module.logicModule.(*partialModule).topVisited
							}
						} else {
							visitedMap[group.name] = false
						}
					}

					// Check visits
					if !maps.Equal(visitedMap, tc.expectedTopDownVisits) {
						t.Errorf("modules were not visited as expected: %v, %v", tc.expectedTopDownVisits, visitedMap)
					}
				}
			}

			if tc.expectError != "" {
				if len(errs) == 0 {
					t.Errorf("Expected errors containing %q, but got none", tc.expectError)
				} else {
					found := false
					for _, err := range errs {
						if strings.Contains(err.Error(), tc.expectError) {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("Expected errors containing %q, but got: %v", tc.expectError, errs)
					}
				}
			} else {
				if len(errs) > 0 {
					t.Errorf("Unexpected errors: %v", errs)
				}
			}
		})
	}
}

func TestCreatedByMutatorFlag(t *testing.T) {
	ctx := NewContext()
	ctx.RegisterModuleType("partial_module", newPartialModule)

	ctx.RegisterBottomUpMutator("creator", func(mctx BottomUpMutatorContext) {
		if mctx.ModuleName() == "parsed" {
			mctx.CreateModule(newPartialModule, "partial_module", &struct {
				Name string
			}{Name: "created"})
		}
	}).UsesCreateModule()

	mockFS := map[string][]byte{
		"Android.bp": []byte(`
			partial_module {
				name: "parsed",
			}
		`),
	}
	ctx.MockFileSystem(mockFS)

	_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	assertNoErrors(t, errs)

	_, errs = ctx.ResolveDependencies(nil)
	assertNoErrors(t, errs)

	parsedGroup := ctx.moduleGroupFromName("parsed", nil)
	if parsedGroup == nil {
		t.Fatal("Module 'parsed' not found")
	}
	if parsedGroup.createdByMutator {
		t.Errorf("Module 'parsed' should not have createdByMutator flag set")
	}

	createdGroup := ctx.moduleGroupFromName("created", nil)
	if createdGroup == nil {
		t.Fatal("Module 'created' not found")
	}
	if !createdGroup.createdByMutator {
		t.Errorf("Module 'created' should have createdByMutator flag set")
	}
}

// partialTransitionInfo implements TransitionInfo for testing.
type partialTransitionInfo struct {
	varName string
}

func (p partialTransitionInfo) Variation() string {
	return p.varName
}

func (p partialTransitionInfo) MatchesAny() bool {
	return false
}

// partialTransitionMutator is a TransitionMutator that supports SplitOnDemand,
// used to test on-demand variant creation logic.
type partialTransitionMutator struct {
	splitOnDemand []string
}

func (p *partialTransitionMutator) Split(ctx BaseModuleContext) []TransitionInfo {
	// Always create the empty variation.
	return []TransitionInfo{partialTransitionInfo{""}}
}

func (p *partialTransitionMutator) SplitOnDemand(ctx BaseModuleContext) []TransitionInfo {
	// Provide additional variations that can be created ad-hoc.
	var res []TransitionInfo
	for _, s := range p.splitOnDemand {
		res = append(res, partialTransitionInfo{s})
	}
	return res
}

func (p *partialTransitionMutator) OutgoingTransition(ctx OutgoingTransitionContext, source TransitionInfo) TransitionInfo {
	return source
}

func (p *partialTransitionMutator) IncomingTransition(ctx IncomingTransitionContext, incoming TransitionInfo) TransitionInfo {
	return incoming
}

func (p *partialTransitionMutator) Mutate(ctx BottomUpMutatorContext, info TransitionInfo) {
	// Mark if this is the "1" or "2" variation to help test logic.
	if info.Variation() == "1" {
		ctx.Module().(*partialModule).isVariant1 = true
	}
	if info.Variation() == "2" {
		ctx.Module().(*partialModule).isVariant2 = true
	}
}

func (p *partialTransitionMutator) TransitionInfoFromVariation(variation string) (TransitionInfo, error) {
	return partialTransitionInfo{variation}, nil
}

// TestSkipRerunOnDemand_Validation verifies that registering a mutator with
// SkipRerunOnDemand after the partial analysis boundary triggers a panic.
func TestSkipRerunOnDemand_Validation(t *testing.T) {
	ctx := NewContext()
	ctx.RegisterModuleType("partial_module", newPartialModule)

	// Define the boundary.
	ctx.RegisterBottomUpMutator("boundary", func(mctx BottomUpMutatorContext) {}).PrePartial()

	// Register an invalid mutator after the boundary.
	ctx.RegisterBottomUpMutator("invalid", func(mctx BottomUpMutatorContext) {}).SkipRerunOnDemand()

	ctx.RegisterTransitionMutator("v", &partialTransitionMutator{
		splitOnDemand: []string{"1"},
	})

	ctx.RegisterBottomUpMutator("trigger", func(mctx BottomUpMutatorContext) {
		if mctx.ModuleName() == "a" {
			mctx.AddVariationDependencies([]Variation{{"v", "1"}}, nil, "a")
		}
	})

	mockFS := map[string][]byte{
		"Android.bp": []byte(`partial_module { name: "a" }`),
	}
	ctx.MockFileSystem(mockFS)

	_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	assertNoErrors(t, errs)

	_, errs = ctx.ResolveDependencies(nil)
	if len(errs) == 0 {
		t.Errorf("Expected errors in ResolveDependencies, but it succeeded")
	} else {
		found := false
		for _, err := range errs {
			if strings.Contains(err.Error(), "SkipRerunOnDemand can only be used on mutators that run at or before the partial analysis boundary") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected SkipRerunOnDemand error, but got: %v", errs)
		}
	}
}

// TestSkipRerunOnDemand_Valid verifies that SkipRerunOnDemand is allowed
// for mutators running at or before the partial analysis boundary.
func TestSkipRerunOnDemand_Valid(t *testing.T) {
	ctx := NewContext()
	ctx.RegisterModuleType("partial_module", newPartialModule)

	// Valid: before the boundary.
	ctx.RegisterBottomUpMutator("valid_before", func(mctx BottomUpMutatorContext) {}).SkipRerunOnDemand()

	// Valid: at the boundary.
	ctx.RegisterBottomUpMutator("boundary", func(mctx BottomUpMutatorContext) {}).PrePartial().SkipRerunOnDemand()

	mockFS := map[string][]byte{
		"Android.bp": []byte(`partial_module { name: "a" }`),
	}
	ctx.MockFileSystem(mockFS)

	_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	assertNoErrors(t, errs)

	_, errs = ctx.ResolveDependencies(nil)
	assertNoErrors(t, errs)
}

type testSingleton struct {
}

func (s *testSingleton) GenerateBuildActions(ctx SingletonContext) {
}

func (s *testSingleton) IncrementalSupported() bool {
	return false
}

// TestPartialAnalysis_SupportTargets verifies that modules listed in
// supportAnalysisTargets and modules with "prebuilt_" prefix are activated
// even if they are not in the transitive closure of partialAnalysisTargets.
func TestPartialAnalysis_SupportTargets(t *testing.T) {
	bp := `
		partial_module { name: "target" }
		partial_module { name: "support" }
		partial_module { name: "other" }
	`
	ctx := NewContext()
	ctx.RegisterModuleType("partial_module", newPartialModule)
	// Trigger partial analysis logic by registering a PrePartial mutator.
	ctx.RegisterBottomUpMutator("pre_partial", func(mctx BottomUpMutatorContext) {}).PrePartial()
	ctx.RegisterBottomUpMutator("marker", func(mctx BottomUpMutatorContext) {
		mctx.Module().(*partialModule).visited = true
	})

	mockFS := map[string][]byte{
		"Android.bp": []byte(bp),
	}
	ctx.MockFileSystem(mockFS)

	ctx.SetPartialAnalysisTargets("target")
	ctx.SetMandatoryAnalysisTargets([]string{"support"})

	_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	assertNoErrors(t, errs)

	_, errs = ctx.ResolveDependencies(nil)
	assertNoErrors(t, errs)

	activeModules := make(map[string]bool)
	for _, group := range ctx.moduleGroups {
		if len(group.modules) > 0 {
			activeModules[group.name] = true
		}
	}

	expectedActive := map[string]bool{
		"target":  true,
		"support": true,
		"other":   false,
	}

	for name, want := range expectedActive {
		if got := activeModules[name]; got != want {
			t.Errorf("module %q: expected active=%v, got %v", name, want, got)
		}
	}
}

// TestPartialAnalysis_SingletonToolDeps verifies that tool dependencies of
// singletons that support partial analysis are automatically activated.
func TestPartialAnalysis_SingletonToolDeps(t *testing.T) {
	bp := `
		partial_module { name: "tool" }
		partial_module { name: "target" }
	`
	ctx := NewContext()
	ctx.RegisterModuleType("partial_module", newPartialModule)
	ctx.RegisterBottomUpMutator("pre_partial", func(mctx BottomUpMutatorContext) {}).PrePartial()
	ctx.RegisterBottomUpMutator("marker", func(mctx BottomUpMutatorContext) {
		mctx.Module().(*partialModule).visited = true
	})

	ctx.RegisterSingletonType("partial_singleton", func() Singleton {
		return &testSingleton{}
	}, false).SupportsPartial().AddToolDeps("tool")

	mockFS := map[string][]byte{
		"Android.bp": []byte(bp),
	}
	ctx.MockFileSystem(mockFS)

	ctx.SetPartialAnalysisTargets("target")

	_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	assertNoErrors(t, errs)

	_, errs = ctx.ResolveDependencies(nil)
	assertNoErrors(t, errs)

	activeModules := make(map[string]bool)
	for _, group := range ctx.moduleGroups {
		if len(group.modules) > 0 {
			activeModules[group.name] = true
		}
	}

	if !activeModules["tool"] {
		t.Errorf("module 'tool' should be active because it is a tool dependency of a partial-supporting singleton")
	}
}

// TestHasMutatorFinished_CurrentMutator verifies that HasMutatorFinished
// returns false for the currently running mutator.
func TestHasMutatorFinished_CurrentMutator(t *testing.T) {
	ctx := NewContext()
	ctx.RegisterModuleType("partial_module", newPartialModule)

	// Use PrePartial to force m1 and m2 into different groups to test "finished" state.
	ctx.RegisterBottomUpMutator("m1", func(mctx BottomUpMutatorContext) {
		if mctx.HasMutatorFinished("m1") {
			mctx.ModuleErrorf("m1 should not be finished while running m1")
		}
	}).PrePartial()

	ctx.RegisterBottomUpMutator("m2", func(mctx BottomUpMutatorContext) {
		if !mctx.HasMutatorFinished("m1") {
			mctx.ModuleErrorf("m1 should be finished while running m2")
		}
		if mctx.HasMutatorFinished("m2") {
			mctx.ModuleErrorf("m2 should not be finished while running m2")
		}
	})

	mockFS := map[string][]byte{
		"Android.bp": []byte(`partial_module { name: "a" }`),
	}
	ctx.MockFileSystem(mockFS)

	_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	assertNoErrors(t, errs)

	_, errs = ctx.ResolveDependencies(nil)
	assertNoErrors(t, errs)
}

// TestOnDemandVariant_AdHocVariationsCacheKey verifies that the on-demand
// variant cache key correctly includes requestedVariations, allowing
// different ad-hoc variations of the same module to be created and cached
// independently.
func TestOnDemandVariant_AdHocVariationsCacheKey(t *testing.T) {
	ctx := NewContext()
	ctx.RegisterModuleType("partial_module", newPartialModule)

	ctx.RegisterTransitionMutator("v", &partialTransitionMutator{
		splitOnDemand: []string{"1", "2"},
	})

	ctx.RegisterBottomUpMutator("trigger", func(mctx BottomUpMutatorContext) {
		if mctx.ModuleName() == "a" && !mctx.Module().(*partialModule).isVariant1 && !mctx.Module().(*partialModule).isVariant2 {
			// Trigger on-demand creation of "p" with variation "1" and "2".
			// These should be distinct in the cache.
			mctx.AddVariationDependencies([]Variation{{"v", "1"}}, nil, "p")
			mctx.AddVariationDependencies([]Variation{{"v", "2"}}, nil, "p")
		}
	})

	mockFS := map[string][]byte{
		"Android.bp": []byte(`
			partial_module { name: "a" }
			partial_module { name: "p" }
		`),
	}
	ctx.MockFileSystem(mockFS)

	_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	assertNoErrors(t, errs)

	_, errs = ctx.ResolveDependencies(nil)
	assertNoErrors(t, errs)

	pGroup := ctx.moduleGroupFromName("p", nil)
	var v1, v2 bool
	for _, m := range pGroup.modules {
		if m.variant.variations.get("v") == "1" {
			v1 = true
		}
		if m.variant.variations.get("v") == "2" {
			v2 = true
		}
	}

	if !v1 || !v2 {
		t.Errorf("Expected both v:1 and v:2 variants for p, but got v1=%v, v2=%v", v1, v2)
	}
}

type skipPartialSingleton struct {
	visited bool
}

func (s *skipPartialSingleton) GenerateBuildActions(ctx SingletonContext) {
	s.visited = true
}

func (s *skipPartialSingleton) IncrementalSupported() bool {
	return false
}

// TestPartialAnalysis_SkipPartial verifies that singletons marked with
// SkipPartial are skipped during partial analysis.
func TestPartialAnalysis_SkipPartial(t *testing.T) {
	ctx := NewContext()
	ctx.RegisterModuleType("partial_module", newPartialModule)
	ctx.RegisterBottomUpMutator("pre_partial", func(mctx BottomUpMutatorContext) {}).PrePartial()

	singleton := &skipPartialSingleton{}
	ctx.RegisterSingletonType("skip_singleton", func() Singleton {
		return singleton
	}, false).SkipPartial()

	mockFS := map[string][]byte{
		"Android.bp": []byte(`partial_module { name: "target" }`),
	}
	ctx.MockFileSystem(mockFS)

	ctx.SetPartialAnalysisTargets("target")

	_, errs := ctx.ParseBlueprintsFiles("Android.bp", nil)
	assertNoErrors(t, errs)

	_, errs = ctx.PrepareBuildActions(nil)
	assertNoErrors(t, errs)

	if singleton.visited {
		t.Errorf("singleton marked with SkipPartial should not have been visited during partial analysis")
	}
}
