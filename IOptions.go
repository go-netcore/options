package options

import "github.com/go-netcore/core"

type IOptions[T any] interface {
	Value() T
}

type IOptionsMonitor[T any] interface {
	CurrentValue() T
	Get(string) T
	OnChange(core.A2[T, string])
}

// TODO: implement next version
//type IOptionsSnapshot[T any] interface {
//	Value() T
//	Get(string) T
//}

