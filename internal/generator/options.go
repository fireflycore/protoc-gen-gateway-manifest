package generator

import (
	"fmt"
	"strings"
)

// Options 描述本次生成的端点模式和筛选范围。
type Options struct {
	// 生成只提供端点的能力，不输出业务方法。
	EndpointOnly bool
	// 精确匹配的 Protobuf 包名。
	IncludePackages []string
	// 按前缀匹配的 Protobuf 包名范围。
	IncludePackagePrefixes []string
	// 精确匹配的服务全名，包含包名。
	IncludeServices []string
}

// ParseOptions 只接受业务筛选条件与纯端点声明。
func ParseOptions(parameter string) (Options, error) {
	var o Options
	if parameter == "" {
		return o, nil
	}
	lists := map[string]*[]string{
		"include_package":        &o.IncludePackages,
		"include_package_prefix": &o.IncludePackagePrefixes,
		"include_service":        &o.IncludeServices,
	}
	var last string
	endpointSet := false
	for _, token := range strings.Split(parameter, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(token), "=")
		if !ok {
			if last == "" {
				return Options{}, fmt.Errorf("expected key=value, got %q", token)
			}
			// 逗号后的独立值沿用上一项的筛选条件。
			value = key
			key = last
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if value == "" {
			return Options{}, fmt.Errorf("empty option %s", key)
		}
		if list := lists[key]; list != nil {
			for _, item := range strings.Split(strings.ReplaceAll(value, ";", "|"), "|") {
				item = strings.TrimSpace(item)
				if item == "" {
					return Options{}, fmt.Errorf("empty %s filter", key)
				}
				*list = append(*list, item)
			}
			last = key
			continue
		}
		last = ""
		if key != "endpoint_only" {
			return Options{}, fmt.Errorf("unknown option %q", key)
		}
		if endpointSet || (value != "true" && value != "false") {
			return Options{}, fmt.Errorf("invalid or duplicate endpoint_only option")
		}
		endpointSet = true
		o.EndpointOnly = value == "true"
	}
	return o, nil
}

// hasInclude 判断是否设置了显式包含条件。
func (o Options) hasInclude() bool {
	return len(o.IncludePackages)+len(o.IncludePackagePrefixes)+len(o.IncludeServices) > 0
}
