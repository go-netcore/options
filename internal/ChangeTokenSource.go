// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/core"
)

type ChangeTokenSource[T any] struct {
	_locker sync.RWMutex
	_name   string
	_token  core.IChangeToken
}

func (t *ChangeTokenSource[T]) Ctor() {}
func (t *ChangeTokenSource[T]) Ctor_(name string) {
	t._name = name
}

func (t *ChangeTokenSource[T]) Name() string {
	t._locker.RLock()
	defer t._locker.RUnlock()
	return t._name
}

func (t *ChangeTokenSource[T]) ChangeToken() core.IChangeToken {
	t._locker.RLock()
	defer t._locker.RUnlock()
	return t._token
}

func (t *ChangeTokenSource[T]) SetChangeToken(token core.IChangeToken) {
	t._locker.Lock()
	t._token = token
	t._locker.Unlock()
}
