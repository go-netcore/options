// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package options

import (
	"fmt"
	"reflect"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/options/internal"
)

const (
	// 以下常量控制变更 token 订阅失败后的重试次数与退避延迟。
	changeTokenMaxSubscriptionAttempts = 5
	changeTokenInitialRetryDelay       = 100 * time.Millisecond
	changeTokenMaxRetryDelay           = 30 * time.Second
)

// optionsMonitor 实现 IOptions[T] 和 IOptionsMonitor[T]，维护单例选项缓存与变更通知。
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
	_closed           atomic.Bool
}

func (t *optionsMonitor[T]) Ctor() {}

// CtorServices 从服务提供器收集配置动作、错误处理器和变更源并初始化监控器。
func (t *optionsMonitor[T]) CtorServices(services core.IServiceProvider) {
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
	t._factory = factory
	t._cache = core.New[*internal.MonitorCache[T]]()
	t._errorHandler = errorHandler
	for _, source := range ginject.GetServices[IOptionsChangeTokenSource[T]](services) {
		t.observe(source)
	}
}

// CurrentValue 返回默认名称的当前选项值。
func (t *optionsMonitor[T]) CurrentValue() T { return t.Get(DefaultName) }

// Value 返回默认名称的当前选项值，以满足 IOptions[T] 契约。
func (t *optionsMonitor[T]) Value() T { return t.CurrentValue() }

// Get 返回指定名称的当前选项值；监控器关闭后拒绝新的读取。
func (t *optionsMonitor[T]) Get(name string) T {
	if t._closed.Load() {
		panic("options monitor is closed")
	}
	value, _ := t._cache.GetOrAdd(name, func() T { return t._factory.Create(name) })
	// 与 Dispose 并发时，即使读取已经开始，也不能在释放后留下新的缓存项。
	if t._closed.Load() {
		t._cache.TryRemove(name)
	}
	return value
}

// OnChange 在监控器未关闭时注册变更回调，并返回可幂等释放的订阅。
func (t *optionsMonitor[T]) OnChange(callback core.A2[T, string]) IOptionsChangeSubscription {
	if callback == nil {
		panic("the options change callback cannot be nil")
	}
	t._locker.Lock()
	defer t._locker.Unlock()
	if t._closed.Load() {
		return &optionsChangeSubscription[T]{}
	}
	t._nextSubscription++
	entry := optionsChangeCallback[T]{_id: t._nextSubscription, _callback: callback}
	t._onChange = append(t._onChange, entry)
	return &optionsChangeSubscription[T]{_monitor: t, _id: entry._id}
}

// LastError 返回最近一次运行期选项错误。
func (t *optionsMonitor[T]) LastError() error {
	t._errorLocker.RLock()
	defer t._errorLocker.RUnlock()
	return t._lastError
}

// Dispose 释放回调、缓存和变更源订阅。token 契约没有反注册能力，因此残留回调
// 通过代际保护成为 no-op，且不再持有监控器。
func (t *optionsMonitor[T]) Dispose() {
	t._notifyLocker.Lock()
	defer t._notifyLocker.Unlock()

	t._locker.Lock()
	if t._closed.Load() {
		t._locker.Unlock()
		return
	}
	t._closed.Store(true)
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
}

// observe 校验并启动单个变更源的 token 监听。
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
		_retryDelay: changeTokenInitialRetryDelay,
	}

	t._locker.Lock()
	if t._closed.Load() {
		t._locker.Unlock()
		observer.close()
		return
	}
	t._sources = append(t._sources, observer)
	t._locker.Unlock()
	observer.start()
}

// notifyChange 使指定名称的缓存失效，并在存在监听器时创建新值并串行通知回调。
func (t *optionsMonitor[T]) notifyChange(name string) {
	t._notifyLocker.Lock()
	defer t._notifyLocker.Unlock()

	t._locker.RLock()
	if t._closed.Load() {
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

// removeChange 根据订阅编号移除回调；当前实现使用重建切片避免影响已复制的通知快照。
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

// createNotificationValue 在隔离 panic 的前提下创建通知使用的选项值。
func (t *optionsMonitor[T]) createNotificationValue(name string) (value T, ok bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			ok = false
			t.reportError(fmt.Errorf("options value creation for %q panicked during change notification: %v\n%s", name, recovered, debug.Stack()))
		}
	}()
	return t.Get(name), true
}

// invokeChangeCallback 执行单个回调并隔离 panic，避免阻断后续监听器。
func (t *optionsMonitor[T]) invokeChangeCallback(entry optionsChangeCallback[T], name string, value T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.reportError(fmt.Errorf("options change callback %d for %q panicked: %v\n%s", entry._id, name, recovered, debug.Stack()))
		}
	}()
	entry._callback(value, name)
}

// reportError 记录最近一次错误，并在已注册错误处理器时同步上报。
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

// optionsChangeCallback 保存一个已注册变更回调及其订阅编号。
type optionsChangeCallback[T any] struct {
	_id       uint64
	_callback core.A2[T, string]
}

