package options

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
)

type notificationTestToken struct {
	_locker    sync.Mutex
	_callbacks []func([]any)
}

func (t *notificationTestToken) HasChange() bool { return false }

func (t *notificationTestToken) RegisterChangeCallback(callback func([]any), _ ...any) {
	t._locker.Lock()
	t._callbacks = append(t._callbacks, callback)
	t._locker.Unlock()
}

func (t *notificationTestToken) Raise() {
	t._locker.Lock()
	callbacks := append([]func([]any){}, t._callbacks...)
	t._locker.Unlock()
	for _, callback := range callbacks {
		callback(nil)
	}
}

type notificationTestSource struct {
	_name   string
	_locker sync.RWMutex
	_token  core.IChangeToken
}

func (t *notificationTestSource) Name() string { return t._name }

func (t *notificationTestSource) ChangeToken() core.IChangeToken {
	t._locker.RLock()
	defer t._locker.RUnlock()
	return t._token
}

func (t *notificationTestSource) SetToken(token core.IChangeToken) {
	t._locker.Lock()
	t._token = token
	t._locker.Unlock()
}

func addNotificationSource[T any](services *ginject.ServiceCollection, source IOptionsChangeTokenSource[T]) {
	services.AddSingletonByFactory(core.TypeOf[IOptionsChangeTokenSource[T]](), func(core.IServiceProvider) any {
		return source
	})
}

