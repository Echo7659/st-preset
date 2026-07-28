package webassets

import "embed"

// Dist 保存已经构建的管理界面静态资源。
//
//go:embed all:dist
var Dist embed.FS
