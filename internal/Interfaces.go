package internal

import "github.com/go-netcore/core"

type IMonitorCache[T any] interface {
	GetOrAdd(string, core.F01[T]) (T, bool)
	TryAdd(string, T) bool
	TryRemove(string) (T, bool)
	Clear()
}

type IConfigureOptions[T any] interface {
	Value() T
	Name() string
}

type IFactory[T any] interface {
	Create(string) T
	Set(string, core.A1[T])
}

type IChangeTokenSource[T any] interface {
	Name() string
	ChangeToken() core.Property[core.IChangeToken]
}