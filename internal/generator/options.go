package generator

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Options 描述本次生成的业务范围。
type Options struct {
	// 精确匹配的 Protobuf 包名。
	IncludePackages []string
	// 按前缀匹配的 Protobuf 包名范围。
	IncludePackagePrefixes []string
	// 精确匹配的服务全名，包含包名。
	IncludeServices []string
}

// ParseOptions 只接受业务筛选条件与 Go 文件路径模式。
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
	pathSet := false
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
				name := item
				if key == "include_package_prefix" {
					name = strings.TrimSuffix(name, ".")
				}
				if !protoreflect.FullName(name).IsValid() {
					return Options{}, fmt.Errorf("invalid %s filter %q", key, item)
				}
				*list = append(*list, item)
			}
			last = key
			continue
		}
		last = ""
		if key != "paths" || value != "source_relative" || pathSet {
			return Options{}, fmt.Errorf("unknown or duplicate option %q", token)
		}
		pathSet = true
	}
	return o, nil
}

// hasInclude 判断是否设置了显式包含条件。
func (o Options) hasInclude() bool {
	return len(o.IncludePackages)+len(o.IncludePackagePrefixes)+len(o.IncludeServices) > 0
}
