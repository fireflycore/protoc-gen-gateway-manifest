# protoc-gen-gateway-manifest

在业务仓执行 `buf generate` 时，为本服务的 RPC 生成同包 Go 源码。部署只需要服务二进制。无需分发 JSON、摘要文件或在启动时读取协议。

## 按服务选择协议

App 需要调用 Permission 和 Auth，仍将它们列入 Buf 的 `inputs.types`，让 Go 插件生成客户端。仅给本插件设置业务包范围。

```yaml
plugins:
  - local: protoc-gen-gateway-manifest
    out: dep/protobuf/gen
    opt: paths=source_relative,include_package_prefix=acme.app.
  - remote: buf.build/grpc/go
    out: dep/protobuf/gen
    opt: paths=source_relative
  - remote: buf.build/protocolbuffers/go
    out: dep/protobuf/gen
    opt: paths=source_relative
```

将安装目录加入 PATH，确认构建机使用同一版本。

```bash
go install github.com/fireflycore/protoc-gen-gateway-manifest/cmd/protoc-gen-gateway-manifest@v0.1.1
```

插件使用与 Go 绑定一致的 go_package 或 Buf managed 配置。至少指定一个筛选条件，多项取并集。

| 参数 | 作用 |
| --- | --- |
| `include_package_prefix=acme.app.` | 按包段匹配 App 及其子包，保留 `acme.app.user.permission.v1`，排除 `acme.permission.*`、`acme.application.*` |
| `include_package=acme.app.v1` | 只选指定包 |
| `include_service=acme.app.v1.AppService` | 多个服务共用同一包时精确选取服务 |

每份含命中 RPC 的源文件生成一份 `*.gateway.manifest.pb.go`。未命中的文件、纯消息文件和空服务不产生清单。每个方法保存 FullMethod、协议签名、流方向、HTTP 主映射和 `additional_bindings`。无 HTTP 注解时只生成 RPC。生成结果仅依赖协议，无 AppId、地址、域名或权限。

## 登记和更新

生成代码在包初始化时把静态声明加入 `go-control-contract/manifest`。SDK 在 gRPC 注册完成后，按 `GetServiceInfo()` 选择实际方法，和进程的服务身份一起登记。标准健康检查跳过。声明缺失或流方向不一致时启动报错，请检查包筛选并重新生成。

首次开发、业务协议或生成配置变化后执行 `make generate`。日常 `make run` 直接运行已有 Go 代码。配套版本的 SDK 和公共契约需支持静态登记。旧插件生成的 capability 文件无法替代这些 Go 文件。

## 验证

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```
