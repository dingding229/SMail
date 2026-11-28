package main

import _ "embed"

var commit, builtAt string

// Docker 构建以仓库根目录的 CHANGELOG.md 覆盖开发构建回退文件。
//
//go:embed changelog.md
var changelog string
