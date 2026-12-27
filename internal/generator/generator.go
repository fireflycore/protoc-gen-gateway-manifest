package generator

import (
	"github.com/fireflycore/go-control-contract/routing"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/descriptorpb"
)

// DefaultOutFile 指定聚合能力文件的默认名称。
const DefaultOutFile = "capability.json"

// Generate 聚合选中的协议文件并输出确定性能力制品。
func Generate(plugin *protogen.Plugin) error {
	options, err := ParseOptions(plugin.Request.GetParameter())
	if err != nil {
		return err
	}
	// Buf 可能单独为无关的依赖文件调用插件。
	files := generatedFiles(plugin)
	if options.hasInclude() && !options.matchesInvocation(files) {
		return nil
	}
	raw, err := build(files, options)
	if err != nil {
		return err
	}
	// P 会追加换行，规范 JSON 不允许尾随空白。
	if _, err = plugin.NewGeneratedFile(DefaultOutFile, "").Write(raw); err != nil {
		return err
	}
	plugin.NewGeneratedFile("capability.sha256", "").P(routing.Digest(raw))
	return nil
}

// generatedFiles 筛选本次插件调用实际需要生成的文件。
func generatedFiles(plugin *protogen.Plugin) []*protogen.File {
	var files []*protogen.File
	for _, file := range plugin.Files {
		if file.Generate {
			files = append(files, file)
		}
	}
	return files
}

// build 按过滤条件构造方法及 HTTP 映射清单。
func build(files []*protogen.File, options Options) ([]byte, error) {
	c := routing.BuildCapability{
		Version:      routing.Version,
		Protocol:     "grpc",
		EndpointOnly: options.EndpointOnly,
		Methods:      []routing.Method{},
		HTTPRoutes:   []routing.HTTPRoute{},
	}
	for _, file := range files {
		for _, service := range file.Services {
			name := string(service.Desc.FullName())
			if !options.allowsService(string(file.Desc.Package()), name) {
				continue
			}
			for _, method := range service.Methods {
				full := "/" + name + "/" + string(method.Desc.Name())
				opts, _ := method.Desc.Options().(*descriptorpb.MethodOptions)
				level := opts.GetIdempotencyLevel()
				c.Methods = append(c.Methods, routing.Method{
					FullMethod: full,
					Idempotent: level == descriptorpb.MethodOptions_IDEMPOTENT || level == descriptorpb.MethodOptions_NO_SIDE_EFFECTS,
				})
				rules, err := httpRulesForMethod(name, method)
				if err != nil {
					return nil, err
				}
				for _, rule := range rules {
					c.HTTPRoutes = append(c.HTTPRoutes, routing.HTTPRoute{
						Verb:       rule.Method,
						Path:       rule.Path,
						FullMethod: full,
					})
				}
			}
		}
	}
	return c.Marshal()
}
