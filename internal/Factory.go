// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/core"
)

type Factory[T any] struct {
	_actions map[string][]core.A1[T]
	_locker  sync.RWMutex
}

func (t *Factory[T]) Ctor() {
	t._actions = make(map[string][]core.A1[T])
}

func (t *Factory[T]) Create(name string) T {
	t._locker.RLock()
	actions := append([]core.A1[T](nil), t._actions[name]...)
	t._locker.RUnlock()

	value := core.New[T]()
	for _, action := range actions {
		action(value)
	}
	return value
}

func (t *Factory[T]) Set(name string, a1 core.A1[T]) {
	if a1 == nil {
		panic("the options configuration action cannot be nil")
	}
	t._locker.Lock()
	defer t._locker.Unlock()
	if t._actions == nil {
		t._actions = make(map[string][]core.A1[T])
	}
	t._actions[name] = append(t._actions[name], a1)
}
