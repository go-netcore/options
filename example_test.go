package options

import (
	"fmt"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
)

func ExampleConfigure() {
	type SomeOptions struct {
		Name string
		Age  int
	}

	services := core.New[*ginject.ServiceCollection]()

	Configure(func(t *SomeOptions) {
		t.Name = "John"
		t.Age = 25
	}, services)

	var provider core.IServiceProvider = services.BuildServiceProvider(nil)

	options, ok := ginject.GetService[IOptions[*SomeOptions]](provider)

	if ok {
		value := options.Value()
		fmt.Printf("%s is %d years old\n", value.Name, value.Age)
	}
	// Output:
	// John is 25 years old
}
