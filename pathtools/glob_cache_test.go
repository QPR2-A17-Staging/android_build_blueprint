// Copyright 2025 Google Inc. All rights reserved.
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
	"bufio"
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
)

func TestEncodeDecodeGlobCache(t *testing.T) {
	globs := []GlobResult{
		{
			Args:    GlobArgs{Pattern: "*/*.go", FilterDanglingSymlinks: true},
			Deps:    []string{"a", "b"},
			Matches: []string{"a/a.go", "b/b.go"},
		},
		{
			Args:    GlobArgs{Pattern: "*/*.c", Excludes: []string{"*/a.c", "*/b.c"}, FilterDanglingSymlinks: false, ExpandBraces: true},
			Deps:    []string{"c", "d"},
			Matches: []string{"c/c.c", "d/d.c"},
		},
	}

	buf := &bytes.Buffer{}
	w := bufio.NewWriter(buf)
	encoder, err := newGlobFileEncoder(w)
	if err != nil {
		t.Fatalf("failed to create encoder: %s", err)
	}
	err = encoder.encode(globs)
	if err != nil {
		t.Fatalf("failed to encode globs: %s", err)
	}
	err = w.Flush()
	if err != nil {
		t.Fatalf("failed to flush writer: %s", err)
	}

	r := bufio.NewReader(buf)
	decoder, err := NewGlobFileDecoder(r)
	if err != nil {
		t.Fatalf("failed to create decoder: %s", err)
	}
	i, errPromise := decoder.Iter()
	decodedGlobs := slices.Collect(i)
	if err := errPromise(); err != nil {
		t.Fatalf("failed to decode globs: %s", err)
	}

	if !reflect.DeepEqual(globs, decodedGlobs) {
		t.Errorf("expected globs %#v, got %#v", globs, decodedGlobs)
	}
}

// futureGlobsTimeMicros is set far in the future (~year 33658) so mock filesystem files
// are older than globsTimeMicros, ensuring their dependencies are treated as unchanged.
const futureGlobsTimeMicros int64 = 1000000000000000000

func TestRestoreGlobsFromCache(t *testing.T) {
	mockFS := MockFs(map[string][]byte{
		"a/a.go": []byte("a"),
		"b/b.go": []byte("b"),
	})

	globs := []GlobResult{
		{
			Args:    GlobArgs{Pattern: "a/*.go"},
			Deps:    []string{"a/a.go"},
			Matches: []string{"a/a.go"},
		},
		{
			Args:    GlobArgs{Pattern: "b/*.go"},
			Deps:    []string{"b/b.go"},
			Matches: []string{"b/b.go"},
		},
	}

	buf := &bytes.Buffer{}
	w := bufio.NewWriter(buf)
	encoder, err := newGlobFileEncoder(w)
	if err != nil {
		t.Fatalf("failed to create encoder: %s", err)
	}
	if err := encoder.encode(globs); err != nil {
		t.Fatalf("failed to encode: %s", err)
	}
	w.Flush()

	cacheBytes := buf.Bytes()

	restored, metrics, err := RestoreGlobsFromCache(mockFS, bytes.NewReader(cacheBytes), futureGlobsTimeMicros)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if metrics.CachedGlobs != 2 {
		t.Errorf("expected CachedGlobs 2, got %d", metrics.CachedGlobs)
	}
	if metrics.RestoredGlobs != 2 {
		t.Errorf("expected RestoredGlobs 2, got %d", metrics.RestoredGlobs)
	}
	if len(restored) != 2 {
		t.Errorf("expected 2 restored globs, got %d", len(restored))
	}
}

func TestRestoreGlobsFromCache_StressConcurrent(t *testing.T) {
	numGlobs := 5000
	globs := make([]GlobResult, numGlobs)
	mockFiles := make(map[string][]byte)

	for i := 0; i < numGlobs; i++ {
		path := fmt.Sprintf("dir_%d/file_%d.go", i/100, i)
		mockFiles[path] = []byte("content")
		globs[i] = GlobResult{
			Args:    GlobArgs{Pattern: fmt.Sprintf("dir_%d/*.go", i/100)},
			Deps:    []string{path},
			Matches: []string{path},
		}
	}

	mockFS := MockFs(mockFiles)

	buf := &bytes.Buffer{}
	w := bufio.NewWriter(buf)
	encoder, err := newGlobFileEncoder(w)
	if err != nil {
		t.Fatalf("failed to create encoder: %s", err)
	}
	if err := encoder.encode(globs); err != nil {
		t.Fatalf("failed to encode: %s", err)
	}
	w.Flush()

	cacheBytes := buf.Bytes()

	var wg sync.WaitGroup
	numConcurrency := 20
	errCh := make(chan error, numConcurrency)

	for i := 0; i < numConcurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			restored, metrics, err := RestoreGlobsFromCache(mockFS, bytes.NewReader(cacheBytes), futureGlobsTimeMicros)
			if err != nil {
				errCh <- fmt.Errorf("RestoreGlobsFromCache failed: %w", err)
				return
			}
			if metrics.CachedGlobs != uint64(numGlobs) {
				errCh <- fmt.Errorf("expected CachedGlobs %d, got %d", numGlobs, metrics.CachedGlobs)
				return
			}
			if metrics.RestoredGlobs != uint64(numGlobs) {
				errCh <- fmt.Errorf("expected RestoredGlobs %d, got %d", numGlobs, metrics.RestoredGlobs)
				return
			}
			if len(restored) != numGlobs {
				errCh <- fmt.Errorf("expected %d restored globs, got %d", numGlobs, len(restored))
				return
			}
		}()
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("Concurrent stress test failure: %v", err)
	}
}

func TestRestoreGlobsFromCache_PartialChanged(t *testing.T) {
	mockFS := MockFs(map[string][]byte{
		"a/a.go": []byte("a"),
	})

	globs := []GlobResult{
		{
			Args:    GlobArgs{Pattern: "a/*.go"},
			Deps:    []string{"a/a.go"},
			Matches: []string{"a/a.go"},
		},
		{
			Args:    GlobArgs{Pattern: "missing/*.go"},
			Deps:    []string{"missing/file.go"},
			Matches: []string{"missing/file.go"},
		},
	}

	buf := &bytes.Buffer{}
	w := bufio.NewWriter(buf)
	encoder, err := newGlobFileEncoder(w)
	if err != nil {
		t.Fatalf("failed to create encoder: %s", err)
	}
	if err := encoder.encode(globs); err != nil {
		t.Fatalf("failed to encode: %s", err)
	}
	w.Flush()

	cacheBytes := buf.Bytes()

	// futureGlobsTimeMicros is in the future relative to mockFS, but missing/file.go does not exist so it counts as changed.
	restored, metrics, err := RestoreGlobsFromCache(mockFS, bytes.NewReader(cacheBytes), futureGlobsTimeMicros)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if metrics.CachedGlobs != 2 {
		t.Errorf("expected CachedGlobs 2, got %d", metrics.CachedGlobs)
	}
	if metrics.RestoredGlobs != 1 {
		t.Errorf("expected RestoredGlobs 1, got %d", metrics.RestoredGlobs)
	}
	if len(restored) != 1 {
		t.Errorf("expected 1 restored glob, got %d", len(restored))
	}
}
