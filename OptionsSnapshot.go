// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package options

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/options/internal"
)

// optionsSnapshot 实现 IOptionsSnapshot[T]，在当前 DI 作用域内独立缓存选项值。
type optionsSnapshot[T any] struct {
	_factory internal.IFactory[T]
	_cache   internal.IMonitorCache[T]
}

func (t *optionsSnapshot[T]) Ctor() {}

// CtorServices 从当前作用域服务提供器收集命名配置动作并初始化快照缓存。
func (t *optionsSnapshot[T]) CtorServices(services core.IServiceProvider) {
	if services == nil {
		panic("the service provider cannot be nil")
	}

	factory := core.New[*internal.Factory[T]]()
	for _, configure := range ginject.GetServices[*internal.ConfigureNamedOptions[T]](services) {
		if configure == nil {
			continue
		}
		factory.Set(configure.Name(), configure.Action())
	}

	t._factory = factory
	t._cache = core.New[*internal.MonitorCache[T]]()
}

// Value 返回默认名称的当前作用域快照。
func (t *optionsSnapshot[T]) Value() T {
	return t.Get(DefaultName)
}

// Get 返回指定名称的当前作用域快照；首次读取时执行配置动作并缓存结果。
func (t *optionsSnapshot[T]) Get(name string) T {
	value, _ := t._cache.GetOrAdd(name, func() T { return t._factory.Create(name) })
	return value
}
