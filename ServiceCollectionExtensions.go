// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package options

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/options/internal"
)

// Configure registers a configuration action for the default options instance
// of T and ensures the options contracts for T are registered in the service
// collection.
func Configure[T any](action func(T), services ginject.IServiceCollection) {
	ConfigureNamed[T](DefaultName, action, services)
}

// ConfigureNamed configures the named instance of T. Multiple actions for
// the same name are applied in registration order when the value is first
// requested.
func ConfigureNamed[T any](name string, action func(T), services ginject.IServiceCollection) {
	if services == nil {
		panic("the service collection cannot be nil")
	}
	if action == nil {
		panic("the options configuration action cannot be nil")
	}

	services.TryAddByFactory(core.TypeOf[IOptionsMonitor[T]](), func(provider core.IServiceProvider) any {
		return core.New[*optionsMonitor[T]](provider)
	}, ginject.Singleton)
	services.TryAddByFactory(core.TypeOf[IOptions[T]](), func(provider core.IServiceProvider) any {
		return ginject.GetRequiredService[IOptionsMonitor[T]](provider)
	}, ginject.Singleton)
	services.TryAddByFactory(core.TypeOf[IOptionsSnapshot[T]](), func(provider core.IServiceProvider) any {
		return core.New[*optionsSnapshot[T]](provider)
	}, ginject.Scope)
	services.AddTransientByFactory(core.TypeOf[*internal.ConfigureNamedOptions[T]](), func(s core.IServiceProvider) any {
		return internal.NewConfigureNamedOptions(name, action)
	})
}
