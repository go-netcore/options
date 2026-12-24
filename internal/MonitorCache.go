// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/core"
)

// monitorCacheEntry 保存单个名称的缓存值和首次创建状态。
type monitorCacheEntry[T any] struct {
	_locker sync.RWMutex
	_value  T
	_ready  bool
}

// MonitorCache caches option values by name and creates each value at most once.
type MonitorCache[T any] struct {
	_locker sync.RWMutex
	_values map[string]*monitorCacheEntry[T]
}

func (t *MonitorCache[T]) Ctor() {
	t._values = make(map[string]*monitorCacheEntry[T])
}

// GetOrAdd returns the cached value for name, creating it with factory when it
// is not ready. Concurrent reads of a ready entry use the read-lock fast path.
func (t *MonitorCache[T]) GetOrAdd(name string, factory core.F01[T]) (T, bool) {
	if factory == nil {
		panic("the options cache factory cannot be nil")
	}

	t._locker.RLock()
	entry, ok := t._values[name]
	t._locker.RUnlock()
	if ok {
		entry._locker.RLock()
		if entry._ready {
			value := entry._value
			entry._locker.RUnlock()
			return value, false
		}
		entry._locker.RUnlock()
	}

	t._locker.Lock()
	if t._values == nil {
		t._values = make(map[string]*monitorCacheEntry[T])
	}
	entry, ok = t._values[name]
	if !ok {
		entry = &monitorCacheEntry[T]{}
		t._values[name] = entry
	}
	t._locker.Unlock()

	entry._locker.Lock()
	defer entry._locker.Unlock()
	if entry._ready {
		return entry._value, false
	}
	value := factory()
	entry._value = value
	entry._ready = true
	return value, true
}

// TryAdd inserts a ready value when the specified key is not already cached.
func (t *MonitorCache[T]) TryAdd(key string, val T) bool {
	t._locker.Lock()
	defer t._locker.Unlock()
	if t._values == nil {
		t._values = make(map[string]*monitorCacheEntry[T])
	}
	if _, ok := t._values[key]; ok {
		return false
	}
	t._values[key] = &monitorCacheEntry[T]{_value: val, _ready: true}
	return true
}

// TryRemove detaches the entry for key, waits for an in-flight creation to
// finish, and returns the removed ready value when available. A GetOrAdd that
// already observed the old entry may still return that value; later lookups
// create a fresh entry.
func (t *MonitorCache[T]) TryRemove(key string) (T, bool) {
	t._locker.Lock()
	entry, ok := t._values[key]
	if ok {
		delete(t._values, key)
	}
	t._locker.Unlock()
	if !ok {
		var zero T
		return zero, false
	}

	entry._locker.RLock()
	defer entry._locker.RUnlock()
	if !entry._ready {
		var zero T
		return zero, false
	}
	return entry._value, true
}

// Clear replaces the cache map immediately. In-flight creations finish against
// the detached entry and are not attached to the new map.
func (t *MonitorCache[T]) Clear() {
	t._locker.Lock()
	t._values = make(map[string]*monitorCacheEntry[T])
	t._locker.Unlock()
}
