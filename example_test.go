package options

import (
	"fmt"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
)

func ExampleConfigure() {
	type SomeOptions struct {
		Name	string
		Age		int
	}

	var services *ginject.ServiceCollection = &ginject.ServiceCollection{}
	services.Ctor()

	Configure(func(t *SomeOptions) {
		t.Name = "John"
		t.Age = 25
	}, services)

	var provider core.IServiceProvider = services.BuildServiceProvider(nil)

	options, ok := ginject.GetService[IOptions[*SomeOptions]](provider)

	if ok {
		// output: "John is 25 years old"
		fmt.Printf(" %s is %d years old", options.Value().Name, options.Value().Age)
	}
}
