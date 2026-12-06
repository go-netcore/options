# GO-NETCORE Strongly Typed Options

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/options.svg)](https://pkg.go.dev/github.com/go-netcore/options)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/options.svg?style=flat-square)](https://github.com/go-netcore/options/tags)

<div align="left">

[中文](README.md) | English

</div>

`options` provides strongly typed configuration values and dependency-injection integration for GO-NETCORE. Configuration actions are stored during service registration and run in registration order on first read. Each name has an independent cache, and concurrent first reads create the value exactly once.

The module implements `IOptions[T]`, `IOptionsMonitor[T]`, named options, change-token notifications, callback subscriptions, and isolated error reporting. It does not read configuration files, interpret an options name as a file path, validate values, deep-copy mutable option objects, or implement an external configuration source.

## Requirements

- Go 1.21 or later.
- `github.com/go-netcore/core v1.0.2` or a compatible version.
- `github.com/go-netcore/ginject v1.0.1` or a compatible version.

## Installation

```bash
go get github.com/go-netcore/options@latest
```

## Quick Start

```go
package main

import (
	"fmt"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/options"
)

type AppOptions struct {
	Host string
	Port int
}

func main() {
	services := core.New[*ginject.ServiceCollection]()
	options.Configure(func(value *AppOptions) {
		value.Host = "127.0.0.1"
		value.Port = 8080
	}, services)
	options.Configure(func(value *AppOptions) {
		value.Port++
	}, services)

	provider := services.BuildServiceProvider(nil)
	current := ginject.GetRequiredService[options.IOptions[*AppOptions]](provider)
	monitor := ginject.GetRequiredService[options.IOptionsMonitor[*AppOptions]](provider)

	fmt.Printf("%s:%d\n", current.Value().Host, monitor.CurrentValue().Port)
}
```

Output:

```text
127.0.0.1:8081
```

Neither action runs before the first read. The first read of the default name applies both actions in registration order. `IOptions[T]` and `IOptionsMonitor[T]` then share the same cached value.

## Capabilities

- `Configure` registers actions for the default name, which is the empty string.
- `ConfigureNamed` registers an isolated value for a specific name.
- Multiple actions for one name are composed in registration order and execute once on first read.
- `IOptions[T].Value` and `IOptionsMonitor[T].CurrentValue` read the default value.
- `IOptionsMonitor[T].Get(name)` reads a named value; an unknown name returns the zero value of T.
- `OnChange` registers a callback and returns an `IOptionsChangeSubscription` with an idempotent `Dispose`.
- `LastError` returns the most recent asynchronous options error.
- `IOptionsChangeErrorHandler` can receive callback panics, token-registration failures, and value-creation failures.
- Closing the service provider closes the monitor, clears its cache, and stops future notifications.

## Configuration and Lifecycle

Configuration actions do not run when `Configure` or `ConfigureNamed` is called. After the DI container is built, the first call to `Value`, `CurrentValue`, or `Get` creates the value for that name. The action order and value are fixed after creation; later registrations do not modify an existing cached value.

An unknown name returns the zero value of `T` without an error. For pointer option types, the framework allocates a non-nil zero-valued object. Callers should treat cached values as read-only. Reconfiguration and change notifications should replace the cache rather than mutate a shared object concurrently.

## Change Notifications

A configuration source implements `IOptionsChangeTokenSource[T]` and registers itself in the service collection. When its token fires, the cache for the corresponding name is invalidated; if listeners exist, the monitor recreates the value and notifies every callback.

A source that rotates its token must notify the previously returned token. The monitor then reads `ChangeToken()` and subscribes to the new token. Late callbacks from an old token are ignored by generation.

Notifications for one monitor are serialized. A single callback panic is isolated and recorded by `LastError`; it does not prevent later callbacks from running. An optional `IOptionsChangeErrorHandler` also receives the error. A callback must not synchronously re-enter the same monitor or close it from inside the callback.

## Concurrency and Mutability

- Multiple goroutines may read the same or different names concurrently; first creation is exactly-once under the cache lock.
- `OnChange`, subscription disposal, token rotation, and close operations are synchronized.
- Option values are not deep-copied; callers own the read-only contract for slices, maps, pointer fields, and other shared content.
- Configuration actions should mutate pointer options or reference types; an ordinary value receiver cannot modify the original value.

## Current Limitations

- `IOptionsSnapshot[T]`, `PostConfigure`, validation, and `ValidateOnStart` are not implemented.
- JSON, environment-variable, and remote configuration binding, as well as file watching, are not provided.
- `core.IChangeToken` has no unregister operation. After a monitor closes, residual token callbacks are generation-guarded no-ops but cannot be removed from the token.
- Unknown names are cached as zero values instead of returning a “not configured” error.
- The public monitor is an interface; error and close capabilities are exposed through `LastError`, `IOptionsChangeErrorHandler`, and container disposal.

## Documentation

- [API reference](https://pkg.go.dev/github.com/go-netcore/options)
- [Guide](https://doc.go-netcore.net/en/options)
- [Source repository](https://github.com/go-netcore/options)

## License

This project is licensed under the [Apache License 2.0](LICENSE).
