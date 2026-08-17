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

package blueprint

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"unsafe"

	"github.com/akrylysov/pogreb"

	"github.com/google/blueprint/dbtools"
	"github.com/google/blueprint/gobtools"
	"github.com/google/blueprint/pool"
	"github.com/google/blueprint/proptools"
	"github.com/google/blueprint/syncmap"
)

//go:generate go run ./gobtools/codegen

const moduleActionsDbName = "module_actions.db"
const singletonActionsDbName = "singleton_actions.db"
const referencesDbName = "references.db"
const ninjaDbShardCount = 10
const providerDbShardCount = 10

func ninjaDbShardName(i int) string {
	return fmt.Sprintf("ninja.%d.db", i)
}

func getNinjaDbShardNames() []string {
	names := make([]string, ninjaDbShardCount)
	for i := 0; i < ninjaDbShardCount; i++ {
		names[i] = ninjaDbShardName(i)
	}
	return names
}

func getNinjaShardIndex(key *DataCacheKey) int {
	hasher := fnv.New64a()
	_, _ = hasher.Write(key.bytes())
	return int(hasher.Sum64() % uint64(ninjaDbShardCount))
}

func providerDbShardName(i int) string {
	return fmt.Sprintf("providers.%d.db", i)
}

func getProviderDbShardNames() []string {
	names := make([]string, providerDbShardCount)
	for i := 0; i < providerDbShardCount; i++ {
		names[i] = providerDbShardName(i)
	}
	return names
}

func getProviderShardIndex(hash proptools.Hash) int {
	return int(hash[0] % uint64(providerDbShardCount))
}

var IncrementalInfoDbNames = append(append([]string{
	moduleActionsDbName,
	singletonActionsDbName,
	referencesDbName,
}, getProviderDbShardNames()...), getNinjaDbShardNames()...)

// @auto-generate: gob
type DataCacheKey struct {
	Id string
}

func (k *DataCacheKey) bytes() []byte {
	return unsafe.Slice(unsafe.StringData(k.Id), len(k.Id))
}

type ProviderCacheKey struct {
	DataCacheKey
	ProviderId int
}

func (k *ProviderCacheKey) bytes() []byte {
	buf := make([]byte, len(k.DataCacheKey.Id), len(k.DataCacheKey.Id)+8)
	copy(buf, k.DataCacheKey.bytes())
	buf = binary.LittleEndian.AppendUint64(buf, uint64(k.ProviderId))
	return buf
}

// @auto-generate: gob
type CachedProvider struct {
	Id    *providerKey
	Value any
}

// @auto-generate: gob
type ProviderHash struct {
	Id   *providerKey
	Hash proptools.Hash
}

// @auto-generate: gob
type ModuleActionCachedData struct {
	InputHash        proptools.Hash
	ProviderHashes   []ProviderHash
	OrderOnlyStrings []string
	GlobCache        []globResultCache
	NinjaFileDeps    []string
}

// @auto-generate: gob
type SingletonActionCachedData struct {
	ProviderHashes           []ProviderHash
	DependencyProviderHashes map[int]proptools.Hash
	GlobCache                []globResultCache
	NinjaFileDeps            []string
}

const maxChunkSize = 32 << 20 // 32 MB
var chunkMagic = []byte("CHUNKS\x01")

func makeChunkKey(key []byte, chunkIndex int) []byte {
	chunkKey := make([]byte, len(key)+4)
	copy(chunkKey, key)
	binary.LittleEndian.PutUint32(chunkKey[len(key):], uint32(chunkIndex))
	return chunkKey
}

func isChunkManifest(v []byte) bool {
	return len(v) == len(chunkMagic)+8+4 && bytes.HasPrefix(v, chunkMagic)
}

func parseChunkManifest(v []byte) (totalSize uint64, numChunks uint32, err error) {
	if !isChunkManifest(v) {
		return 0, 0, fmt.Errorf("invalid chunk manifest")
	}
	offset := len(chunkMagic)
	totalSize = binary.LittleEndian.Uint64(v[offset : offset+8])
	offset += 8
	numChunks = binary.LittleEndian.Uint32(v[offset : offset+4])
	return totalSize, numChunks, nil
}

