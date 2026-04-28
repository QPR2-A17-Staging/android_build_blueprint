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
					for _, module := range group.modules {
						visitedMap[module.Name()] = module.logicModule.(*partialModule).visited
					}
				}

				// Check visits
				if !maps.Equal(visitedMap, tc.expectedVisits) {
					t.Errorf("modules were not visited as expected: %v, %v", tc.expectedVisits, visitedMap)
				}

				if len(tc.expectedTopDownVisits) > 0 {
					visitedMap = make(map[string]bool)

					for _, group := range ctx.moduleGroups {
						for _, module := range group.modules {
							visitedMap[module.Name()] = module.logicModule.(*partialModule).topVisited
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
