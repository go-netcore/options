// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/core"
	"sync"
)

type Factory[T any] struct {
	_options	map[string]*ConfigureNamedOptions[T]
	_locker		sync.Mutex
}

func (t *Factory[T]) Ctor() {
	t._options = make(map[string]*ConfigureNamedOptions[T])
}

func (t *Factory[T]) Create(name string) T {
	t._locker.Lock()
	defer t._locker.Unlock()
	if options, ok := t._options[name]; ok {
		value := options._value
		options._action(value)
		return value
	}
	panic("create options error, use options.Configure[T](func(options T) {...}, services) to register")
}

func (t *Factory[T]) Set(name string, a1 core.A1[T]) {
	t._locker.Lock()
	defer t._locker.Unlock()
	t._options[name] = core.New[*ConfigureNamedOptions[T]](name, a1)
	t._options[""] = core.New[*ConfigureNamedOptions[T]](core.TypeOf[T]().FullName(), a1)
}
