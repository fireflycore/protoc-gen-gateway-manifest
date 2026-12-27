# protoc-gen-gateway-manifest

从 `v0.1.0` 开始，插件使用 v2 能力协议。二进制名沿用原名，产物改为 `capability.json` 和 `capability.sha256`。依赖旧版 `gateway.manifest.json` 的工程须按部署范围一起迁移。

```bash
go install github.com/fireflycore/protoc-gen-gateway-manifest/cmd/protoc-gen-gateway-manifest@v0.1.0
```

## 本机构建

使用 Go 1.27.3 和 `github.com/fireflycore/go-control-contract v0.0.1`。

```bash
go test -race ./...
go build -o protoc-gen-gateway-manifest ./cmd/protoc-gen-gateway-manifest
```

将本次构建的插件加入构建进程的 PATH。使用 CLI 的 release.lock 核对生成器版本。每次聚合生成一对文件。以下为 Buf v2 本地插件配置。

```yaml
version: v2
plugins:
  - local: protoc-gen-gateway-manifest
    out: dep/protobuf/gen
    strategy: all
    opt:
      - include_package=shop.v1
```

## 输入与产物

- 插件从 Proto 生成 gRPC 构建能力，拒绝 `app_id`、`service_name`、`protocol`、`dns`、`logical_port` 参数。服务身份由发布工具读取目标环境配置后绑定。
- 默认读取本次请求的 `file_to_generate`。可用 `include_package`、`include_package_prefix`、`include_service` 限定范围，任一匹配即可。使用 `strategy: all` 聚合同一输入。独立依赖调用未命中时不写文件。每次使用干净输出目录，检查两份文件都已生成，避免复用旧产物。
- 保留全部选中方法的 FullMethod。只有 protobuf 的 `option idempotency_level = IDEMPOTENT;` 或 `NO_SIDE_EFFECTS` 才声明幂等。默认值为 false。幂等声明不启用重试。
- `google.api.http` 主映射和一层 `additional_bindings` 展开为 HTTP 方法、路径和精确目标。当前契约仅接受简单静态段和单段 `{id}` 参数。嵌套绑定、重复方法、重复入口、只改参数名的同形入口均报错。请求体、响应体和转码仍需由入口配套的 descriptor 校验。映射本身不授予权限。
- 无业务方法时需另加 `endpoint_only=true`。存在方法时同时指定该标记会失败。纯端点也要交付同样的两份文件。
- JSON 使用公共契约的紧凑排序编码，没有尾部换行。独立摘要文件为小写十六进制 SHA-256 加换行。该摘要用于复核构建文件。SDK 登记使用发布清单中绑定身份后的 `capability_digest`，由受控部署独立提供。

服务构建不发布 namespace descriptor，也不写 Consul。固定的[订单](internal/generator/testdata/orders.json)与[纯端点](internal/generator/testdata/authz.json)样本用于核对 SDK 和发布工具。
