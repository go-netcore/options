// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core"

type ConfigureNamedOptions[T any] struct {
	_name   string
	_action core.A1[T]
}

func (t *ConfigureNamedOptions[T]) Ctor() {}

func NewConfigureNamedOptions[T any](name string, action core.A1[T]) *ConfigureNamedOptions[T] {
	if action == nil {
		panic("the options configuration action cannot be nil")
	}
	return &ConfigureNamedOptions[T]{_name: name, _action: action}
}

func (t *ConfigureNamedOptions[T]) CtorName(name string, action core.A1[T]) {
	if action == nil {
		panic("the options configuration action cannot be nil")
	}
	t._name = name
	t._action = action
}

func (t *ConfigureNamedOptions[T]) Name() string { return t._name }

func (t *ConfigureNamedOptions[T]) Action() core.A1[T] { return t._action }
