package internal

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-netcore/core"
)

func TestMonitorCacheGetOrAddExactlyOnce(t *testing.T) {
	cache := core.New[*MonitorCache[int]]()

	var calls atomic.Int32
	var created atomic.Int32
	const workers = 64
	results := make(chan int, workers)
	var wait sync.WaitGroup
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wait.Done()
			value, added := cache.GetOrAdd("key", func() int {
				calls.Add(1)
				time.Sleep(10 * time.Millisecond)
				return 7
			})
			if added {
				created.Add(1)
			}
			results <- value
		}()
	}
	wait.Wait()
	close(results)

	for value := range results {
		if value != 7 {
			t.Fatalf("unexpected cached value: %d", value)
		}
	}
	if calls.Load() != 1 || created.Load() != 1 {
		t.Fatalf("factory calls=%d created=%d, want 1/1", calls.Load(), created.Load())
	}
	if value, added := cache.GetOrAdd("key", func() int {
		t.Fatal("cached factory must not run")
		return 0
	}); value != 7 || added {
		t.Fatalf("unexpected cached result: value=%d added=%v", value, added)
	}
}

func TestMonitorCacheAddRemoveClear(t *testing.T) {
	cache := core.New[*MonitorCache[string]]()

	if !cache.TryAdd("a", "one") {
		t.Fatal("first TryAdd must succeed")
	}
	if cache.TryAdd("a", "two") {
		t.Fatal("duplicate TryAdd must fail")
	}
	if value, ok := cache.GetOrAdd("a", func() string {
		t.Fatal("existing value must not be recreated")
		return ""
	}); ok || value != "one" {
		t.Fatalf("unexpected existing value: value=%q ok=%v", value, ok)
	}
	if value, ok := cache.TryRemove("a"); !ok || value != "one" {
		t.Fatalf("unexpected removed value: value=%q ok=%v", value, ok)
	}
	if _, ok := cache.TryRemove("a"); ok {
		t.Fatal("removing a missing key must fail")
	}

	if !cache.TryAdd("b", "two") {
		t.Fatal("TryAdd after removal must succeed")
	}
	cache.Clear()
	if _, ok := cache.TryRemove("b"); ok {
		t.Fatal("Clear must remove all entries")
	}
}

func TestFactoryComposesActionsInOrder(t *testing.T) {
	factory := core.New[*Factory[*testFactoryValue]]()
	factory.Set("name", func(value *testFactoryValue) {
		value.Steps = append(value.Steps, "first")
	})
	factory.Set("name", func(value *testFactoryValue) {
		value.Steps = append(value.Steps, "second")
	})

	value := factory.Create("name")
	if len(value.Steps) != 2 || value.Steps[0] != "first" || value.Steps[1] != "second" {
		t.Fatalf("unexpected action order: %v", value.Steps)
	}
	if unknown := factory.Create("missing"); unknown == nil || len(unknown.Steps) != 0 {
		t.Fatalf("unknown name must return a zero value: %+v", unknown)
	}
}

func TestMonitorCacheRemoveWaitsForInFlightCreation(t *testing.T) {
	cache := core.New[*MonitorCache[string]]()
	entered := make(chan struct{})
	release := make(chan struct{})
	getResult := make(chan string, 1)
	go func() {
		value, _ := cache.GetOrAdd("key", func() string {
			close(entered)
			<-release
			return "old"
		})
		getResult <- value
	}()
	<-entered

	type removeResult struct {
		value string
		ok    bool
	}
	removed := make(chan removeResult, 1)
	go func() {
		value, ok := cache.TryRemove("key")
		removed <- removeResult{value: value, ok: ok}
	}()

	select {
	case result := <-removed:
		t.Fatalf("TryRemove returned before in-flight creation completed: %+v", result)
	case <-time.After(20 * time.Millisecond):
	}

	close(release)
	if value := <-getResult; value != "old" {
		t.Fatalf("in-flight GetOrAdd returned %q, want old", value)
	}
	result := <-removed
	if !result.ok || result.value != "old" {
		t.Fatalf("TryRemove = (%q, %v), want (old, true)", result.value, result.ok)
	}

	value, created := cache.GetOrAdd("key", func() string { return "new" })
	if value != "new" || !created {
		t.Fatalf("post-remove GetOrAdd = (%q, %v), want (new, true)", value, created)
	}
}

func TestMonitorCacheClearDoesNotWaitForInFlightCreation(t *testing.T) {
	cache := core.New[*MonitorCache[string]]()
	entered := make(chan struct{})
	release := make(chan struct{})
	getResult := make(chan string, 1)
	go func() {
		value, _ := cache.GetOrAdd("key", func() string {
			close(entered)
			<-release
			return "old"
		})
		getResult <- value
	}()
	<-entered

	cleared := make(chan struct{})
	go func() {
		cache.Clear()
		close(cleared)
	}()
	select {
	case <-cleared:
	case <-time.After(time.Second):
		t.Fatal("Clear blocked on an in-flight value creation")
	}

	close(release)
	if value := <-getResult; value != "old" {
		t.Fatalf("in-flight GetOrAdd returned %q, want old", value)
	}
	value, created := cache.GetOrAdd("key", func() string { return "new" })
	if value != "new" || !created {
		t.Fatalf("post-clear GetOrAdd = (%q, %v), want (new, true)", value, created)
	}
}

type testFactoryValue struct {
	Steps []string
}

type testChangeToken struct{}

func (testChangeToken) HasChange() bool                                   { return false }
func (testChangeToken) RegisterChangeCallback(func(states []any), ...any) {}

func TestChangeTokenSourceStoresToken(t *testing.T) {
	source := core.New[*ChangeTokenSource[int]]("watched")
	token := testChangeToken{}
	source.SetChangeToken(token)

	if source.Name() != "watched" {
		t.Fatalf("unexpected source name %q", source.Name())
	}
	if source.ChangeToken() != token {
		t.Fatal("change token was not stored on the source")
	}
}
