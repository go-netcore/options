// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core"

// IMonitorCache defines a concurrency-safe options value cache.
type IMonitorCache[T any] interface {
	// GetOrAdd returns the cached value, or creates it exactly once. The bool
	// reports whether this call created the value. A read that observed an
	// entry before invalidation may still return that value.
	GetOrAdd(string, core.F01[T]) (T, bool)
	// TryAdd inserts a ready value for the specified key when it is absent.
	TryAdd(string, T) bool
	// TryRemove detaches the entry, waits for an in-flight creation, and returns
	// the removed ready value when available.
	TryRemove(string) (T, bool)
	// Clear replaces the cache map immediately without waiting for in-flight
	// value creation.
	Clear()
}

// IFactory creates options values from named configuration actions.
type IFactory[T any] interface {
	// Create creates the named value by applying registered actions in order.
	Create(string) T
	// Set appends a configuration action for the specified name.
	Set(string, core.A1[T])
}
