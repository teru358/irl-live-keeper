package main

import (
	"path/filepath"
	"regexp"
	"strings"
)

var spaces = regexp.MustCompile(`\s+`)

// classify は、ライセンスの本文から SPDX の見込みを返す。見込みであって、法的な判断ではない。
// 決められないときは "UNKNOWN" を返す（表に出して、人が見る）。
func classify(text string) string {
	t := strings.ToLower(spaces.ReplaceAllString(text, " "))
	has := func(s string) bool { return strings.Contains(t, s) }
	switch {
	// MPL-2.0 の本文は「Secondary License」の定義で GPL などの名前を挙げるので、GNU より先に見る
	case has("apache license") && has("version 2.0") && has("permission is hereby granted, free of charge"):
		return "MIT AND Apache-2.0"
	case has("apache license") && has("version 2.0"):
		return "Apache-2.0"
	case has("mozilla public license") && has("version 2.0"):
		return "MPL-2.0"
	case has("gnu affero general public license"):
		return "AGPL-3.0 (copyleft)"
	case has("gnu lesser general public license"):
		return "LGPL (copyleft)"
	case has("gnu general public license"):
		return "GPL (copyleft)"
	case has("permission is hereby granted, free of charge"):
		return "MIT"
	case has("permission to use, copy, modify, and/or distribute this software for any purpose with or without fee"),
		has("permission to use, copy, modify, and distribute this software for any purpose with or without fee"):
		return "ISC"
	case has("redistribution and use in source and binary forms"):
		if has("neither the name") || has("endorse or promote") {
			return "BSD-3-Clause"
		}
		return "BSD-2-Clause"
	case has("this is free and unencumbered software released into the public domain"):
		return "Unlicense"
	case has("creative commons") && has("cc0"):
		return "CC0-1.0"
	}
	return "UNKNOWN"
}

// copyleft は、classify の結果が GPL・LGPL・AGPL の系統かどうか。
func copyleft(spdx string) bool { return strings.Contains(spdx, "(copyleft)") }

// licenseFileName は、モジュールの一番上にある、ライセンスや NOTICE のファイルの名前かどうか。
// LICENSE.BSD や LICENSE.MPL-2.0 のように、LICENSE・LICENCE・COPYING で始まる名前は、拡張子を問わない（.go と .mod は除く）。
func licenseFileName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".go" || ext == ".mod" || ext == ".sum" || ext == ".minisig" {
		return false
	}
	u := strings.ToUpper(name)
	if strings.HasPrefix(u, "LICENSE") || strings.HasPrefix(u, "LICENCE") || strings.HasPrefix(u, "COPYING") {
		return true
	}
	switch ext {
	case "", ".md", ".txt", ".rst":
	default:
		return false
	}
	switch strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name))) {
	case "UNLICENSE", "NOTICE", "PATENTS", "COPYRIGHT":
		return true
	}
	return false
}

// licenseText は、そのファイルが許諾の本文（分類できる）かどうか。NOTICE と PATENTS は分類しない。
func licenseText(name string) bool {
	u := strings.ToUpper(name)
	return !strings.HasPrefix(u, "NOTICE") && !strings.HasPrefix(u, "PATENTS")
}
