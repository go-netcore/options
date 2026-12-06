package internal

import "github.com/go-netcore/core"

type IMonitorCache[T any] interface {
	// GetOrAdd returns the cached value, or creates it exactly once. The bool
	// reports whether this call created the value.
	GetOrAdd(string, core.F01[T]) (T, bool)
	TryAdd(string, T) bool
	TryRemove(string) (T, bool)
	Clear()
}

type IFactory[T any] interface {
	Create(string) T
	Set(string, core.A1[T])
}
