// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core"

type ConfigureNamedOptions[T any] struct {
	_name		string
	_value		T
	_action		core.A1[T]
}

func (t *ConfigureNamedOptions[T]) Ctor() {}

func (t *ConfigureNamedOptions[T]) CtorDefault(action func(T)) {
	t._value = core.New[T]()
	t._name = core.TypeOf[T]().FullName()
	t._action = action
	action(t._value)
}

func (t *ConfigureNamedOptions[T]) CtorName(name string, action func(T)) {
	t._value = core.New[T]()
	t._name = name
	t._action = action
	action(t._value)
}

func (t *ConfigureNamedOptions[T]) Value() T { return t._value }

func (t *ConfigureNamedOptions[T]) Name() string { return t._name }
