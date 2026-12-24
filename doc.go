// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

// Package options provides strongly typed configuration values and their
// dependency-injection integration for GO-NETCORE.
//
// Configure registers a default options action; ConfigureNamed registers an
// action for one named options set. Actions are stored during service
// registration and run in registration order only when the value is first
// requested. Each name has an independent cached value. Concurrent first reads
// create that value exactly once.
//
// The package implements IOptions[T], IOptionsMonitor[T], and
// IOptionsSnapshot[T]. IOptions.Value is the default named value.
// IOptionsMonitor exposes CurrentValue, named Get, change subscriptions, and
// LastError. IOptionsSnapshot provides a scoped view whose values are cached
// independently in each DI scope. It does not read configuration files,
// interpret an options name as a path, validate values, or deep-copy mutable
// option objects.
//
// # Requirements
//
// Go 1.21 or later, github.com/go-netcore/core v1.0.8 or a compatible version,
// and github.com/go-netcore/ginject v1.0.7 or a compatible version are required.
//
// # Usage
//
//	services := core.New[*ginject.ServiceCollection]()
//	options.Configure(func(value *AppOptions) {
//		value.Host = "127.0.0.1"
//		value.Port = 8080
//	}, services)
//	options.Configure(func(value *AppOptions) {
//		value.Port++
//	}, services)
//
//	provider := services.BuildServiceProvider()
//	current := ginject.GetRequiredService[options.IOptions[*AppOptions]](provider)
//	monitor := ginject.GetRequiredService[options.IOptionsMonitor[*AppOptions]](provider)
//	scope := provider.CreateScope()
//	snapshot := ginject.GetRequiredService[options.IOptionsSnapshot[*AppOptions]](scope.ServiceProvider())
//
//	// current and monitor share the singleton cache; snapshot caches its own
//	// value for this scope. All reads resolve to 127.0.0.1:8081.
//	fmt.Println(current.Value().Host, monitor.CurrentValue().Port, snapshot.Value().Port)
//
// An unknown name returns the zero value of T. For pointer option types, T is
// allocated and a non-nil zero-valued pointer is returned. Configuration actions
// for a name are copied before execution, so later registration does not change
// an already-created cached value.
//
// # Snapshots
//
// IOptionsSnapshot[T] is registered as a scoped service. Each DI scope receives
// an independent snapshot cache. The first Value or Get read for a name creates
// and caches that value for the lifetime of the scope; later reads in the same
// scope return the cached value even after configuration changes. A new scope
// creates values again. Snapshots do not subscribe to change tokens or invoke
// change callbacks.
//
// # Change notifications
//
// A configuration provider may implement IOptionsChangeTokenSource[T] and
// register it in the service collection. OnChange returns an
// IOptionsChangeSubscription whose Dispose method removes the callback
// idempotently. When the source token fires, the cached value for that name is
// invalidated and callbacks receive a freshly created value.
//
// A source that rotates its token must notify the previously returned token.
// The monitor then reads ChangeToken, subscribes to the new token, and ignores
// late callbacks from stale generations. Notifications are serialized per
// monitor. A callback panic is isolated, recorded by LastError, and optionally
// delivered to an IOptionsChangeErrorHandler without stopping later callbacks.
// A token registration panic is also isolated. The monitor retries with the
// source's latest token using bounded backoff; after the retry limit the source
// is disabled and the terminal error is recorded in LastError.
// During monitor construction, a nil source or a source whose Name or initial
// ChangeToken is invalid fails fast by panic instead of being reported to
// IOptionsChangeErrorHandler.
//
// Change callbacks execute synchronously on the token notifier goroutine and are
// serialized per monitor. A slow callback blocks its change source, other
// notifications, and Dispose; callbacks must be fast, non-blocking, and must
// not re-enter or dispose the monitor.
//
// # Concurrency and lifecycle
//
// Readers may call Value, CurrentValue, and Get concurrently, including
// snapshot reads within the same scope. Cache hits use read locks; invalidation
// does not cancel a read already in progress. A Get that observed an entry
// before invalidation may return that value, while reads started after
// invalidation completes create a fresh value. OnChange, subscription
// disposal, token rotation, and Dispose are synchronized. Disposing the service
// provider disposes the monitor, clears callbacks and cache, and stops future
// change delivery. A CurrentValue or Get call started after Dispose panics; an
// in-flight Get may finish, but its cache entry is discarded. OnChange after
// Dispose returns an inactive subscription.
//
// Option values are cached and shared within their service lifetime. Callers
// must treat them as read-only after creation unless the application
// deliberately coordinates mutation. A configuration action should mutate a
// pointer option type or a reference type in place; an ordinary value receiver
// cannot modify the original value.
//
// # Current limitations
//
// PostConfigure, validation, ValidateOnStart, configuration binding, file
// watching, and deep-copy semantics are not implemented. The core change-token
// contract has no unregister operation; disposing a monitor therefore leaves
// token callbacks that are generation-guarded no-ops and do not retain the
// disposed monitor. A source that exhausts registration retries remains disabled
// until a new provider is created.
//
// # Core Objects
//
//	IOptions[T]
//	IOptionsMonitor[T]
//	IOptionsSnapshot[T]
//	IOptionsChangeSubscription
//	IOptionsChangeErrorHandler
//	IOptionsChangeTokenSource[T]
package options
