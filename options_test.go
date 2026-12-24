package options

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
)

type testOptions struct {
	Name  string
	Count int
}

func newServiceCollection() *ginject.ServiceCollection {
	services := core.New[*ginject.ServiceCollection]()
	return services
}

func TestConfigureComposesActionsAndKeepsNamesIsolated(t *testing.T) {
	services := newServiceCollection()
	var defaultCalls atomic.Int32
	var namedCalls atomic.Int32

	Configure(func(value *testOptions) {
		defaultCalls.Add(1)
		value.Name = "default"
		value.Count = 1
	}, services)
	Configure(func(value *testOptions) {
		defaultCalls.Add(1)
		value.Name += "-second"
		value.Count += 2
	}, services)
	ConfigureNamed("named", func(value *testOptions) {
		namedCalls.Add(1)
		value.Name = "named"
		value.Count = 10
	}, services)

	if defaultCalls.Load() != 0 || namedCalls.Load() != 0 {
		t.Fatal("configuration actions must not run during registration")
	}

	provider := services.BuildServiceProvider()
	io := ginject.GetRequiredService[IOptions[*testOptions]](provider)
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)

	defaultValue := io.Value()
	if defaultValue.Name != "default-second" || defaultValue.Count != 3 {
		t.Fatalf("unexpected default options: %+v", defaultValue)
	}
	if defaultCalls.Load() != 2 || namedCalls.Load() != 0 {
		t.Fatalf("unexpected action counts: default=%d named=%d", defaultCalls.Load(), namedCalls.Load())
	}

	if value := monitor.CurrentValue(); value.Name != "default-second" || value.Count != 3 {
		t.Fatalf("CurrentValue must share the default cache: %+v", value)
	}
	if value := monitor.Get("named"); value.Name != "named" || value.Count != 10 {
		t.Fatalf("unexpected named options: %+v", value)
	}
	if defaultCalls.Load() != 2 || namedCalls.Load() != 1 {
		t.Fatalf("cached reads executed actions again: default=%d named=%d", defaultCalls.Load(), namedCalls.Load())
	}
}

func TestConcurrentFirstGetCreatesValueExactlyOnce(t *testing.T) {
	services := newServiceCollection()
	var calls atomic.Int32
	ConfigureNamed("slow", func(value *testOptions) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		value.Name = "created"
		value.Count = 42
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)

	const workers = 64
	results := make(chan *testOptions, workers)
	var wait sync.WaitGroup
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wait.Done()
			results <- monitor.Get("slow")
		}()
	}
	wait.Wait()
	close(results)

	for value := range results {
		if value.Name != "created" || value.Count != 42 {
			t.Fatalf("unexpected concurrent result: %+v", value)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("configuration action executed %d times, want 1", calls.Load())
	}
}