func TestChangeTokenRotationResubscribesAndIgnoresStaleToken(t *testing.T) {
	services := newServiceCollection()
	first := &notificationTestToken{}
	second := &notificationTestToken{}
	source := &notificationTestSource{_name: "rotate", _token: first}
	addNotificationSource[*testOptions](services, source)

	var version atomic.Int32
	version.Store(1)
	var calls atomic.Int32
	ConfigureNamed("rotate", func(value *testOptions) {
		calls.Add(1)
		value.Count = int(version.Load())
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var notifications atomic.Int32
	subscription := monitor.OnChange(func(value *testOptions, name string) {
		if name == "rotate" {
			notifications.Add(1)
		}
	})
	defer subscription.Dispose()

	if value := monitor.Get("rotate"); value.Count != 1 {
		t.Fatalf("unexpected initial value: %+v", value)
	}

	source.SetToken(second)
	version.Store(2)
	first.Raise()
	if value := monitor.Get("rotate"); value.Count != 2 {
		t.Fatalf("rotated token did not invalidate cache: %+v", value)
	}
	if calls.Load() != 2 || notifications.Load() != 1 {
		t.Fatalf("unexpected calls after rotation: calls=%d notifications=%d", calls.Load(), notifications.Load())
	}

	first.Raise()
	if calls.Load() != 2 || notifications.Load() != 1 {
		t.Fatalf("stale token was accepted: calls=%d notifications=%d", calls.Load(), notifications.Load())
	}

	version.Store(3)
	second.Raise()
	if value := monitor.Get("rotate"); value.Count != 3 {
		t.Fatalf("second token stopped working: %+v", value)
	}
	if calls.Load() != 3 || notifications.Load() != 2 {
		t.Fatalf("unexpected calls after second change: calls=%d notifications=%d", calls.Load(), notifications.Load())
	}
}

type recordingChangeErrorHandler struct {
	_locker sync.Mutex
	_errors []error
}

func (t *recordingChangeErrorHandler) HandleOptionsChangeError(err error) {
	t._locker.Lock()
	t._errors = append(t._errors, err)
	t._locker.Unlock()
}

func (t *recordingChangeErrorHandler) Errors() []error {
	t._locker.Lock()
	defer t._locker.Unlock()
	return append([]error(nil), t._errors...)
}

func TestCallbackPanicIsIsolatedAndReported(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "panic", _token: token}
	addNotificationSource[*testOptions](services, source)
	handler := &recordingChangeErrorHandler{}
	services.AddSingletonByFactory(core.TypeOf[IOptionsChangeErrorHandler](), func(core.IServiceProvider) any {
		return handler
	})
	ConfigureNamed("panic", func(value *testOptions) { value.Count = 1 }, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var later atomic.Int32
	monitor.OnChange(func(*testOptions, string) { panic("callback failure") })
	monitor.OnChange(func(*testOptions, string) { later.Add(1) })

	token.Raise()

	if later.Load() != 1 {
		t.Fatalf("callback after panic was skipped: %d", later.Load())
	}
	if monitor.LastError() == nil || !strings.Contains(monitor.LastError().Error(), "callback failure") {
		t.Fatalf("callback panic was not recorded: %v", monitor.LastError())
	}
	errors := handler.Errors()
	if len(errors) != 1 || !strings.Contains(errors[0].Error(), "callback failure") {
		t.Fatalf("callback panic was not reported: %v", errors)
	}
}

func TestOnChangeSubscriptionDisposeIsIdempotentAndConcurrentSafe(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "dispose", _token: token}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("dispose", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var removed atomic.Int32
	subscription := monitor.OnChange(func(*testOptions, string) { removed.Add(1) })

	var wait sync.WaitGroup
	wait.Add(32)
	for i := 0; i < 32; i++ {
		go func() {
			defer wait.Done()
			subscription.Dispose()
		}()
	}
	wait.Wait()
	subscription.Dispose()
	token.Raise()

	if removed.Load() != 0 {
		t.Fatalf("disposed callback was invoked %d times", removed.Load())
	}
}

func TestMonitorDisposeReleasesCallbacksAndIgnoresLateChanges(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "close", _token: token}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("close", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var calls atomic.Int32
	subscription := monitor.OnChange(func(*testOptions, string) { calls.Add(1) })

	provider.(core.IDisposable).Dispose()
	token.Raise()
	subscription.Dispose()
	late := monitor.OnChange(func(*testOptions, string) { calls.Add(1) })
	late.Dispose()
	token.Raise()

	if calls.Load() != 0 {
		t.Fatalf("callback was invoked after monitor close: %d", calls.Load())
	}
}

func TestChangeNotificationsAreSerialized(t *testing.T) {
	services := newServiceCollection()
	first := &notificationTestToken{}
	second := &notificationTestToken{}
	addNotificationSource[*testOptions](services, &notificationTestSource{_name: "shared", _token: first})
	addNotificationSource[*testOptions](services, &notificationTestSource{_name: "shared", _token: second})
	ConfigureNamed("shared", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	var active atomic.Int32
	var maximum atomic.Int32
	monitor.OnChange(func(*testOptions, string) {
		current := active.Add(1)
		for {
			old := maximum.Load()
			if current <= old || maximum.CompareAndSwap(old, current) {
				break
			}
		}
		entered <- struct{}{}
		<-release
		active.Add(-1)
	})

	var wait sync.WaitGroup
	wait.Add(2)
	go func() { defer wait.Done(); first.Raise() }()
	go func() { defer wait.Done(); second.Raise() }()

	select {
	case <-entered:
	case <-time.After(time.Second):
		close(release)
		wait.Wait()
		t.Fatal("first notification did not start")
	}
	select {
	case <-entered:
		close(release)
		wait.Wait()
		t.Fatal("change callbacks executed concurrently")
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	select {
	case <-entered:
	case <-time.After(time.Second):
		wait.Wait()
		t.Fatal("second notification did not run after the first completed")
	}
	wait.Wait()
	if maximum.Load() != 1 {
		t.Fatalf("maximum concurrent callbacks=%d, want 1", maximum.Load())
	}
}

func TestCallbackPanicErrorHandlerPanicDoesNotStopLaterCallbacks(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "handler-panic", _token: token}
	addNotificationSource[*testOptions](services, source)
	services.AddSingletonByFactory(core.TypeOf[IOptionsChangeErrorHandler](), func(core.IServiceProvider) any {
		return panicChangeErrorHandler{}
	})
	ConfigureNamed("handler-panic", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var later atomic.Int32
	monitor.OnChange(func(*testOptions, string) { panic("callback failure") })
	monitor.OnChange(func(*testOptions, string) { later.Add(1) })
	token.Raise()

	if later.Load() != 1 {
		t.Fatalf("callback after handler panic was skipped: %d", later.Load())
	}
	if monitor.LastError() == nil || !strings.Contains(monitor.LastError().Error(), "error handler panicked") {
		t.Fatalf("error handler panic was not recorded: %v", monitor.LastError())
	}
}

type panicChangeErrorHandler struct{}

func (panicChangeErrorHandler) HandleOptionsChangeError(error) { panic("handler failure") }

type panicRegistrationToken struct{}

func (panicRegistrationToken) HasChange() bool { return false }
func (panicRegistrationToken) RegisterChangeCallback(func([]any), ...any) {
	panic("registration failure")
}

func TestTokenRegistrationPanicIsReportedAndChangeStillNotifies(t *testing.T) {
	services := newServiceCollection()
	first := &notificationTestToken{}
	source := &notificationTestSource{_name: "registration-panic", _token: first}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("registration-panic", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	defer provider.(core.IDisposable).Dispose()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var notifications atomic.Int32
	monitor.OnChange(func(*testOptions, string) { notifications.Add(1) })

	source.SetToken(panicRegistrationToken{})
	first.Raise()

	if notifications.Load() != 1 {
		t.Fatalf("change was not delivered after registration panic: %d", notifications.Load())
	}
	if monitor.LastError() == nil || !strings.Contains(monitor.LastError().Error(), "registration failure") {
		t.Fatalf("registration panic was not reported: %v", monitor.LastError())
	}
}

func TestNotificationValuePanicIsReported(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "value-panic", _token: token}
	addNotificationSource[*testOptions](services, source)
	var version atomic.Int32
	version.Store(1)
	ConfigureNamed("value-panic", func(value *testOptions) {
		current := version.Load()
		if current == 2 {
			panic("configuration failure")
		}
		value.Count = int(current)
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var notifications atomic.Int32
	monitor.OnChange(func(*testOptions, string) { notifications.Add(1) })
	if value := monitor.Get("value-panic"); value.Count != 1 {
		t.Fatalf("unexpected initial value: %+v", value)
	}

	version.Store(2)
	token.Raise()
	if notifications.Load() != 0 {
		t.Fatalf("callback ran with a panicking value factory: %d", notifications.Load())
	}
	if monitor.LastError() == nil || !strings.Contains(monitor.LastError().Error(), "configuration failure") {
		t.Fatalf("value factory panic was not reported: %v", monitor.LastError())
	}

	version.Store(3)
	token.Raise()
	if value := monitor.Get("value-panic"); value.Count != 3 {
		t.Fatalf("monitor did not recover after value factory failure: %+v", value)
	}
	if notifications.Load() != 1 {
		t.Fatalf("callback was not restored: %d", notifications.Load())
	}
}

func TestMonitorDisposeIsIdempotent(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "close-idempotent", _token: token}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("close-idempotent", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	disposable, ok := monitor.(core.IDisposable)
	if !ok {
		t.Fatal("options monitor does not implement core.IDisposable")
	}
	disposable.Dispose()
	disposable.Dispose()
}

type flakyRegistrationToken struct {
	_locker     sync.Mutex
	_failures   int
	_attempts   int
	_callbacks  []func([]any)
	_registered chan struct{}
	_once       sync.Once
}

func (t *flakyRegistrationToken) HasChange() bool { return false }

func (t *flakyRegistrationToken) RegisterChangeCallback(callback func([]any), _ ...any) {
	t._locker.Lock()
	t._attempts++
	if t._failures > 0 {
		t._failures--
		t._locker.Unlock()
		panic("registration failure")
	}
	t._callbacks = append(t._callbacks, callback)
	t._locker.Unlock()
	if t._registered != nil {
		t._once.Do(func() { close(t._registered) })
	}
}

func (t *flakyRegistrationToken) Raise() {
	t._locker.Lock()
	callbacks := append([]func([]any){}, t._callbacks...)
	t._locker.Unlock()
	for _, callback := range callbacks {
		callback(nil)
	}
}

func (t *flakyRegistrationToken) Attempts() int {
	t._locker.Lock()
	defer t._locker.Unlock()
	return t._attempts
}

type alwaysPanicRegistrationToken struct {
	_attempts atomic.Int32
}

func (*alwaysPanicRegistrationToken) HasChange() bool { return false }

func (t *alwaysPanicRegistrationToken) RegisterChangeCallback(func([]any), ...any) {
	t._attempts.Add(1)
	panic("registration failure")
}

func (t *alwaysPanicRegistrationToken) Attempts() int32 { return t._attempts.Load() }

type synchronousRegistrationToken struct {
	_locker    sync.Mutex
	_callbacks []func([]any)
}

func (t *synchronousRegistrationToken) HasChange() bool { return false }

func (t *synchronousRegistrationToken) RegisterChangeCallback(callback func([]any), _ ...any) {
	t._locker.Lock()
	t._callbacks = append(t._callbacks, callback)
	t._locker.Unlock()
	callback(nil)
}

func (t *synchronousRegistrationToken) Raise() {
	t._locker.Lock()
	callbacks := append([]func([]any){}, t._callbacks...)
	t._locker.Unlock()
	for _, callback := range callbacks {
		callback(nil)
	}
}

func setObserverRetryDelay[T any](t *testing.T, monitor IOptionsMonitor[T], delay time.Duration) *changeTokenObserver[T] {
	t.Helper()
	concrete, ok := monitor.(*optionsMonitor[T])
	if !ok {
		t.Fatalf("monitor type = %T, want *optionsMonitor", monitor)
	}
	concrete._locker.RLock()
	sources := append([]*changeTokenObserver[T](nil), concrete._sources...)
	concrete._locker.RUnlock()
	if len(sources) != 1 || sources[0] == nil {
		t.Fatalf("change token observers = %d, want 1", len(sources))
	}
	sources[0]._locker.Lock()
	sources[0]._retryDelay = delay
	sources[0]._locker.Unlock()
	return sources[0]
}

func waitForCondition(t *testing.T, timeout time.Duration, condition func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return condition()
}

func TestTokenRegistrationFailureRetriesAndRecovers(t *testing.T) {
	services := newServiceCollection()
	first := &notificationTestToken{}
	flaky := &flakyRegistrationToken{_failures: 1, _registered: make(chan struct{})}
	source := &notificationTestSource{_name: "retry-recover", _token: first}
	addNotificationSource[*testOptions](services, source)
	var version atomic.Int32
	version.Store(1)
	ConfigureNamed("retry-recover", func(value *testOptions) {
		value.Count = int(version.Load())
	}, services)

	provider := services.BuildServiceProvider()
	defer provider.(core.IDisposable).Dispose()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	setObserverRetryDelay(t, monitor, time.Millisecond)
	var notifications atomic.Int32
	monitor.OnChange(func(*testOptions, string) { notifications.Add(1) })
	if value := monitor.Get("retry-recover"); value.Count != 1 {
		t.Fatalf("unexpected initial value: %+v", value)
	}

	source.SetToken(flaky)
	version.Store(2)
	first.Raise()
	if notifications.Load() != 1 {
		t.Fatalf("current change was not delivered: %d", notifications.Load())
	}
	if monitor.LastError() == nil || !strings.Contains(monitor.LastError().Error(), "registration failure") {
		t.Fatalf("registration failure was not reported: %v", monitor.LastError())
	}
	select {
	case <-flaky._registered:
	case <-time.After(2 * time.Second):
		t.Fatal("failed token registration was not retried")
	}

	version.Store(3)
	flaky.Raise()
	if notifications.Load() != 2 {
		t.Fatalf("recovered token did not deliver the next change: %d", notifications.Load())
	}
	if value := monitor.Get("retry-recover"); value.Count != 3 {
		t.Fatalf("recovered options were not refreshed: %+v", value)
	}
}

func TestTokenRegistrationRecoveryReadsLatestToken(t *testing.T) {
	services := newServiceCollection()
	first := &notificationTestToken{}
	failed := &alwaysPanicRegistrationToken{}
	latest := &notificationTestToken{}
	source := &notificationTestSource{_name: "retry-latest", _token: first}
	addNotificationSource[*testOptions](services, source)
	var version atomic.Int32
	version.Store(1)
	ConfigureNamed("retry-latest", func(value *testOptions) {
		value.Count = int(version.Load())
	}, services)

	provider := services.BuildServiceProvider()
	defer provider.(core.IDisposable).Dispose()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	setObserverRetryDelay(t, monitor, 50*time.Millisecond)
	var notifications atomic.Int32
	monitor.OnChange(func(*testOptions, string) { notifications.Add(1) })
	monitor.Get("retry-latest")

	source.SetToken(failed)
	version.Store(2)
	first.Raise()
	if notifications.Load() != 1 {
		t.Fatalf("current change was not delivered: %d", notifications.Load())
	}

	source.SetToken(latest)
	version.Store(3)
	if !waitForCondition(t, 3*time.Second, func() bool { return notifications.Load() >= 2 }) {
		t.Fatal("retry did not recover the latest token")
	}
	if value := monitor.Get("retry-latest"); value.Count != 3 {
		t.Fatalf("latest options were not refreshed: %+v", value)
	}

	version.Store(4)
	latest.Raise()
	if notifications.Load() != 3 {
		t.Fatalf("latest token did not deliver the next change: %d", notifications.Load())
	}
}

func TestTokenRegistrationFailureStopsAfterBound(t *testing.T) {
	services := newServiceCollection()
	first := &notificationTestToken{}
	failing := &alwaysPanicRegistrationToken{}
	source := &notificationTestSource{_name: "retry-bound", _token: first}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("retry-bound", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	defer provider.(core.IDisposable).Dispose()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	setObserverRetryDelay(t, monitor, time.Millisecond)

	source.SetToken(failing)
	first.Raise()
	if !waitForCondition(t, 2*time.Second, func() bool {
		err := monitor.LastError()
		return err != nil && strings.Contains(err.Error(), "disabled after 5 attempts")
	}) {
		t.Fatalf("terminal registration failure was not reported: %v", monitor.LastError())
	}
	if attempts := failing.Attempts(); attempts != changeTokenMaxSubscriptionAttempts {
		t.Fatalf("registration attempts = %d, want %d", attempts, changeTokenMaxSubscriptionAttempts)
	}
	time.Sleep(20 * time.Millisecond)
	if attempts := failing.Attempts(); attempts != changeTokenMaxSubscriptionAttempts {
		t.Fatalf("registration retried after terminal failure: %d", attempts)
	}
}

func TestSynchronousRegistrationCallbackNotifiesOnce(t *testing.T) {
	services := newServiceCollection()
	first := &notificationTestToken{}
	immediate := &synchronousRegistrationToken{}
	source := &notificationTestSource{_name: "sync-register", _token: first}
	addNotificationSource[*testOptions](services, source)
	var version atomic.Int32
	version.Store(1)
	ConfigureNamed("sync-register", func(value *testOptions) {
		value.Count = int(version.Load())
	}, services)

	provider := services.BuildServiceProvider()
	defer provider.(core.IDisposable).Dispose()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var notifications atomic.Int32
	monitor.OnChange(func(*testOptions, string) { notifications.Add(1) })
	monitor.Get("sync-register")

	source.SetToken(immediate)
	version.Store(2)
	first.Raise()
	if notifications.Load() != 1 {
		t.Fatalf("synchronous registration callback notified %d times, want 1", notifications.Load())
	}
	if value := monitor.Get("sync-register"); value.Count != 2 {
		t.Fatalf("options were not refreshed: %+v", value)
	}
}

func TestMonitorDisposeCancelsRegistrationRetry(t *testing.T) {
	services := newServiceCollection()
	first := &notificationTestToken{}
	failing := &alwaysPanicRegistrationToken{}
	source := &notificationTestSource{_name: "retry-close", _token: first}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("retry-close", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	observer := setObserverRetryDelay(t, monitor, time.Second)

	source.SetToken(failing)
	first.Raise()
	observer._locker.Lock()
	scheduled := observer._retryTimer != nil
	observer._locker.Unlock()
	if !scheduled {
		t.Fatal("registration failure did not schedule a retry")
	}

	provider.(core.IDisposable).Dispose()
	observer._locker.Lock()
	scheduled = observer._retryTimer != nil
	observer._locker.Unlock()
	if scheduled {
		t.Fatal("monitor dispose did not cancel the registration retry timer")
	}
}

func TestConcurrentChangeCallbackSchedulesWakeup(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "wakeup", _token: token}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("wakeup", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider()
	defer provider.(core.IDisposable).Dispose()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	observer := setObserverRetryDelay(t, monitor, time.Millisecond)
	var notifications atomic.Int32
	monitor.OnChange(func(*testOptions, string) { notifications.Add(1) })

	observer._locker.Lock()
	generation := observer._generation
	observer._locker.Unlock()
	observer._syncLocker.Lock()
	observer.handle(generation)
	observer._syncLocker.Unlock()

	if !waitForCondition(t, 2*time.Second, func() bool { return notifications.Load() == 1 }) {
		t.Fatalf("scheduled wakeup did not deliver the change: %d", notifications.Load())
	}
}

type startupPanicChangeTokenSource struct {
	panicName bool
	token     core.IChangeToken
}

func (t startupPanicChangeTokenSource) Name() string {
	if t.panicName {
		panic("source name panic")
	}
	return "startup-panic"
}

func (t startupPanicChangeTokenSource) ChangeToken() core.IChangeToken {
	if t.panicName {
		return t.token
	}
	panic("source change token panic")
}

func TestInvalidStartupChangeSourceFailsFast(t *testing.T) {
	tests := []struct {
		name   string
		source func() IOptionsChangeTokenSource[*testOptions]
	}{
		{
			name: "nil token",
			source: func() IOptionsChangeTokenSource[*testOptions] {
				return &notificationTestSource{_name: "startup-nil", _token: nil}
			},
		},
		{
			name: "change token panic",
			source: func() IOptionsChangeTokenSource[*testOptions] {
				return startupPanicChangeTokenSource{}
			},
		},
		{
			name: "name panic",
			source: func() IOptionsChangeTokenSource[*testOptions] {
				return startupPanicChangeTokenSource{panicName: true, token: &notificationTestToken{}}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			services := newServiceCollection()
			addNotificationSource[*testOptions](services, test.source())
			handler := &recordingChangeErrorHandler{}
			services.AddSingletonByFactory(core.TypeOf[IOptionsChangeErrorHandler](), func(core.IServiceProvider) any {
				return handler
			})
			ConfigureNamed("startup-invalid", func(*testOptions) {}, services)

			assertPanics(t, func() {
				provider := services.BuildServiceProvider()
				ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
			})
			if errors := handler.Errors(); len(errors) != 0 {
				t.Fatalf("startup failure was reported to the runtime error handler: %v", errors)
			}
		})
	}
}
