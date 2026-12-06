// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/core"
)

type monitorCacheEntry[T any] struct {
	_locker sync.Mutex
	_value  T
	_ready  bool
}

type MonitorCache[T any] struct {
	_locker sync.RWMutex
	_values map[string]*monitorCacheEntry[T]
}

func (t *MonitorCache[T]) Ctor() {
	t._values = make(map[string]*monitorCacheEntry[T])
}

func (t *MonitorCache[T]) GetOrAdd(name string, factory core.F01[T]) (T, bool) {
	if factory == nil {
		panic("the options cache factory cannot be nil")
	}

	t._locker.Lock()
	if t._values == nil {
		t._values = make(map[string]*monitorCacheEntry[T])
	}
	entry, ok := t._values[name]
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

	entry._locker.Lock()
	defer entry._locker.Unlock()
	if !entry._ready {
		var zero T
		return zero, false
	}
	return entry._value, true
}

func (t *MonitorCache[T]) Clear() {
	t._locker.Lock()
	t._values = make(map[string]*monitorCacheEntry[T])
	t._locker.Unlock()
}
