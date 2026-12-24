// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/core"
)

// ChangeTokenSource stores an options name and its current change token.
type ChangeTokenSource[T any] struct {
	_locker sync.RWMutex
	_name   string
	_token  core.IChangeToken
}

func (t *ChangeTokenSource[T]) Ctor() {}
func (t *ChangeTokenSource[T]) Ctor_(name string) {
	t._name = name
}

// Name returns the options name associated with the change token.
func (t *ChangeTokenSource[T]) Name() string {
	t._locker.RLock()
	defer t._locker.RUnlock()
	return t._name
}

// ChangeToken returns the currently stored change token.
func (t *ChangeTokenSource[T]) ChangeToken() core.IChangeToken {
	t._locker.RLock()
	defer t._locker.RUnlock()
	return t._token
}

// SetChangeToken replaces the stored change token.
func (t *ChangeTokenSource[T]) SetChangeToken(token core.IChangeToken) {
	t._locker.Lock()
	t._token = token
	t._locker.Unlock()
}
