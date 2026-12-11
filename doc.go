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
// The package implements IOptions[T] and IOptionsMonitor[T]. IOptions.Value is
// the default named value. IOptionsMonitor exposes CurrentValue, named Get,
// change subscriptions, and LastError. It does not read configuration files,
// interpret an options name as a path, validate values, or deep-copy mutable
// option objects.
//
// # Requirements
//
// Go 1.21 or later, github.com/go-netcore/core v1.0.4 or a compatible version,
// and github.com/go-netcore/ginject v1.0.3 or a compatible version are required.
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
//	provider := services.BuildServiceProvider(nil)
//	current := ginject.GetRequiredService[options.IOptions[*AppOptions]](provider)
//	monitor := ginject.GetRequiredService[options.IOptionsMonitor[*AppOptions]](provider)
//
//	// Both reads use the same cached default value: 127.0.0.1:8081.
//	fmt.Println(current.Value().Host, monitor.CurrentValue().Port)
//
// An unknown name returns the zero value of T. For pointer option types, T is
// allocated and a non-nil zero-valued pointer is returned. Configuration actions
// for a name are copied before execution, so later registration does not change
// an already-created cached value.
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
//
// # Concurrency and lifecycle
//
// Readers may call Value, CurrentValue, and Get concurrently. OnChange,
// dispose, token rotation, and Close are synchronized. Closing the service
// provider closes the monitor, clears callbacks and cache, and stops future
// change delivery. A change callback must not synchronously re-enter the same
// monitor's notification path or close the same monitor.
//
// Option values are cached and shared. Callers must treat them as read-only
// after creation unless the application deliberately coordinates mutation. A
// configuration action should mutate a pointer option type or a reference type
// in place; an ordinary value receiver cannot modify the original value.
//
// # Current limitations
//
// IOptionsSnapshot, PostConfigure, validation, ValidateOnStart, configuration
// binding, file watching, and deep-copy semantics are not implemented. The
// core change-token contract has no unregister operation; closing a monitor
// therefore leaves token callbacks that are generation-guarded no-ops and do
// not retain the closed monitor.
//
// # Core Objects
//
//	IOptions[T]
//	IOptionsMonitor[T]
//	IOptionsChangeSubscription
//	IOptionsChangeTokenSource[T]
package options