func TestUnknownNameReturnsZeroValue(t *testing.T) {
	services := newServiceCollection()
	ConfigureNamed("known", func(value *testOptions) {
		value.Name = "known"
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)

	value := monitor.Get("missing")
	if value == nil {
		t.Fatal("unknown name must return a non-nil pointer for pointer option types")
	}
	if value.Name != "" || value.Count != 0 {
		t.Fatalf("unknown name returned a configured value: %+v", value)
	}
}

type manualChangeToken struct {
	locker    sync.Mutex
	callbacks []func([]any)
	changed   bool
}

func (t *manualChangeToken) HasChange() bool {
	t.locker.Lock()
	defer t.locker.Unlock()
	return t.changed
}

func (t *manualChangeToken) RegisterChangeCallback(callback func([]any), states ...any) {
	t.locker.Lock()
	t.callbacks = append(t.callbacks, callback)
	t.locker.Unlock()
}

func (t *manualChangeToken) Raise() {
	t.locker.Lock()
	t.changed = true
	callbacks := append([]func([]any){}, t.callbacks...)
	t.locker.Unlock()
	for _, callback := range callbacks {
		callback(nil)
	}
}

type manualChangeSource[T any] struct {
	name  string
	token *manualChangeToken
}

func (s *manualChangeSource[T]) Name() string                   { return s.name }
func (s *manualChangeSource[T]) ChangeToken() core.IChangeToken { return s.token }

func TestChangeSourceInvalidatesCacheAndInvokesEveryCallback(t *testing.T) {
	services := newServiceCollection()
	token := &manualChangeToken{}
	source := &manualChangeSource[*testOptions]{name: "watched", token: token}
	services.AddSingletonByFactory(core.TypeOf[IOptionsChangeTokenSource[*testOptions]](), func(core.IServiceProvider) any {
		return source
	})

	var version atomic.Int32
	version.Store(1)
	var calls atomic.Int32
	ConfigureNamed("watched", func(value *testOptions) {
		calls.Add(1)
		value.Count = int(version.Load())
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	if value := monitor.Get("watched"); value.Count != 1 {
		t.Fatalf("unexpected initial value: %+v", value)
	}

	var observed []int
	monitor.OnChange(func(value *testOptions, name string) {
		if name != "watched" {
			t.Errorf("unexpected changed name %q", name)
		}
		observed = append(observed, value.Count)
	})
	monitor.OnChange(func(value *testOptions, name string) {
		observed = append(observed, value.Count)
	})

	version.Store(2)
	token.Raise()

	if len(observed) != 2 || observed[0] != 2 || observed[1] != 2 {
		t.Fatalf("unexpected change notifications: %v", observed)
	}
	if calls.Load() != 2 {
		t.Fatalf("configuration action executed %d times, want 2", calls.Load())
	}
	if value := monitor.Get("watched"); value.Count != 2 {
		t.Fatalf("cache was not refreshed: %+v", value)
	}
}

func TestChangeWithoutListenersOnlyInvalidatesCache(t *testing.T) {
	services := newServiceCollection()
	token := &manualChangeToken{}
	source := &manualChangeSource[*testOptions]{name: "watched", token: token}
	services.AddSingletonByFactory(core.TypeOf[IOptionsChangeTokenSource[*testOptions]](), func(core.IServiceProvider) any {
		return source
	})

	var calls atomic.Int32
	ConfigureNamed("watched", func(value *testOptions) {
		calls.Add(1)
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	monitor.Get("watched")
	token.Raise()

	if calls.Load() != 1 {
		t.Fatalf("change without listeners must not recreate options early, calls=%d", calls.Load())
	}
	monitor.Get("watched")
	if calls.Load() != 2 {
		t.Fatalf("cache was not invalidated, calls=%d", calls.Load())
	}
}

func TestConfigureRejectsInvalidArguments(t *testing.T) {
	services := newServiceCollection()
	assertPanics(t, func() {
		Configure[*testOptions](nil, services)
	})
	assertPanics(t, func() {
		Configure[*testOptions](func(*testOptions) {}, nil)
	})

	ConfigureNamed("valid", func(value *testOptions) {}, services)
	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	assertPanics(t, func() {
		monitor.OnChange(nil)
	})
}

func TestGetAfterMonitorDisposePanics(t *testing.T) {
	services := newServiceCollection()
	var calls atomic.Int32
	ConfigureNamed("closed", func(value *testOptions) {
		calls.Add(1)
		value.Name = "configured"
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	if value := monitor.Get("closed"); value.Name != "configured" {
		t.Fatalf("unexpected initial value: %+v", value)
	}
	provider.(core.IDisposable).Dispose()

	assertPanics(t, func() {
		monitor.Get("closed")
	})
	if calls.Load() != 1 {
		t.Fatalf("Get after close executed the configuration action: calls=%d", calls.Load())
	}
}

func TestInFlightGetIsRemovedFromCacheAfterMonitorDispose(t *testing.T) {
	services := newServiceCollection()
	entered := make(chan struct{})
	release := make(chan struct{})
	ConfigureNamed("slow", func(value *testOptions) {
		close(entered)
		<-release
		value.Name = "created"
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	result := make(chan *testOptions, 1)
	go func() {
		result <- monitor.Get("slow")
	}()
	<-entered

	provider.(core.IDisposable).Dispose()
	close(release)
	if value := <-result; value == nil || value.Name != "created" {
		t.Fatalf("unexpected in-flight result: %+v", value)
	}

	concrete, ok := monitor.(*optionsMonitor[*testOptions])
	if !ok {
		t.Fatalf("monitor type = %T, want *optionsMonitor", monitor)
	}
	if value, ok := concrete._cache.TryRemove("slow"); ok {
		t.Fatalf("cache was repopulated after close: %+v", value)
	}
}

func assertPanics(t *testing.T, action func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	action()
}
