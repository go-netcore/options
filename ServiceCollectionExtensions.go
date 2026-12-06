// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package options

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/options/internal"
)

// Configure an instance of the T and bind to IOptions[T] and the IOptionsMonitor[T],
// and register them to the DI contracts collection.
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
		return newOptionsMonitor[T](provider)
	}, ginject.Singleton)
	services.TryAddByFactory(core.TypeOf[IOptions[T]](), func(provider core.IServiceProvider) any {
		return ginject.GetRequiredService[IOptionsMonitor[T]](provider)
	}, ginject.Singleton)
	services.AddTransientByFactory(core.TypeOf[*internal.ConfigureNamedOptions[T]](), func(s core.IServiceProvider) any {
		return internal.NewConfigureNamedOptions(name, action)
	})

	// TODO: implement next version
	//services.ReplaceByFactory(core.TypeOf[IOptionsSnapshot[T]](), func(s core.IServiceProvider) any {
	//	return core.New[*internal.ConfigureNamedOptions[T]](name, action, s)
	//} , ginject.Scope)

}
