// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core"

type ChangeTokenSource[T any] struct {
	_name	string
	_token	core.IChangeToken
}

func (t ChangeTokenSource[T]) Ctor()             { }
func (t ChangeTokenSource[T]) Ctor_(name string) { t._name = name }
func (t ChangeTokenSource[T]) Name() string {
	return t._name
}

func (t ChangeTokenSource[T]) ChangeToken() core.Property[core.IChangeToken] {
	return core.PropertyFactory(func() core.IChangeToken {
		return t._token
	}, func(token core.IChangeToken) {
		t._token = token
	})
}
