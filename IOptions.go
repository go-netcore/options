package options

import (
	"github.com/go-netcore/core"
)

// DefaultName is the name used by Configure and IOptions[T].Value.
const DefaultName = ""

type IOptions[T any] interface {
	Value() T
}

type IOptionsMonitor[T any] interface {
	CurrentValue() T
	Get(string) T
	// OnChange registers a callback and returns a subscription that removes it.
	// Callers may ignore the returned subscription when the callback should live
	// for the lifetime of the options monitor.
	OnChange(core.A2[T, string]) IOptionsChangeSubscription
	// LastError returns the most recent asynchronous options error, including a
	// change callback panic that was isolated by the monitor.
	LastError() error
}

// IOptionsChangeSubscription removes an options change callback when disposed.
// Dispose is idempotent and safe to call concurrently.
type IOptionsChangeSubscription interface {
	Dispose()
}

// IOptionsChangeErrorHandler receives asynchronous options errors. It is
// optional; when registered in the service collection, callback panics and
// change-source failures are reported without interrupting other listeners.
type IOptionsChangeErrorHandler interface {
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
type IOptionsChangeTokenSource[T any] interface {
	Name() string
	ChangeToken() core.IChangeToken
}

// TODO: implement next version
//type IOptionsSnapshot[T any] interface {
//	Value() T
//	Get(string) T
//}
