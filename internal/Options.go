// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/ginject"
)

type Options[T any] struct {
	_factory  IFactory[T]
	_cache    IMonitorCache[T]
	_onChange core.EVENT_A2[T, string]
}

func (t *Options[T]) Ctor() {}

func (t *Options[T]) CtorServices(services core.IServiceProvider) {
	t._factory = ginject.GetRequiredService[IFactory[T]](services)
	t._cache = ginject.GetRequiredService[IMonitorCache[T]](services)
	w := ginject.GetRequiredService[ *IO.FileWatcher](services)
	options := ginject.GetServices[*ConfigureNamedOptions[T]](services)
	for _, option := range options {
		t._factory.Set(option._name, option._action)
		source := core.New[*ChangeTokenSource[T]](option._name)
		if token, err := w.Watch(source.Name()); err == nil {
			token.RegisterChangeCallback(func(states []any) {
				states[0].(func(string))(states[1].(string))
			}, t.Invoke, source.Name())
			source.ChangeToken().Set(token)
		}
	}
}

func (t *Options[T]) CurrentValue() T { return t.Get("") }

func (t *Options[T]) Get(name string) T {
	v, _ := t._cache.GetOrAdd(name, func() T { return t._factory.Create(name) })
	return v
}

func (t *Options[T]) OnChange(callback core.A2[T, string]) {
	if t._onChange == nil {
		t._onChange = callback
	} else {
		t._onChange.Add(callback)
	}
}

func (t *Options[T]) Invoke(name string) {
	var n string
	if name != "" {
		n = name
	}
	ops := t.Get(n)
	if t._onChange != nil {
		t._onChange.Invoke(ops, n)
	}
}