func putChunked(db dbtools.KeyValueStore, key []byte, val []byte) error {
	if len(val) <= maxChunkSize {
		return db.Put(key, val)
	}

	totalSize := len(val)
	numChunks := (totalSize + maxChunkSize - 1) / maxChunkSize

	for i := 0; i < numChunks; i++ {
		start := i * maxChunkSize
		end := start + maxChunkSize
		if end > totalSize {
			end = totalSize
		}
		chunkKey := makeChunkKey(key, i)
		if err := db.Put(chunkKey, val[start:end]); err != nil {
			return fmt.Errorf("failed to write chunk %d/%d (size %d bytes): %w", i, numChunks, end-start, err)
		}
	}

	manifest := make([]byte, 0, len(chunkMagic)+8+4)
	manifest = append(manifest, chunkMagic...)
	manifest = binary.LittleEndian.AppendUint64(manifest, uint64(totalSize))
	manifest = binary.LittleEndian.AppendUint32(manifest, uint32(numChunks))

	return db.Put(key, manifest)
}

func getChunked(db dbtools.KeyValueStore, key []byte) ([]byte, error) {
	v, err := db.Get(key)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}
	if isChunkManifest(v) {
		totalSize, numChunks, err := parseChunkManifest(v)
		if err != nil {
			return nil, err
		}
		fullData := make([]byte, 0, totalSize)
		for i := 0; i < int(numChunks); i++ {
			chunkKey := makeChunkKey(key, i)
			chunkVal, err := db.Get(chunkKey)
			if err != nil {
				return nil, fmt.Errorf("failed to read chunk %d/%d: %w", i, numChunks, err)
			}
			if chunkVal == nil {
				return nil, fmt.Errorf("missing chunk %d/%d for key %v", i, numChunks, key)
			}
			fullData = append(fullData, chunkVal...)
		}
		return fullData, nil
	}
	return v, nil
}

// A dbWriteRequest is passed to providerDbWriters() through providerWriterChs to write a key-value pair to a database.
type dbWriteRequest struct {
	key   proptools.Hash
	value *bytes.Buffer
}

type KeyValueStoreCache struct {
	moduleActionsDb    dbtools.KeyValueStore
	singletonActionsDb dbtools.KeyValueStore
	// Use a separate DB for providers so that we only read them when necessary.
	providerDbs  []dbtools.KeyValueStore
	referencesDb dbtools.KeyValueStore
	ninjaDbs     []dbtools.KeyValueStore

	providerWriterChs   []chan dbWriteRequest
	providerWriterDones []chan bool

	hashesInProviderDbs  []map[proptools.Hash]struct{}
	cachedProviderHashes syncmap.SyncMap[proptools.Hash, CachedProvider]
}

var bufferPool = pool.New[bytes.Buffer]()

func (b *KeyValueStoreCache) initProviderHashes() {
	b.hashesInProviderDbs = make([]map[proptools.Hash]struct{}, providerDbShardCount)
	for i := 0; i < providerDbShardCount; i++ {
		b.hashesInProviderDbs[i] = make(map[proptools.Hash]struct{})
	}
}

func (b *KeyValueStoreCache) openForTests() error {
	b.initProviderHashes()
	b.providerDbWriters()
	b.moduleActionsDb = &dbtools.InMemKeyValueStore{}
	b.singletonActionsDb = &dbtools.InMemKeyValueStore{}
	b.providerDbs = make([]dbtools.KeyValueStore, providerDbShardCount)
	for i := 0; i < providerDbShardCount; i++ {
		b.providerDbs[i] = &dbtools.InMemKeyValueStore{}
	}
	b.referencesDb = &dbtools.InMemKeyValueStore{}
	b.ninjaDbs = make([]dbtools.KeyValueStore, ninjaDbShardCount)
	for i := 0; i < ninjaDbShardCount; i++ {
		b.ninjaDbs[i] = &dbtools.InMemKeyValueStore{}
	}
	return nil
}

func (b *KeyValueStoreCache) open(dbPath string) error {
	b.initProviderHashes()
	b.providerDbWriters()
	b.providerDbs = make([]dbtools.KeyValueStore, providerDbShardCount)
	b.ninjaDbs = make([]dbtools.KeyValueStore, ninjaDbShardCount)
	openErrs := []error{
		openDb(dbPath, moduleActionsDbName, &b.moduleActionsDb),
		openDb(dbPath, singletonActionsDbName, &b.singletonActionsDb),
		openDb(dbPath, referencesDbName, &b.referencesDb),
	}
	for i := 0; i < providerDbShardCount; i++ {
		openErrs = append(openErrs, openDb(dbPath, providerDbShardName(i), &b.providerDbs[i]))
	}
	for i := 0; i < ninjaDbShardCount; i++ {
		openErrs = append(openErrs, openDb(dbPath, ninjaDbShardName(i), &b.ninjaDbs[i]))
	}
	return errors.Join(openErrs...)
}

