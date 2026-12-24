// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core"

// ConfigureNamedOptions stores one options name and its configuration action.
type ConfigureNamedOptions[T any] struct {
	_name   string
	_action core.A1[T]
}

func (t *ConfigureNamedOptions[T]) Ctor() {}

// NewConfigureNamedOptions creates a named configuration action model.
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

// Name returns the options name configured by this model.
func (t *ConfigureNamedOptions[T]) Name() string { return t._name }

// Action returns the configuration action stored in this model.
func (t *ConfigureNamedOptions[T]) Action() core.A1[T] { return t._action }
