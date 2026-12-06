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

	provider := services.BuildServiceProvider(nil)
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

	provider := services.BuildServiceProvider(nil)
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

	provider := services.BuildServiceProvider(nil)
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

func TestMonitorCloseReleasesCallbacksAndIgnoresLateChanges(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "close", _token: token}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("close", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider(nil)
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	var calls atomic.Int32
	subscription := monitor.OnChange(func(*testOptions, string) { calls.Add(1) })

	if err := ginject.CloseProvider(provider); err != nil {
		t.Fatalf("closing provider: %v", err)
	}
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

	provider := services.BuildServiceProvider(nil)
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

	provider := services.BuildServiceProvider(nil)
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

	provider := services.BuildServiceProvider(nil)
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

	provider := services.BuildServiceProvider(nil)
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

func TestMonitorCloseIsIdempotent(t *testing.T) {
	services := newServiceCollection()
	token := &notificationTestToken{}
	source := &notificationTestSource{_name: "close-idempotent", _token: token}
	addNotificationSource[*testOptions](services, source)
	ConfigureNamed("close-idempotent", func(*testOptions) {}, services)

	provider := services.BuildServiceProvider(nil)
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	closer, ok := monitor.(interface{ Close() error })
	if !ok {
		t.Fatal("options monitor does not implement Close")
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("first close failed: %v", err)
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("second close failed: %v", err)
	}
}
