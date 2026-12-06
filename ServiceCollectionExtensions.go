// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package options

import "time"
import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/options/internal"
)

// Configure an instance of the T and bind to IOptions[T] and the IOptionsMonitor[T],
// and register them to the DI contracts collection.
func Configure[T any](action func(T), services ginject.IServiceCollection) {
	ConfigureNamed[T](core.TypeOf[T]().FullName(), action, services)
}

// ConfigureNamed configure the T
func ConfigureNamed[T any](name string, action func(T), services ginject.IServiceCollection) {
	services.TryAddByFactory(core.TypeOf[*IO.FileWatcher](), func(provider core.IServiceProvider) any {
		watcher := core.New[*IO.FileWatcher]()
		watcher.Start(time.Second * 5)
		return watcher
	}, ginject.Singleton)

	services.TryAdd(core.TypeOf[internal.IMonitorCache[T]](), core.TypeOf[*internal.MonitorCache[T]](), ginject.Singleton)
	services.TryAdd(core.TypeOf[internal.IFactory[T]](), core.TypeOf[*internal.Factory[T]](), ginject.Singleton)
	services.ReplaceByFactory(core.TypeOf[IOptions[T]](), func(s core.IServiceProvider) any {
		return core.New[*internal.ConfigureNamedOptions[T]](action)
	}, ginject.Singleton)
	services.AddTransientByFactory(core.TypeOf[*internal.ConfigureNamedOptions[T]](), func(s core.IServiceProvider) any {
		return core.New[*internal.ConfigureNamedOptions[T]](name, action)
	})
	services.TryAdd(core.TypeOf[IOptionsMonitor[T]](), core.TypeOf[*internal.Options[T]](), ginject.Singleton)
	//services.ReplaceByFactory(core.TypeOf[IOptionsMonitor[T]](), func(s core.IServiceProvider) any {
	//	//factory := s.GetRequiredService(core.TypeOf[internal.IFactory[T]]()).(internal.IFactory[T])
	//	//factory.Set(name, action)
	//	//factory.Set(core.TypeOf[T]().FullName(), action)
	//	token := core.New[*internal.ChangeTokenSource[T]](name)
	//	//cache := s.GetService(core.TypeOf[internal.IMonitorCache[T]]())
	//	watcher := s.GetService(core.TypeOf[*IO.FileWatcher]())
	//	return core.New[*internal.Options[T]](factory, token, cache, watcher)
	//}, ginject.Singleton)

	// TODO: implement next version
	//services.ReplaceByFactory(core.TypeOf[IOptionsSnapshot[T]](), func(s core.IServiceProvider) any {
	//	return core.New[*internal.ConfigureNamedOptions[T]](name, action, s)
	//} , ginject.Scope)

}
