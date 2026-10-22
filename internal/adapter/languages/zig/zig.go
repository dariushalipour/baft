package zig

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dariushalipour/baft/internal/adapter/languages/internal/lineoffsets"
	"github.com/dariushalipour/baft/internal/port"
)

type Language struct{}

func (Language) Name() string { return "zig" }

func (Language) IsScannableFile(rel string) bool {
	return strings.HasSuffix(rel, ".zig")
}

var importRe = regexp.MustCompile(`@import\s*\(\s*("([^"\n]*)")`)

func (Language) ParseImports(fsys port.FileSystem, absPath string) ([]port.ImportSpec, error) {
	raw, err := fsys.ReadFile(absPath)
	if err != nil {
		return nil, err
	}
	data, literals := mask(raw)
	lineOffsets := lineoffsets.MakeLineOffsets(data)
	seen := make(map[string]bool)
	var out []port.ImportSpec
	for _, m := range importRe.FindAllSubmatchIndex(data, -1) {
		if _, ok := literals[m[2]]; !ok {
			continue
		}
		spec := string(data[m[4]:m[5]])
		if seen[spec] {
			continue
		}
		seen[spec] = true
		line, col := lineoffsets.OffsetToLineCol(lineOffsets, data, m[4])
		_, colEnd := lineoffsets.OffsetToLineCol(lineOffsets, data, m[5])
		out = append(out, port.ImportSpec{Path: spec, Line: line, Col: col, ColEnd: colEnd})
	}
	return out, nil
}

// mask keeps offsets intact and maps each literal's opening quote to its closing quote.
func mask(src []byte) ([]byte, map[int]int) {
	data := append([]byte(nil), src...)
	literals := make(map[int]int)
	for i := 0; i < len(data); {
		switch c := data[i]; {
		case (c == '/' || c == '\\') && i+1 < len(data) && data[i+1] == c:
			for ; i < len(data) && data[i] != '\n'; i++ {
				data[i] = ' '
			}
		case c == '"' || c == '\'':
			end := i + 1
			for ; end < len(data) && data[end] != c && data[end] != '\n'; end++ {
				if data[end] == '\\' {
					end++
				}
			}
			literals[i] = end
			i = end + 1
		default:
			i++
		}
	}
	return data, literals
}

func (Language) ResolveInternalTarget(_ port.FileSystem, spec port.ImportSpec, _ port.Capsule, fileRel string) (string, bool) {
	// Bare names are modules wired by the build system, not paths.
	if path.IsAbs(spec.Path) || !strings.HasSuffix(spec.Path, ".zig") && !strings.HasSuffix(spec.Path, ".zon") {
		return "", false
	}
	full := path.Clean(path.Join(path.Dir(fileRel), spec.Path))
	if strings.HasPrefix(full, "../") || full == ".." {
		return "", false
	}
	return full, true
}

func (Language) GetFileNamespace(_ port.FileSystem, _ string) (string, error) { return "", nil }
func (Language) SupportsFileGlobs() bool                                      { return true }
func (Language) Register(d port.CapsuleDiscovery) {
	d.Register("zig", port.ManifestInfo{
		Names:             []string{"build.zig.zon", "build.zig"},
		ParseFunc:         readCapsuleName,
		BaseIgnoreEntries: []string{"zig-out", ".zig-cache", "zig-cache"},
	})
}

var zonNameRe = regexp.MustCompile(`^\.name\s*=\s*(?:\.([A-Za-z_][A-Za-z0-9_]*)|\.@"([^"\n]*)"|"([^"\n]*)")`)

func readCapsuleName(fsys port.FileSystem, p string) (string, error) {
	if !strings.HasSuffix(p, ".zon") {
		return filepath.Base(filepath.Dir(p)), nil
	}
	raw, err := fsys.ReadFile(p)
	if err != nil {
		return "", err
	}
	data, literals := mask(raw)
	depth := 0
	for i := 0; i < len(data); i++ {
		if end, ok := literals[i]; ok {
			i = end
			continue
		}
		switch data[i] {
		case '{':
			depth++
		case '}':
			depth--
		case '.':
			if depth == 1 {
				if m := zonNameRe.FindSubmatch(data[i:]); m != nil {
					return string(m[1]) + string(m[2]) + string(m[3]), nil
				}
			}
		}
	}
	return "", fmt.Errorf("%s: no .name field", p)
}
