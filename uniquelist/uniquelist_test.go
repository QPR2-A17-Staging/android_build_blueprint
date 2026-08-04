// Copyright 2024 Google Inc. All rights reserved.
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

package uniquelist

import (
	"fmt"
	"slices"
	"testing"
)

func ExampleUniqueList() {
	a := []string{"a", "b", "c", "d"}
	uniqueA := Make(a)
	b := slices.Clone(a)
	uniqueB := Make(b)
	fmt.Println(uniqueA == uniqueB)
	fmt.Println(uniqueA.ToSlice())

	// Output: true
	// [a b c d]
}

func testSlice(n int) []int {
	var slice []int
	for i := 0; i < n; i++ {
		slice = append(slice, i)
	}
	return slice
}

func TestUniqueList(t *testing.T) {
	testCases := []struct {
		name string
		in   []int
	}{
		{
			name: "nil",
			in:   nil,
		},
		{
			name: "zero",
			in:   []int{},
		},
		{
			name: "one",
			in:   testSlice(1),
		},
		{
			name: "small",
			in:   testSlice(8),
		},
		{
			name: "large",
			in:   testSlice(1000),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			uniqueList := Make(slices.Clone(testCase.in))
			uniqueList2 := Make(slices.Clone(testCase.in))

			if uniqueList != uniqueList2 {
				t.Errorf("uniqueList != uniqueList2")
			}

			if g, w := uniqueList.ToSlice(), testCase.in; !slices.Equal(g, w) {
				t.Errorf("incorrect ToSlice()\nwant: %q\ngot:  %q", w, g)
			}

			if g, w := slices.Collect(uniqueList.Iter()), testCase.in; !slices.Equal(g, w) {
				t.Errorf("incorrect Iter()\nwant: %q\ngot:  %q", w, g)
			}

			if g, w := uniqueList.AppendTo([]int{-1}), append([]int{-1}, testCase.in...); !slices.Equal(g, w) {
				t.Errorf("incorrect Iter()\nwant: %q\ngot:  %q", w, g)
			}

			if g, w := uniqueList.Len(), len(testCase.in); g != w {
				t.Errorf("incorrect Len(), want %v, got %v", w, g)
			}

			if g, w := uniqueList.IsEmpty(), len(testCase.in) == 0; g != w {
				t.Errorf("incorrect IsEmpty(), want %v, got %v", w, g)
			}

			// Verify that IsEmpty() matches (Len() == 0)
			if uniqueList.IsEmpty() != (uniqueList.Len() == 0) {
				t.Errorf("IsEmpty() != (Len() == 0), IsEmpty() = %v, Len() = %v", uniqueList.IsEmpty(), uniqueList.Len())
			}
		})
	}

	t.Run("zeroValue", func(t *testing.T) {
		var zero UniqueList[int]
		if !zero.IsEmpty() {
			t.Errorf("expected zero value UniqueList to be empty")
		}
		if zero.Len() != 0 {
			t.Errorf("expected zero value UniqueList Len() to be 0, got %d", zero.Len())
		}
		if zero.IsEmpty() != (zero.Len() == 0) {
			t.Errorf("IsEmpty() != (Len() == 0) for zero value UniqueList")
		}
	})
}

func TestUniqueListZeroEquivalence(t *testing.T) {
	var zero UniqueList[int]

	testCases := []struct {
		name       string
		uniqueList UniqueList[int]
	}{
		{
			name:       "zero value declaration",
			uniqueList: zero,
		},
		{
			name:       "Make with nil",
			uniqueList: Make[int](nil),
		},
		{
			name:       "Make with empty literal []int{}",
			uniqueList: Make[int]([]int{}),
		},
		{
			name:       "Make with make([]int, 0)",
			uniqueList: Make[int](make([]int, 0)),
		},
		{
			name:       "Make with make([]int, 0, 10) non-zero capacity",
			uniqueList: Make[int](make([]int, 0, 10)),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.uniqueList != zero {
				t.Errorf("expected UniqueList to be equal (==) to zero value UniqueList, got %v", tc.uniqueList)
			}
			if !tc.uniqueList.IsEmpty() {
				t.Errorf("expected IsEmpty() to be true")
			}
		})
	}
}
