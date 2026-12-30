package generator

import (
	"slices"
	"strings"
)

// allowsService 只匹配完整包段，acme.app 不会命中 acme.application。
func (o Options) allowsService(pkg, service string) bool {
	if slices.Contains(o.IncludeServices, service) || slices.Contains(o.IncludePackages, pkg) {
		return true
	}
	for _, prefix := range o.IncludePackagePrefixes {
		prefix = strings.TrimSuffix(prefix, ".")
		if pkg == prefix || strings.HasPrefix(pkg, prefix+".") {
			return true
		}
	}
	return false
}
