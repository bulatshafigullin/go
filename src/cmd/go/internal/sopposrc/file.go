// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sopposrc classifies filenames for the Go and Soppo compiler frontend.
package sopposrc

import "strings"

// IsSource reports whether name has a source file extension.
func IsSource(name string) bool {
	return strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".sop")
}

// IsTest reports whether name has a test source file suffix.
func IsTest(name string) bool {
	return strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_test.sop")
}
