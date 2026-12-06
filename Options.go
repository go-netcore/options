// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package options

import (
	"fmt"
	"reflect"
	"runtime/debug"
	"sync"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/options/internal"
)

type optionsMonitor[T any] struct {
	_locker           sync.RWMutex
	_notifyLocker     sync.Mutex
	_errorLocker      sync.RWMutex
	_factory          internal.IFactory[T]
	_cache            internal.IMonitorCache[T]
	_onChange         []optionsChangeCallback[T]
	_sources          []*changeTokenObserver[T]
	_nextSubscription uint64
	_errorHandler     IOptionsChangeErrorHandler
	_lastError        error
	_closed           bool
}

func newOptionsMonitor[T any](services core.IServiceProvider) *optionsMonitor[T] {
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

	errorHandler, _ := ginject.GetService[IOptionsChangeErrorHandler](services)
	monitor := &optionsMonitor[T]{
		_factory:      factory,
		_cache:        core.New[*internal.MonitorCache[T]](),
		_errorHandler: errorHandler,
	}
	for _, source := range ginject.GetServices[IOptionsChangeTokenSource[T]](services) {
		monitor.observe(source)
	}
	return monitor
}

func (t *optionsMonitor[T]) CurrentValue() T { return t.Get(DefaultName) }

func (t *optionsMonitor[T]) Value() T { return t.CurrentValue() }

func (t *optionsMonitor[T]) Get(name string) T {
	value, _ := t._cache.GetOrAdd(name, func() T { return t._factory.Create(name) })
	return value
}

func (t *optionsMonitor[T]) OnChange(callback core.A2[T, string]) IOptionsChangeSubscription {
	if callback == nil {
		panic("the options change callback cannot be nil")
	}
	t._locker.Lock()
	defer t._locker.Unlock()
	if t._closed {
		return &optionsChangeSubscription[T]{}
	}
	t._nextSubscription++
	entry := optionsChangeCallback[T]{_id: t._nextSubscription, _callback: callback}
	t._onChange = append(t._onChange, entry)
	return &optionsChangeSubscription[T]{_monitor: t, _id: entry._id}
}

func (t *optionsMonitor[T]) LastError() error {
	t._errorLocker.RLock()
	defer t._errorLocker.RUnlock()
	return t._lastError
}

// Close releases callbacks and source subscriptions. Token implementations do
// not expose unregistration, so stale token callbacks become generation-guarded
// no-ops and no longer retain the monitor.
func (t *optionsMonitor[T]) Close() error {
	t._notifyLocker.Lock()
	defer t._notifyLocker.Unlock()

	t._locker.Lock()
	if t._closed {
		t._locker.Unlock()
		return nil
	}
	t._closed = true
	sources := t._sources
	t._sources = nil
	t._onChange = nil
	t._locker.Unlock()

	for _, source := range sources {
		if source != nil {
			source.close()
		}
	}
	t._cache.Clear()
	return nil
}

func (t *optionsMonitor[T]) observe(source IOptionsChangeTokenSource[T]) {
	if source == nil {
		panic("the options change token source cannot be nil")
	}
	token := source.ChangeToken()
	if token == nil {
		panic("the options change token cannot be nil")
	}
	observer := &changeTokenObserver[T]{
		_monitor:    t,
		_source:     source,
		_name:       source.Name(),
		_token:      token,
		_generation: 1,
	}

	t._locker.Lock()
	if t._closed {
		t._locker.Unlock()
		observer.close()
		return
	}
	t._sources = append(t._sources, observer)
	t._locker.Unlock()
	observer.start()
}

func (t *optionsMonitor[T]) notifyChange(name string) {
	t._notifyLocker.Lock()
	defer t._notifyLocker.Unlock()

	t._locker.RLock()
	if t._closed {
		t._locker.RUnlock()
		return
	}
	callbacks := append([]optionsChangeCallback[T](nil), t._onChange...)
	t._locker.RUnlock()

	t._cache.TryRemove(name)
	if len(callbacks) == 0 {
		return
	}
	value, ok := t.createNotificationValue(name)
	if !ok {
		return
	}
	for _, entry := range callbacks {
		t.invokeChangeCallback(entry, name, value)
	}
}

func (t *optionsMonitor[T]) removeChange(id uint64) {
	t._locker.Lock()
	defer t._locker.Unlock()
	if len(t._onChange) == 0 {
		return
	}
	callbacks := make([]optionsChangeCallback[T], 0, len(t._onChange)-1)
	for _, entry := range t._onChange {
		if entry._id != id {
			callbacks = append(callbacks, entry)
		}
	}
	t._onChange = callbacks
}