// optionsChangeSubscription 表示可幂等释放的变更回调订阅。
type optionsChangeSubscription[T any] struct {
	_once    sync.Once
	_monitor *optionsMonitor[T]
	_id      uint64
}

// Dispose 幂等移除订阅对应的变更回调，并支持并发调用。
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

// changeTokenObserver 维护单个变更源的 token 代际、重订阅、重试和关闭状态。
type changeTokenObserver[T any] struct {
	_syncLocker      sync.Mutex
	_locker          sync.Mutex
	_monitor         *optionsMonitor[T]
	_source          IOptionsChangeTokenSource[T]
	_name            string
	_token           core.IChangeToken
	_generation      uint64
	_subscribed      bool
	_changePending   bool
	_resyncPending   bool
	_closed          bool
	_retryTimer      *time.Timer
	_retrySequence   uint64
	_retryAttempts   int
	_retryDelay      time.Duration
	_failureReported bool
	_terminalFailure bool
	_wakeTimer       *time.Timer
	_wakeSequence    uint64
	_wakeScheduled   bool
}

// start 在观察器锁保护下执行首次订阅检查。
func (t *changeTokenObserver[T]) start() {
	t._syncLocker.Lock()
	defer t._syncLocker.Unlock()
	t.reconcile(false)
}

// register 订阅指定代际的 token 并将注册期间的 panic 转换为错误。
func (t *changeTokenObserver[T]) register(token core.IChangeToken, generation uint64, name string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("options change source %q token registration panicked: %v", name, recovered)
		}
	}()
	token.RegisterChangeCallback(func(states []any) {
		t.handle(generation)
	})
	return nil
}

// handle 处理 token 通知；通知线程只记录待处理状态，避免阻塞变更源。
func (t *changeTokenObserver[T]) handle(generation uint64) {
	t._locker.Lock()
	if t._closed || generation != t._generation {
		t._locker.Unlock()
		return
	}
	t._changePending = true
	if !t._syncLocker.TryLock() {
		t._resyncPending = true
		t.scheduleWakeupLocked()
		t._locker.Unlock()
		return
	}
	t._locker.Unlock()
	defer t._syncLocker.Unlock()
	t.reconcile(true)
}

// wakeup 在并发通知让出同步锁后继续处理待重载状态。
func (t *changeTokenObserver[T]) wakeup(sequence uint64) {
	t._syncLocker.Lock()
	defer t._syncLocker.Unlock()

	t._locker.Lock()
	if t._closed || sequence != t._wakeSequence {
		t._locker.Unlock()
		return
	}
	t._wakeScheduled = false
	t._wakeTimer = nil
	needsReconcile := t._resyncPending || t._changePending
	t._resyncPending = false
	t._locker.Unlock()
	if needsReconcile {
		t.reconcile(true)
	}
}

// retry 按退避定时器重新尝试订阅 token。
func (t *changeTokenObserver[T]) retry(sequence uint64) {
	t._syncLocker.Lock()
	defer t._syncLocker.Unlock()

	t._locker.Lock()
	if t._closed || sequence != t._retrySequence || t._subscribed || t._terminalFailure {
		t._locker.Unlock()
		return
	}
	t._retryTimer = nil
	t._locker.Unlock()

	t.reconcile(true)
}

// reconcile 串行推进 token 读取、重新订阅和待处理变更通知。
func (t *changeTokenObserver[T]) reconcile(reload bool) {
	// 限制同步重订阅循环次数，避免变更源同步回调导致无限递归。
	const maxSynchronousTransitions = 8

	transitions := 0
	for {
		t._locker.Lock()
		if t._closed {
			t._locker.Unlock()
			return
		}
		source := t._source
		monitor := t._monitor
		name := t._name
		token := t._token
		generation := t._generation
		subscribed := t._subscribed
		t._locker.Unlock()

		if source == nil || monitor == nil {
			return
		}

		if reload {
			reload = false
			next, err := readChangeToken(source)
			if err == nil && next == nil {
				err = fmt.Errorf("returned a nil change token")
			}
			if err != nil {
				t.handleSubscriptionFailure(
					fmt.Errorf("options change source %q failed to return a change token: %w", name, err),
					monitor,
				)
				t.notifyIfPending(monitor, name)
				return
			}

			t._locker.Lock()
			if t._closed {
				t._locker.Unlock()
				return
			}
			if !sameChangeToken(t._token, next) {
				t._token = next
				t._generation++
				t._subscribed = false
				t._changePending = true
			}
			token = t._token
			generation = t._generation
			subscribed = t._subscribed
			t._locker.Unlock()
		}

		if !subscribed {
			err := t.register(token, generation, name)
			t._locker.Lock()
			if t._closed {
				t._locker.Unlock()
				return
			}
			if err != nil {
				t._subscribed = false
				t._resyncPending = false
				t._locker.Unlock()
				t.handleSubscriptionFailure(err, monitor)
				t.notifyIfPending(monitor, name)
				return
			}
			t._subscribed = true
			t._terminalFailure = false
			t._retryAttempts = 0
			t._retryDelay = changeTokenInitialRetryDelay
			t._failureReported = false
			t.stopRetryLocked()
			resync := t._resyncPending
			t._resyncPending = false
			t._locker.Unlock()

			if resync && transitions < maxSynchronousTransitions {
				transitions++
				reload = true
				continue
			}
		}

		t.notifyIfPending(monitor, name)

		t._locker.Lock()
		if t._closed {
			t._locker.Unlock()
			return
		}
		needsReconcile := t._resyncPending || t._changePending
		t._resyncPending = false
		t._locker.Unlock()
		if !needsReconcile {
			return
		}
		reload = true
	}
}

