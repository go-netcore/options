# GO-NETCORE 强类型选项

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/options.svg)](https://pkg.go.dev/github.com/go-netcore/options)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/options.svg?style=flat-square)](https://github.com/go-netcore/options/tags)

<div align="left">

中文 | [English](README_EN.md)

</div>

`options` 为 GO-NETCORE 提供强类型配置值及其依赖注入集成。配置动作在服务注册阶段保存，在首次读取时按注册顺序执行；每个名称拥有独立缓存，并发首次读取只创建一次。

模块实现 `IOptions[T]`、`IOptionsMonitor[T]`、`IOptionsSnapshot[T]`、命名选项、变更 token 通知、回调订阅和错误隔离。它不读取配置文件、不把选项名称解释为文件路径，也不负责配置验证、深拷贝或外部配置源的具体实现。

## 使用要求

- Go 1.21 或更高版本。
- `github.com/go-netcore/core v1.0.8` 或兼容版本。
- `github.com/go-netcore/ginject v1.0.7` 或兼容版本。

## 安装

```bash
go get github.com/go-netcore/options@latest
```

## 快速开始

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

	provider := services.BuildServiceProvider()
	current := ginject.GetRequiredService[options.IOptions[*AppOptions]](provider)
	monitor := ginject.GetRequiredService[options.IOptionsMonitor[*AppOptions]](provider)

	fmt.Printf("%s:%d\n", current.Value().Host, monitor.CurrentValue().Port)
}
```

输出：

```text
127.0.0.1:8081
```

两个配置动作在首次读取前都没有执行；首次读取默认名称时按注册顺序应用，之后 `IOptions[T]` 与 `IOptionsMonitor[T]` 共享同一缓存值。

## 主要能力

- `Configure` 注册默认名称的配置动作，默认名称为空字符串。
- `ConfigureNamed` 为指定名称注册独立的配置值。
- 同一名称的多个动作按注册顺序组合，并在首次读取时执行一次。
- `IOptions[T].Value` 和 `IOptionsMonitor[T].CurrentValue` 读取默认值。
- `IOptionsMonitor[T].Get(name)` 读取命名值；未知名称返回该类型的零值。
- `IOptionsSnapshot[T]` 注册为 Scoped 服务；同一作用域内按名称缓存，新作用域重新创建，不订阅变更 token。
- `OnChange` 注册变更回调并返回 `IOptionsChangeSubscription`，`Dispose` 可幂等移除。
- `LastError` 返回最近一次运行期选项错误。
- `IOptionsChangeErrorHandler` 可接收运行期回调 panic、token 读取/注册失败和值创建失败；启动期非法变更源直接 panic。
- token 注册失败会按退避策略有限重试；仍无法恢复时记录终态错误并停用该变更源。
- 服务提供器释放时自动释放监控器、清空缓存并停止后续通知。

## 配置与生命周期

配置动作不会在 `Configure` 或 `ConfigureNamed` 调用时执行。DI 容器构建后，首次调用 `Value`、`CurrentValue` 或 `Get` 才创建对应名称的值。值和动作顺序在创建后固定，后续注册不会修改已有缓存。

未知名称不会报错，而是返回 `T` 的零值。对于指针选项类型，框架会分配非 nil 的零值对象。调用方应以只读方式使用缓存值；如需修改配置，应通过重新配置和变更通知替换缓存，而不是并发修改共享对象。

`IOptionsSnapshot[T]` 必须从 DI 作用域解析。同一作用域内某个名称首次被 `Value` 或 `Get` 读取后，该值会保持到作用域结束；配置变化不会修改已有快照。新的作用域会重新执行配置动作并创建新值。根 Provider 不能直接解析作用域快照服务，快照也不会触发变更回调。

服务提供器释放后，监控器会清空缓存和回调。释放后新发起的 `CurrentValue`、`Value` 或 `Get` 会 panic；释放前已经开始的读取可以完成，但不会在释放后保留缓存项。释放后的 `OnChange` 返回空订阅。

## 变更通知

配置源实现 `IOptionsChangeTokenSource[T]` 并注册到服务集合。token 触发后，对应名称的缓存失效；若存在监听器，监控器会重新创建值并依次通知回调。

变更源轮换 token 时，必须先通知此前返回的 token。监控器随后读取 `ChangeToken()` 并订阅新 token；旧 token 的迟到回调会因代际不匹配被忽略。新 token 注册失败时，当前变更仍会通知，监控器会读取变更源的最新 token 进行有限重试；达到上限后停用该变更源并写入 `LastError`。

同一监控器的通知串行执行。单个回调 panic 会被隔离并写入 `LastError`，不会阻断后续回调；可选 `IOptionsChangeErrorHandler` 也会收到错误。回调不得同步重入同一监控器，也不得在回调内释放该监控器。

回调在变更源的通知 goroutine 上同步执行；慢回调会阻塞该变更源、其他通知和 `Dispose`，因此回调必须快速、非阻塞。监控器构造期内，source 为 nil 或其 `Name()`/初始 `ChangeToken()` 无效会直接 panic，不会交给运行期错误处理器。

## 并发与可变性

- 多个 goroutine 可并发读取同一或不同名称，包括同一作用域内的快照；缓存命中使用读锁，首次创建由缓存锁保证 exactly-once。
- 变更通知不会取消已经开始的读取：已取得旧缓存项的 `Get` 可以返回旧值，失效完成后新发起的读取会创建新值。
- `OnChange`、订阅释放、token 轮换和释放操作均有同步保护。
- 选项值本身不会深拷贝；切片、map、指针字段等共享内容由调用方负责只读约束。
- 配置动作应修改指针选项或引用类型；普通值接收器无法修改原值。

## 当前限制

- 未实现 `PostConfigure`、配置验证和 `ValidateOnStart`。
- 不提供 JSON、环境变量或远程配置绑定，也不内置文件监视。
- `core.IChangeToken` 没有反注册接口；释放监控器后残留 token 回调会成为带代际保护的 no-op，但无法从 token 内物理删除。注册失败达到重试上限后，需要重建 provider 才能恢复该变更源。
- 未知名称会被缓存为零值，不会返回“未配置”错误。
- 公开的监控器只有接口，具体错误和释放能力由 `LastError`、`IOptionsChangeErrorHandler` 及容器释放路径提供。

## 文档

- [API 参考](https://pkg.go.dev/github.com/go-netcore/options)
- [指南](https://doc.go-netcore.net/cn/options)
- [源码仓库](https://github.com/go-netcore/options)

## 许可证

本项目使用 [Apache License 2.0](LICENSE)。
