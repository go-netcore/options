// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package options

import (
	"github.com/go-netcore/core"
)

// DefaultName is the name used by Configure and IOptions[T].Value.
const DefaultName = ""

// IOptions[T] provides the value for the default options name.
type IOptions[T any] interface {
	// Value returns the default named options value.
	Value() T
}

// IOptionsMonitor[T] provides the current default and named options values and
// change notifications. It is registered as a singleton and is disposed when its
// service provider is disposed.
type IOptionsMonitor[T any] interface {
	// CurrentValue returns the current value for the default name.
	CurrentValue() T
	// Get returns the current value for the specified name. Unknown names return
	// a zero-valued T; pointer option types are allocated as non-nil pointers.
	Get(string) T
	// OnChange registers a callback and returns a subscription that removes it.
	// Callbacks run synchronously on the token notifier goroutine and are
	// serialized per monitor. Callbacks should be fast and non-blocking and must
	// not synchronously re-enter or dispose the monitor. Callers may ignore the
	// returned subscription when the callback should live for the lifetime of the
	// options monitor. After the monitor is disposed, OnChange returns an inactive
	// subscription without registering the callback.
	OnChange(core.A2[T, string]) IOptionsChangeSubscription
	// LastError returns the most recent runtime options error isolated by the
	// monitor, including a change callback panic, value creation failure, or
	// change-source failure.
	LastError() error
}

// IOptionsChangeSubscription removes an options change callback when disposed.
// Dispose is idempotent and safe to call concurrently.
type IOptionsChangeSubscription interface {
	// Dispose removes the registered callback. It is idempotent and safe to call
	// concurrently.
	Dispose()
}

// IOptionsChangeErrorHandler receives runtime options errors. It is optional;
// when registered in the service collection, callback panics, value creation
// failures, and runtime change-source failures are reported without interrupting
// other listeners. Invalid change sources that fail while the monitor is being
// constructed panic immediately and are not delivered to this handler.
type IOptionsChangeErrorHandler interface {
	// HandleOptionsChangeError handles a runtime options error synchronously on
	// the monitor's notification path.
	HandleOptionsChangeError(error)
}

// IOptionsChangeTokenSource[T] notifies an options monitor that the options
// with the specified name may have changed. The source is responsible for
// observing configuration files, remote configuration or any other backing
// store; options itself does not interpret an options name as a file path.
//
// When the source rotates its token, it must notify the previously returned
// token. The monitor then re-reads ChangeToken and subscribes to the new token.
// Notifying a new token without first signalling the old token cannot be
// observed by any subscription-based monitor.
//
// Monitor construction fails fast by panic when a source is nil or its Name or
// initial ChangeToken is invalid. Runtime token reads and token registration
// failures are retried as configured and reported through
// IOptionsMonitor.LastError and IOptionsChangeErrorHandler.
type IOptionsChangeTokenSource[T any] interface {
	// Name returns the options name associated with this source.
	Name() string
	// ChangeToken returns the current change token for this source.
	ChangeToken() core.IChangeToken
}

// IOptionsSnapshot[T] provides named options cached independently for each DI
// scope. Reads in the same scope return the value created on first access,
// while a new scope creates fresh values. It does not observe change tokens.
type IOptionsSnapshot[T any] interface {
	// Value returns the snapshot for the default name.
	Value() T
	// Get returns the snapshot for the specified name.
	Get(string) T
}