// handleSubscriptionFailure 记录订阅失败、安排有限重试，并在达到上限时停用观察器。
func (t *changeTokenObserver[T]) handleSubscriptionFailure(err error, monitor *optionsMonitor[T]) {
	if err == nil || monitor == nil {
		return
	}

	t._locker.Lock()
	if t._closed {
		t._locker.Unlock()
		return
	}
	t._subscribed = false
	terminal := t.scheduleRetryLocked()
	reportFirst := !t._failureReported
	if reportFirst {
		t._failureReported = true
	}
	t._locker.Unlock()

	if reportFirst {
		monitor.reportError(err)
	}
	if terminal {
		monitor.reportError(fmt.Errorf("%w; change token subscription disabled after %d attempts", err, changeTokenMaxSubscriptionAttempts))
	}
}

// notifyIfPending 消费待处理变更标记并触发监控器通知。
func (t *changeTokenObserver[T]) notifyIfPending(monitor *optionsMonitor[T], name string) {
	if monitor == nil {
		return
	}
	t._locker.Lock()
	if t._closed {
		t._locker.Unlock()
		return
	}
	pending := t._changePending
	t._changePending = false
	t._locker.Unlock()
	if pending {
		monitor.notifyChange(name)
	}
}

// scheduleRetryLocked 在持有观察器锁时安排下一次指数退避重试。
func (t *changeTokenObserver[T]) scheduleRetryLocked() bool {
	t._retryAttempts++
	if t._retryAttempts >= changeTokenMaxSubscriptionAttempts {
		t._terminalFailure = true
		t.stopRetryLocked()
		return true
	}

	delay := t._retryDelay
	if delay <= 0 {
		delay = changeTokenInitialRetryDelay
	}
	if delay > changeTokenMaxRetryDelay {
		delay = changeTokenMaxRetryDelay
	}
	nextDelay := delay * 2
	if nextDelay > changeTokenMaxRetryDelay {
		nextDelay = changeTokenMaxRetryDelay
	}
	t._retryDelay = nextDelay

	t._retrySequence++
	sequence := t._retrySequence
	if t._retryTimer != nil {
		t._retryTimer.Stop()
	}
	t._retryTimer = time.AfterFunc(delay, func() { t.retry(sequence) })
	return false
}

// stopRetryLocked 在持有观察器锁时停止并失效当前重试定时器。
func (t *changeTokenObserver[T]) stopRetryLocked() {
	if t._retryTimer != nil {
		t._retryTimer.Stop()
		t._retryTimer = nil
	}
	t._retrySequence++
}

// scheduleWakeupLocked 在持有观察器锁时安排一次异步唤醒，避免通知路径阻塞。
func (t *changeTokenObserver[T]) scheduleWakeupLocked() {
	if t._closed || t._wakeScheduled {
		return
	}
	t._wakeScheduled = true
	t._wakeSequence++
	sequence := t._wakeSequence
	if t._wakeTimer != nil {
		t._wakeTimer.Stop()
	}
	t._wakeTimer = time.AfterFunc(0, func() { t.wakeup(sequence) })
}

// close 标记观察器关闭并释放对监控器、变更源和 token 的引用。
func (t *changeTokenObserver[T]) close() {
	t._locker.Lock()
	t._closed = true
	t._generation++
	t._subscribed = false
	t._changePending = false
	t._resyncPending = false
	t.stopRetryLocked()
	if t._wakeTimer != nil {
		t._wakeTimer.Stop()
		t._wakeTimer = nil
	}
	t._wakeSequence++
	t._wakeScheduled = false
	t._monitor = nil
	t._source = nil
	t._name = ""
	t._token = nil
	t._locker.Unlock()
}

// readChangeToken 读取变更源的当前 token，并将读取期间的 panic 转换为错误。
func readChangeToken(source interface{ ChangeToken() core.IChangeToken }) (token core.IChangeToken, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			token = nil
			err = fmt.Errorf("change token source panicked: %v", recovered)
		}
	}()
	return source.ChangeToken(), nil
}

// sameChangeToken 比较两个 token 是否表示同一实例；不可比较类型视为已变化。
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