// providerDbWriters starts background goroutines that take write requests from
// b.providerWriterChs and write them to the database.  It avoids lock contention
// on the databases by running a dedicated writer goroutine per shard, and verifies
// that a given provider hash is only written once.
func (b *KeyValueStoreCache) providerDbWriters() {
	b.providerWriterChs = make([]chan dbWriteRequest, providerDbShardCount)
	b.providerWriterDones = make([]chan bool, providerDbShardCount)
	for i := 0; i < providerDbShardCount; i++ {
		shardIdx := i
		b.providerWriterChs[shardIdx] = make(chan dbWriteRequest, 1000)
		b.providerWriterDones[shardIdx] = make(chan bool)
		go func() {
			defer close(b.providerWriterDones[shardIdx])
			for req := range b.providerWriterChs[shardIdx] {
				b.handleDbWriteRequest(shardIdx, req)
			}
		}()
	}
}

func (b *KeyValueStoreCache) handleDbWriteRequest(shardIdx int, req dbWriteRequest) {
	// The request contains a buffer in req.value that should be returned to the pool.
	defer bufferPool.Put(req.value)

	if _, stored := b.hashesInProviderDbs[shardIdx][req.key]; stored {
		return
	}
	b.hashesInProviderDbs[shardIdx][req.key] = struct{}{}
	err := putChunked(b.providerDbs[shardIdx], req.key.Bytes(), req.value.Bytes())
	if err != nil {
		panic(err)
	}
}

func openDb(dbPath string, dbName string, dbToOpen *dbtools.KeyValueStore) error {
	if *dbToOpen != nil {
		panic(fmt.Errorf("db %s is already open", dbName))
	}
	db, err := pogreb.Open(filepath.Join(dbPath, dbName), nil)
	if err != nil {
		return err
	}
	*dbToOpen = db
	return nil
}

func (b *KeyValueStoreCache) flush() {
	// Close the providerWriterChs.  Any calls to write() concurrent with the call to flush() may panic.
	for _, ch := range b.providerWriterChs {
		close(ch)
	}
	// Wait for the providerDbWriters goroutines to finish.
	for _, done := range b.providerWriterDones {
		<-done
	}
	// Restart the providerDbWriters goroutines
	b.providerDbWriters()
}

func (b *KeyValueStoreCache) close() error {
	// Close the providerWriterChs.  Any calls to write() after this will panic.
	for _, ch := range b.providerWriterChs {
		close(ch)
	}
	// Wait for the providerDbWriters goroutines to finish.
	for _, done := range b.providerWriterDones {
		<-done
	}
	closeErrs := []error{
		b.moduleActionsDb.Close(),
		b.singletonActionsDb.Close(),
		b.referencesDb.Close(),
	}
	for _, db := range b.providerDbs {
		if db != nil {
			closeErrs = append(closeErrs, db.Close())
		}
	}
	for _, db := range b.ninjaDbs {
		if db != nil {
			closeErrs = append(closeErrs, db.Close())
		}
	}
	return errors.Join(closeErrs...)
}

func (b *KeyValueStoreCache) reset(c *Context, dbPath string) error {
	c.BeginEvent("reset_build_action_cache")
	defer c.EndEvent("reset_build_action_cache")

	removeErrs := []error{
		c.fs.Remove(filepath.Join(dbPath, moduleActionsDbName)),
		c.fs.Remove(filepath.Join(dbPath, singletonActionsDbName)),
		c.fs.Remove(filepath.Join(dbPath, referencesDbName)),
	}
	for i := 0; i < providerDbShardCount; i++ {
		removeErrs = append(removeErrs, c.fs.Remove(filepath.Join(dbPath, providerDbShardName(i))))
	}
	for i := 0; i < ninjaDbShardCount; i++ {
		removeErrs = append(removeErrs, c.fs.Remove(filepath.Join(dbPath, ninjaDbShardName(i))))
	}
	return errors.Join(removeErrs...)
}