func (t *optionsMonitor[T]) createNotificationValue(name string) (value T, ok bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			ok = false
			t.reportError(fmt.Errorf("options value creation for %q panicked during change notification: %v\n%s", name, recovered, debug.Stack()))
		}
	}()
	return t.Get(name), true
}

func (t *optionsMonitor[T]) invokeChangeCallback(entry optionsChangeCallback[T], name string, value T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.reportError(fmt.Errorf("options change callback %d for %q panicked: %v\n%s", entry._id, name, recovered, debug.Stack()))
		}
	}()
	entry._callback(value, name)
}

func (t *optionsMonitor[T]) reportError(err error) {
	if err == nil {
		return
	}
	t._errorLocker.Lock()
	t._lastError = err
	t._errorLocker.Unlock()

	handler := t._errorHandler
	if handler == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			t._errorLocker.Lock()
			t._lastError = fmt.Errorf("options change error handler panicked while reporting %v: %v", err, recovered)
			t._errorLocker.Unlock()
		}
	}()
	handler.HandleOptionsChangeError(err)
}

type optionsChangeCallback[T any] struct {
	_id       uint64
	_callback core.A2[T, string]
}

type optionsChangeSubscription[T any] struct {
	_once    sync.Once
	_monitor *optionsMonitor[T]
	_id      uint64
}

func (t *optionsChangeSubscription[T]) Dispose() {
	if t == nil {
		return
	}
	t._once.Do(func() {
		if t._monitor != nil {
			t._monitor.removeChange(t._id)
			t._monitor = nil
		}
	})
}

type changeTokenObserver[T any] struct {
	_locker     sync.Mutex
	_monitor    *optionsMonitor[T]
	_source     IOptionsChangeTokenSource[T]
	_name       string
	_token      core.IChangeToken
	_generation uint64
	_closed     bool
}

func (t *changeTokenObserver[T]) start() {
	t.register(t._token, t._generation)
}

func (t *changeTokenObserver[T]) register(token core.IChangeToken, generation uint64) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.report(fmt.Errorf("options change source %q token registration panicked: %v", t.name(), recovered))
		}
	}()
	token.RegisterChangeCallback(func(states []any) {
		t.handle(generation)
	})
}

func (t *changeTokenObserver[T]) handle(generation uint64) {
	t._locker.Lock()
	if t._closed || generation != t._generation {
		t._locker.Unlock()
		return
	}
	source := t._source
	current := t._token
	name := t._name
	monitor := t._monitor
	t._locker.Unlock()

	if source == nil || current == nil || monitor == nil {
		return
	}

	next, err := readChangeToken(source)
	if err != nil {
		monitor.reportError(fmt.Errorf("options change source %q failed to return a change token: %w", name, err))
		monitor.notifyChange(name)
		return
	}
	if next == nil {
		monitor.reportError(fmt.Errorf("options change source %q returned a nil change token", name))
		monitor.notifyChange(name)
		return
	}

	if !sameChangeToken(current, next) {
		t._locker.Lock()
		if t._closed || generation != t._generation {
			t._locker.Unlock()
			return
		}
		t._token = next
		t._generation++
		nextGeneration := t._generation
		t._locker.Unlock()
		t.register(next, nextGeneration)
	}
	monitor.notifyChange(name)
}

func (t *changeTokenObserver[T]) close() {
	t._locker.Lock()
	t._closed = true
	t._generation++
	t._monitor = nil
	t._source = nil
	t._name = ""
	t._token = nil
	t._locker.Unlock()
}

func (t *changeTokenObserver[T]) name() string {
	t._locker.Lock()
	defer t._locker.Unlock()
	return t._name
}

func (t *changeTokenObserver[T]) report(err error) {
	if err == nil {
		return
	}
	t._locker.Lock()
	monitor := t._monitor
	t._locker.Unlock()
	if monitor != nil {
		monitor.reportError(err)
	}
}

func readChangeToken(source interface{ ChangeToken() core.IChangeToken }) (token core.IChangeToken, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			token = nil
			err = fmt.Errorf("change token source panicked: %v", recovered)
		}
	}()
	return source.ChangeToken(), nil
}

func sameChangeToken(left, right core.IChangeToken) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	leftType := reflect.TypeOf(left)
	rightType := reflect.TypeOf(right)
	if leftType != rightType || !leftType.Comparable() {
		return false
	}
	return left == right
}
