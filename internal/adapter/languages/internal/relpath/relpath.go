// Package relpath resolves relative import specifiers against the importing file.
package relpath

import (
	"path"
	"strings"
)

// Resolve joins spec onto fileRel's directory and reports false when the result escapes the capsule root.
func Resolve(fileRel, spec string) (string, bool) {
	if path.IsAbs(spec) {
		return "", false
	}
	full := path.Clean(path.Join(path.Dir(fileRel), spec))
	if strings.HasPrefix(full, "../") || full == ".." {
		return "", false
	}
	return full, true
}