func (b *KeyValueStoreCache) readModuleBuildAction(ctx gobtools.EncContext, key *DataCacheKey) (*ModuleActionCachedData, error) {
	var ret ModuleActionCachedData
	if ok, err := read(ctx, b.moduleActionsDb, key.bytes(), &ret); err != nil {
		return nil, err
	} else if !ok {
		return nil, nil
	}
	return &ret, nil
}

func (b *KeyValueStoreCache) readNinjaStatements(key *DataCacheKey) ([]byte, error) {
	shardIdx := getNinjaShardIndex(key)
	return getChunked(b.ninjaDbs[shardIdx], key.bytes())
}

func (b *KeyValueStoreCache) readSingletonBuildAction(ctx gobtools.EncContext, key *DataCacheKey) (*SingletonActionCachedData, error) {
	var ret SingletonActionCachedData
	if ok, err := read(ctx, b.singletonActionsDb, key.bytes(), &ret); err != nil {
		return nil, err
	} else if !ok {
		return nil, nil
	}
	return &ret, nil
}

func (b *KeyValueStoreCache) readProvider(ctx gobtools.EncContext, hash proptools.Hash, provider *providerKey) (CachedProvider, error) {
	checkProvider := func(ret CachedProvider) {
		if *ret.Id != *provider {
			panic(fmt.Errorf("restored provider %#v but got provider %#v", provider, ret.Id))
		}
	}

	// Return the copy cached in memory if it has already been read from the disk cache.
	if cached, ok := b.cachedProviderHashes.Load(hash); ok {
		checkProvider(cached)
		return cached, nil
	}

	// Read from the disk cache.
	shardIdx := getProviderShardIndex(hash)
	var ret CachedProvider
	ok, err := read(ctx, b.providerDbs[shardIdx], hash.Bytes(), &ret)
	if err != nil {
		return CachedProvider{}, err
	} else if !ok {
		return CachedProvider{}, nil
	}

	checkProvider(ret)

	// Insert into the in-memory cache.
	ret, loaded := b.cachedProviderHashes.LoadOrStore(hash, ret)
	if loaded {
		checkProvider(ret)
	}

	return ret, nil
}

func read(ctx gobtools.EncContext, db dbtools.KeyValueStore, key []byte, ret gobtools.CustomDec) (bool, error) {
	v, err := getChunked(db, key)
	if err != nil {
		return false, err
	}
	if v == nil {
		return false, nil
	}

	buf := bytes.NewReader(v)
	return true, ret.Decode(ctx, buf)
}

func (b *KeyValueStoreCache) writeModuleBuildAction(ctx gobtools.EncContext, key *DataCacheKey, data *ModuleActionCachedData) error {
	return b.write(ctx, b.moduleActionsDb, key.bytes(), data)
}

func (b *KeyValueStoreCache) writeSingletonBuildAction(ctx gobtools.EncContext, key *DataCacheKey, data *SingletonActionCachedData) error {
	return b.write(ctx, b.singletonActionsDb, key.bytes(), data)
}

func (b *KeyValueStoreCache) writeProvider(ctx gobtools.EncContext, hash proptools.Hash, provider CachedProvider) error {
	buf := bufferPool.Get()
	buf.Reset()

	err := provider.Encode(ctx, buf)
	if err != nil {
		bufferPool.Put(buf)
		return err
	}

	shardIdx := getProviderShardIndex(hash)
	// The buffer is transferred to the dbWriteRequest, so it must not be returned to the pool.
	b.providerWriterChs[shardIdx] <- dbWriteRequest{
		key:   hash,
		value: buf,
	}
	return nil
}

func (b *KeyValueStoreCache) writeNinjaStatements(key *DataCacheKey, data []byte) error {
	shardIdx := getNinjaShardIndex(key)
	return putChunked(b.ninjaDbs[shardIdx], key.bytes(), data)
}

// write encodes data to a byte buffer, and then sends a write request to the providerDbWriter goroutine to write it to the
// database.
func (b *KeyValueStoreCache) write(ctx gobtools.EncContext, db dbtools.KeyValueStore, key []byte, data gobtools.CustomEnc) error {
	buf := bufferPool.Get()
	defer bufferPool.Put(buf)
	buf.Reset()

	err := data.Encode(ctx, buf)
	if err != nil {
		return err
	}
	return putChunked(db, key, buf.Bytes())
}

// @auto-generate: gob
type OrderOnlyStringsCache map[string][]string
