package options

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
)

func TestOptionsSnapshotCachesValuesPerScope(t *testing.T) {
	services := newServiceCollection()
	var version atomic.Int32
	version.Store(1)
	var defaultCalls atomic.Int32
	var namedCalls atomic.Int32

	Configure(func(value *testOptions) {
		defaultCalls.Add(1)
		value.Name = "default"
		value.Count = int(version.Load())
	}, services)
	Configure(func(value *testOptions) {
		defaultCalls.Add(1)
		value.Count += 10
	}, services)
	ConfigureNamed("named", func(value *testOptions) {
		namedCalls.Add(1)
		value.Name = "named"
		value.Count = int(version.Load())
	}, services)

	provider := services.BuildServiceProvider()
	firstScope := provider.CreateScope()
	first := ginject.GetRequiredService[IOptionsSnapshot[*testOptions]](firstScope.ServiceProvider())
	again := ginject.GetRequiredService[IOptionsSnapshot[*testOptions]](firstScope.ServiceProvider())
	if first != again {
		t.Fatal("the same scope must resolve the same snapshot service")
	}
	if defaultCalls.Load() != 0 || namedCalls.Load() != 0 {
		t.Fatal("configuration actions must not run while constructing the snapshot")
	}

	firstDefault := first.Value()
	if firstDefault.Name != "default" || firstDefault.Count != 11 {
		t.Fatalf("unexpected default snapshot: %+v", firstDefault)
	}
	if cached := first.Value(); cached != firstDefault {
		t.Fatal("the same scope must reuse the default snapshot")
	}
	firstNamed := first.Get("named")
	if firstNamed.Name != "named" || firstNamed.Count != 1 {
		t.Fatalf("unexpected named snapshot: %+v", firstNamed)
	}
	if defaultCalls.Load() != 2 || namedCalls.Load() != 1 {
		t.Fatalf("unexpected action counts: default=%d named=%d", defaultCalls.Load(), namedCalls.Load())
	}

	version.Store(2)
	if cached := first.Value(); cached != firstDefault {
		t.Fatal("existing snapshot changed after the configuration version changed")
	}
	if cached := first.Get("named"); cached != firstNamed {
		t.Fatal("existing named snapshot changed after the configuration version changed")
	}
	if defaultCalls.Load() != 2 || namedCalls.Load() != 1 {
		t.Fatalf("cached snapshot reads executed actions again: default=%d named=%d", defaultCalls.Load(), namedCalls.Load())
	}

	secondScope := provider.CreateScope()
	second := ginject.GetRequiredService[IOptionsSnapshot[*testOptions]](secondScope.ServiceProvider())
	if second == first {
		t.Fatal("different scopes must resolve different snapshot services")
	}
	secondDefault := second.Value()
	if secondDefault == firstDefault {
		t.Fatal("different scopes must not share the default snapshot value")
	}
	if secondDefault.Name != "default" || secondDefault.Count != 12 {
		t.Fatalf("unexpected refreshed default snapshot: %+v", secondDefault)
	}
	secondNamed := second.Get("named")
	if secondNamed.Count != 2 {
		t.Fatalf("unexpected refreshed named snapshot: %+v", secondNamed)
	}
	if defaultCalls.Load() != 4 || namedCalls.Load() != 2 {
		t.Fatalf("new scope did not execute actions again: default=%d named=%d", defaultCalls.Load(), namedCalls.Load())
	}

	missing := second.Get("missing")
	if missing == nil || missing.Name != "" || missing.Count != 0 {
		t.Fatalf("unexpected unknown-name snapshot: %+v", missing)
	}
	if cached := second.Get("missing"); cached != missing {
		t.Fatal("unknown-name snapshots must be cached within the scope")
	}
}

func TestOptionsSnapshotIsIsolatedFromMonitorChanges(t *testing.T) {
	services := newServiceCollection()
	token := &manualChangeToken{}
	source := &manualChangeSource[*testOptions]{name: "watched", token: token}
	services.AddSingletonByFactory(core.TypeOf[IOptionsChangeTokenSource[*testOptions]](), func(core.IServiceProvider) any {
		return source
	})

	var version atomic.Int32
	version.Store(1)
	ConfigureNamed("watched", func(value *testOptions) {
		value.Count = int(version.Load())
	}, services)

	provider := services.BuildServiceProvider()
	monitor := ginject.GetRequiredService[IOptionsMonitor[*testOptions]](provider)
	if value := monitor.Get("watched"); value.Count != 1 {
		t.Fatalf("unexpected initial monitor value: %+v", value)
	}

	firstScope := provider.CreateScope()
	first := ginject.GetRequiredService[IOptionsSnapshot[*testOptions]](firstScope.ServiceProvider())
	firstValue := first.Get("watched")
	if firstValue.Count != 1 {
		t.Fatalf("unexpected initial snapshot: %+v", firstValue)
	}

	version.Store(2)
	token.Raise()
	if value := monitor.Get("watched"); value.Count != 2 {
		t.Fatalf("monitor did not refresh after the change: %+v", value)
	}
	if value := first.Get("watched"); value != firstValue || value.Count != 1 {
		t.Fatalf("existing snapshot changed after a monitor notification: %+v", value)
	}

	secondScope := provider.CreateScope()
	second := ginject.GetRequiredService[IOptionsSnapshot[*testOptions]](secondScope.ServiceProvider())
	if value := second.Get("watched"); value.Count != 2 {
		t.Fatalf("new scope did not observe the current configuration: %+v", value)
	}
}

func TestOptionsSnapshotConcurrentFirstGetCreatesValueExactlyOnce(t *testing.T) {
	services := newServiceCollection()
	var calls atomic.Int32
	ConfigureNamed("slow", func(value *testOptions) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		value.Name = "created"
		value.Count = 42
	}, services)

	provider := services.BuildServiceProvider()
	scope := provider.CreateScope()
	snapshot := ginject.GetRequiredService[IOptionsSnapshot[*testOptions]](scope.ServiceProvider())

	const workers = 64
	results := make(chan *testOptions, workers)
	var wait sync.WaitGroup
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wait.Done()
			results <- snapshot.Get("slow")
		}()
	}
	wait.Wait()
	close(results)

	for value := range results {
		if value.Name != "created" || value.Count != 42 {
			t.Fatalf("unexpected concurrent snapshot result: %+v", value)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("configuration action executed %d times, want 1", calls.Load())
	}
}

func TestOptionsSnapshotRequiresScope(t *testing.T) {
	services := newServiceCollection()
	ConfigureNamed("scoped", func(value *testOptions) {
		value.Name = "scoped"
	}, services)

	provider := services.BuildServiceProvider()
	assertPanics(t, func() {
		ginject.GetRequiredService[IOptionsSnapshot[*testOptions]](provider)
	})
}
