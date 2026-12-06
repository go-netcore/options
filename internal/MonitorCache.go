// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection/generic"
)

type MonitorCache[T any] struct {
	_cache generic.ConcurrentDictionary[string, T]
}

func (t *MonitorCache[T]) Ctor() {
	t._cache = generic.ConcurrentDictionary[string, T]{}
}

func (t *MonitorCache[T]) GetOrAdd(name string, factory core.F01[T]) (T, bool) {
	return t._cache.GetOrAdd(name, factory())
}
func (t *MonitorCache[T]) TryAdd(key string, val T) bool {
	return t._cache.TryAdd(key, val)
}
func (t *MonitorCache[T]) TryRemove(key string) (T, bool) {
	return t._cache.TryRemove(key)
}
func (t *MonitorCache[T]) Clear() {
	t._cache = core.New[generic.ConcurrentDictionary[string, T]]()
}
