// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

// Package options provides the core interface and implementation
// of configuration dynamic update and dependency injection.
//
// The package Provides a configuration mode for injecting configuration
// data into various parts of the application, realizes dynamic update
// and dependency injection of configuration by encapsulating configuration
// data as strongly typed objects.
//
// # How to use
//
// The method Configure[func(T), ginject.IServiceCollection] used to register
// options to DI container.
//
//		// simulate an instance of DI contracts
//		var services ginject.IServiceCollection
//
//		// register some options
//		Configure(func(options *SomeOptions) {
//		    options.xxx = xxx
//		    // ...do something
//		}, services)
//
//		// simulate an instance of DI container
//		var provider core.IServiceProvider
//
//		// get options
//		var obj any = provider.GetService(core.TypeOf[IOptions[*SomeOptions]]())
//		var options IOptions[*SomeOptions] = obj.(IOptions[*SomeOptions])
//
//		// or
//		var options IOptions[*SomeOptions] = ginject.GetService[IOptions[*SomeOptions]]()
//
// # Reload on change
//
//
//
// # Core Object
//
// IOptions,
// IOptionsMonitor
package options
// @ Create by 18lii 2023-2-4