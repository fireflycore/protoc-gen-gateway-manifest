package generator

import (
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/fireflycore/go-control-contract/descriptor"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// TestParseOptionsContinuedFilters 验证逗号续写的值只追加到最近的筛选条件。
func TestParseOptionsContinuedFilters(t *testing.T) {
	options, err := ParseOptions("include_package=acme.app, acme.auth,include_service=acme.S1,acme.S2")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(options.IncludePackages, []string{"acme.app", "acme.auth"}) {
		t.Fatalf("include_package = %v", options.IncludePackages)
	}
	if !slices.Equal(options.IncludeServices, []string{"acme.S1", "acme.S2"}) {
		t.Fatalf("include_service = %v", options.IncludeServices)
	}
	if _, err := ParseOptions("include_package=acme.app,endpoint_only=true,acme.auth"); err == nil {
		t.Fatal("endpoint_only 后不能续写筛选值")
	}
}

func TestParseOptionsRejectsRemovedCompatibilityKeys(t *testing.T) {
	// 这些旧参数不再属于现行契约，必须直接报错。
	for _, parameter := range []string{
		"out_file=custom.manifest.json",
		"module=buf.build/lhdht/grpc",
		"module_ref=main",
		"descriptor_sha256=abc",
		"generated_at=2026-05-23T00:00:00Z",
		"paths=other",
		"exclude_package=acme.user.v1",
		"exclude_package_prefix=acme.user.",
		"exclude_service=acme.user.v1.UserService",
		"require_include=true",
		"include_unannotated_methods=true",
		"fail_on_duplicate_route=true",
		"emit_yaml=true",
		"app_id=orders-app",
		"service_name=orders",
		"protocol=grpc",
		"dns=orders.demo.svc.cluster.local",
		"logical_port=9090",
	} {
		// ParseOptions 应明确拒绝这些已移除参数。
		if _, err := ParseOptions(parameter); err == nil {
			t.Fatalf("ParseOptions(%q) unexpectedly succeeded", parameter)
		}
	}
}

// TestParseOptionsRejectsUnknownOption 确认未知参数直接报错。
func TestParseOptionsRejectsUnknownOption(t *testing.T) {
	// 任何不在白名单内的参数都应失败，避免配置歧义。
	if _, err := ParseOptions("not_a_real_option=true"); err == nil {
		t.Fatalf("ParseOptions unexpectedly accepted unknown option")
	}
}

func testPlugin(t *testing.T, parameter string, files ...*descriptorpb.FileDescriptorProto) *protogen.Plugin {
	// 标记为测试 helper。
	t.Helper()
	// 构造 protoc 插件请求，FileToGenerate 后续按传入 files 填充。
	request := &pluginpb.CodeGeneratorRequest{
		// Parameter 模拟 buf/protoc 传入的插件参数。
		Parameter: proto.String(parameter),
		// FileToGenerate 预分配容量，减少 append 扩容。
		FileToGenerate: make([]string, 0, len(files)),
		// ProtoFile 包含本次测试的所有文件描述符。
		ProtoFile: files,
	}
	// 将每个传入 proto 文件都标记为待生成文件。
	for _, file := range files {
		request.FileToGenerate = append(request.FileToGenerate, file.GetName())
	}
	// 使用 protogen 官方入口把 CodeGeneratorRequest 转为 Plugin。
	plugin, err := protogen.Options{}.New(request)
	// descriptor fixture 如果不合法，测试应立即失败。
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	// 返回可传给 Build/Generate 的插件对象。
	return plugin
}

// appTypeFile 构造带主 HTTP rule、additional binding 和 gRPC-only method 的 app 测试文件。
func appTypeFile() *descriptorpb.FileDescriptorProto {
	// 返回 acme.app.type.v1 的 FileDescriptorProto。
	return protoFile("acme/app/type/v1/type.proto", "acme.app.type.v1",
		// AppTypeService 覆盖普通 HTTP 映射、additional binding 和未标注方法。
		service("AppTypeService",
			// CreateType 通过 POST 暴露，同时额外提供一个 GET preview binding。
			method("CreateType", httpPost("/v1/app/type", "*", httpGet("/v1/app/type/create-preview"))),
			// GetTypeInfo 通过 GET 暴露。
			method("GetTypeInfo", httpGet("/v1/app/type")),
			// InternalOnly 没有 google.api.http，因此只能作为 gRPC-only 方法。
			method("InternalOnly", nil),
		),
	)
}

// appCategoryFile 构造第二个 app package，验证 strategy=all 下的跨 package 合并。
func appCategoryFile() *descriptorpb.FileDescriptorProto {
	// 返回 acme.app.category.v1 的 FileDescriptorProto。
	return protoFile("acme/app/category/v1/category.proto", "acme.app.category.v1",
		// AppCategoryService 用于验证第二个 package 能进入同一个 manifest。
		service("AppCategoryService",
			// ListCategories 通过 GET 暴露一条独立 HTTP route。
			method("ListCategories", httpGet("/v1/app/categories")),
		),
	)
}

// authFile 构造 auth 业务服务测试文件。
func authFile() *descriptorpb.FileDescriptorProto {
	// 返回 acme.auth.v1 的 FileDescriptorProto。
	return protoFile("acme/auth/v1/auth.proto", "acme.auth.v1",
		// AuthService 模拟 auth 服务自身。
		service("AuthService",
			// Login 通过 HTTP POST 暴露。
			method("Login", httpPost("/v1/auth/login", "*")),
			// ValidateToken 没有 HTTP annotation，默认不开放 HTTP 访问。
			method("ValidateToken", nil),
		),
	)
}

// userFile 构造 auth 依赖的 user 服务测试文件。
func userFile() *descriptorpb.FileDescriptorProto {
	// 返回 acme.user.v1 的 FileDescriptorProto。
	return protoFile("acme/user/v1/user.proto", "acme.user.v1",
		// UserService 用于验证依赖服务不会泄露到 auth manifest。
		service("UserService", method("GetUser", httpGet("/v1/user"))),
	)
}

// configFile 构造 auth 依赖的 config 服务测试文件。
func configFile() *descriptorpb.FileDescriptorProto {
	// 返回 acme.config.v1 的 FileDescriptorProto。
	return protoFile("acme/config/v1/config.proto", "acme.config.v1",
		// ConfigService 用于验证依赖服务过滤。
		service("ConfigService", method("GetConfig", httpGet("/v1/config"))),
	)
}

// secureFile 构造 auth 依赖的 secure 服务测试文件。
func secureFile() *descriptorpb.FileDescriptorProto {
	// 返回 acme.secure.code.verify.email.v1 的 FileDescriptorProto。
	return protoFile("acme/secure/code/verify/email/v1/email.proto", "acme.secure.code.verify.email.v1",
		// EmailVerifyService 用于验证 include 不会误收依赖 secure 服务。
		service("EmailVerifyService", method("SendCode", httpPost("/v1/secure/code/verify/email", "*"))),
	)
}

// protoFile 构造最小可用 FileDescriptorProto。
func protoFile(name, pkg string, services ...*descriptorpb.ServiceDescriptorProto) *descriptorpb.FileDescriptorProto {
	// 测试 fixture 让每个 package 自带 Request/Response，避免不同文件之间产生无关依赖。
	for _, service := range services {
		// 给 service 内每个 method 绑定当前 package 下的 Request/Response。
		for _, method := range service.Method {
			// InputType 必须使用完整 proto type 名称。
			method.InputType = proto.String("." + pkg + ".Request")
			// OutputType 必须使用完整 proto type 名称。
			method.OutputType = proto.String("." + pkg + ".Response")
		}
	}
	// 返回包含消息和服务定义的文件描述符。
	return &descriptorpb.FileDescriptorProto{
		// Syntax 固定为 proto3。
		Syntax: proto.String("proto3"),
		// Name 是 proto 文件路径。
		Name: proto.String(name),
		// Package 是 proto package。
		Package: proto.String(pkg),
		// Options 至少提供 go_package，满足 protogen 构造要求。
		Options: &descriptorpb.FileOptions{
			// GoPackage 使用测试专用路径，按 package 拼接避免冲突。
			GoPackage: proto.String("github.com/fireflycore/protoc-gen-gateway-manifest/internal/generator/testdata/" + strings.ReplaceAll(pkg, ".", "")),
		},
		// MessageType 提供 method 输入输出依赖的 Request/Response。
		MessageType: []*descriptorpb.DescriptorProto{
			// Request 是所有测试 method 的输入消息。
			{Name: proto.String("Request")},
			// Response 是所有测试 method 的输出消息。
			{Name: proto.String("Response")},
		},
		// Service 写入调用方传入的测试服务。
		Service: services,
	}
}

// service 构造 ServiceDescriptorProto。
func service(name string, methods ...*descriptorpb.MethodDescriptorProto) *descriptorpb.ServiceDescriptorProto {
	// 返回包含名称和 method 列表的 service descriptor。
	return &descriptorpb.ServiceDescriptorProto{
		// Name 是 service 短名称。
		Name: proto.String(name),
		// Method 是该 service 下的 method 列表。
		Method: methods,
	}
}

// method 构造 MethodDescriptorProto，并按需设置 google.api.http。
func method(name string, httpRule *annotations.HttpRule) *descriptorpb.MethodDescriptorProto {
	// MethodOptions 用于承载 google.api.http 扩展。
	options := &descriptorpb.MethodOptions{}
	// 有 httpRule 时才设置扩展；nil 表示 gRPC-only method。
	if httpRule != nil {
		// 测试直接设置扩展，避免依赖外部 protoc/buf 或真实 proto 文件。
		proto.SetExtension(options, annotations.E_Http, httpRule)
	}
	// 返回 method descriptor。
	return &descriptorpb.MethodDescriptorProto{
		// Name 是 method 短名称。
		Name: proto.String(name),
		// InputType 先给默认值，protoFile 会覆盖为当前 package 下的 Request。
		InputType: proto.String(".acme.app.type.v1.Request"),
		// OutputType 先给默认值，protoFile 会覆盖为当前 package 下的 Response。
		OutputType: proto.String(".acme.app.type.v1.Response"),
		// Options 携带可能存在的 google.api.http 扩展。
		Options: options,
	}
}

// httpGet 构造 GET google.api.http 规则。
func httpGet(path string, additional ...*annotations.HttpRule) *annotations.HttpRule {
	// 返回 annotations.HttpRule，additional_bindings 原样透传。
	return &annotations.HttpRule{
		// Pattern 设置为 get oneof。
		Pattern: &annotations.HttpRule_Get{
			Get: path,
		},
		// AdditionalBindings 用于测试一对多 HTTP 映射。
		AdditionalBindings: additional,
	}
}

// httpPost 构造 POST google.api.http 规则。
func httpPost(path, body string, additional ...*annotations.HttpRule) *annotations.HttpRule {
	// 返回 annotations.HttpRule，body 和 additional_bindings 原样透传。
	return &annotations.HttpRule{
		// Pattern 设置为 post oneof。
		Pattern: &annotations.HttpRule_Post{
			Post: path,
		},
		// Body 设置请求体映射规则。
		Body: body,
		// AdditionalBindings 用于测试一对多 HTTP 映射。
		AdditionalBindings: additional,
	}
}

func generate(t *testing.T, opts string, files ...*descriptorpb.FileDescriptorProto) map[string]string {
	t.Helper()
	p := testPlugin(t, opts, files...)
	if err := Generate(p); err != nil {
		t.Fatal(err)
	}
	r := p.Response()
	if r.GetError() != "" {
		t.Fatal(r.GetError())
	}
	out := map[string]string{}
	for _, f := range r.File {
		if !strings.HasSuffix(f.GetName(), ".gateway.manifest.pb.go") {
			t.Fatal(f.GetName())
		}
		if _, err := parser.ParseFile(token.NewFileSet(), f.GetName(), f.GetContent(), 0); err != nil {
			t.Fatal(err)
		}
		out[f.GetName()] = f.GetContent()
	}
	return out
}

func TestCompiledMethods(t *testing.T) {
	files := []*descriptorpb.FileDescriptorProto{appTypeFile(), appCategoryFile(), authFile(), userFile(), configFile(), secureFile()}
	files[0].Service[0].Method[2].ServerStreaming = proto.Bool(true)
	idx, err := descriptor.Parse(&descriptorpb.FileDescriptorSet{File: files})
	if err != nil {
		t.Fatal(err)
	}
	opts := "paths=source_relative,include_package_prefix=acme.app."
	got := generate(t, opts, files...)
	name := "acme/app/type/v1/type.gateway.manifest.pb.go"
	code := got[name]
	if len(got) != 2 || code == "" || code != generate(t, opts, files[0])[name] {
		t.Fatal(got)
	}
	for _, want := range []string{"/v1/app/type/create-preview", "/v1/app/type", "ServerStream: true", idx["/acme.app.type.v1.AppTypeService/InternalOnly"].Signature} {
		if !strings.Contains(code, want) {
			t.Fatalf("missing %s in %s", want, code)
		}
	}
	if strings.Count(code, "manifest.Register(") != 3 || strings.Count(code, "Verb:") != 3 {
		t.Fatal(code)
	}
	for _, filter := range []string{"include_service=acme.auth.v1.AuthService", "include_package=acme.auth.v1"} {
		if len(generate(t, filter, files...)) != 1 || len(generate(t, filter, userFile())) != 0 {
			t.Fatal(filter)
		}
	}
	if len(generate(t, "include_package=demo", protoFile("data.proto", "demo", service("Empty")))) != 0 {
		t.Fatal("message-only file generated code")
	}
}

func TestRejectInvalidInput(t *testing.T) {
	for _, bad := range []string{
		"endpoint_only=yes",
		"endpoint_only=true,endpoint_only=true",
		"include_package=",
		"include_service=foo,protocol=grpc",
	} {
		if _, err := ParseOptions(bad); err == nil {
			t.Fatal(bad)
		}
	}
	for _, file := range []*descriptorpb.FileDescriptorProto{
		protoFile("a.proto", "demo", service("S", method("M", httpGet("/x/{id}", httpGet("/x/{other}"))))),
		protoFile("a.proto", "demo", service("S", method("M", httpGet("/x", httpGet("/y", httpGet("/z")))))),
		protoFile("a.proto", "demo", service("S", method("M", httpGet(" /x")))),
	} {
		if err := Generate(testPlugin(t, "include_package=demo", file)); err == nil {
			t.Fatal(file)
		}
	}
	if err := Generate(testPlugin(t, "paths=source_relative", appTypeFile())); err == nil {
		t.Fatal("generation without an explicit service scope succeeded")
	}
}

func TestAppExcludesPermissionClient(t *testing.T) {
	files := []*descriptorpb.FileDescriptorProto{
		appTypeFile(),
		protoFile("acme/permission/authorization/v1/api.proto", "acme.permission.authorization.v1", service("Permission", method("Check", nil))),
		protoFile("acme/app/user/permission/v1/api.proto", "acme.app.user.permission.v1", service("AppPermission", method("Get", nil))),
		protoFile("acme/application/v1/api.proto", "acme.application.v1", service("Other", method("Get", nil))),
	}
	for _, prefix := range []string{"acme.app", "acme.app."} {
		got := generate(t, "paths=source_relative,include_package_prefix="+prefix, files...)
		if len(got) != 2 || got["acme/app/user/permission/v1/api.gateway.manifest.pb.go"] == "" || got["acme/app/type/v1/type.gateway.manifest.pb.go"] == "" {
			t.Fatal(got)
		}
	}
}

// 依赖包的消息需要参与签名计算，依赖包的服务不能进入 App 清单。
func TestAppUsesPermissionMessageWithoutClaimingRPC(t *testing.T) {
	permission := protoFile("permission.proto", "acme.permission.v1",
		service("PermissionService", method("Check", httpGet("/v1/permission/check"))))
	app := protoFile("app.proto", "acme.app.v1",
		service("AppService", method("Authorize", httpPost("/v1/app/authorize", "*"))))
	app.Dependency = []string{permission.GetName()}
	app.Service[0].Method[0].InputType = proto.String(".acme.permission.v1.Request")

	files := []*descriptorpb.FileDescriptorProto{permission, app}
	idx, err := descriptor.Parse(&descriptorpb.FileDescriptorSet{File: files})
	if err != nil {
		t.Fatal(err)
	}
	got := generate(t, "paths=source_relative,include_package_prefix=acme.app.", files...)
	code := got["app.gateway.manifest.pb.go"]
	const path = "/acme.app.v1.AppService/Authorize"
	if len(got) != 1 || !strings.Contains(code, path) || !strings.Contains(code, idx[path].Signature) ||
		strings.Contains(code, "PermissionService") || strings.Contains(code, "/v1/permission/check") {
		t.Fatal(got)
	}
}

func TestIncludeServiceWithinSharedFile(t *testing.T) {
	file := protoFile("shared.proto", "acme.shared.v1",
		service("AppService", method("Get", nil)),
		service("PermissionService", method("Check", nil)))
	got := generate(t, "paths=source_relative,include_service=acme.shared.v1.AppService", file)
	code := got["shared.gateway.manifest.pb.go"]
	if !strings.Contains(code, "/acme.shared.v1.AppService/Get") || strings.Contains(code, "PermissionService") {
		t.Fatal(got)
	}
}
