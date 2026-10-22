package zig

import (
	"context"
	"errors"
	"testing"

	"github.com/dariushalipour/baft/internal/adapter/fs/ignorefs"
	"github.com/dariushalipour/baft/internal/adapter/fs/memfs"
	"github.com/dariushalipour/baft/internal/application/service"
	"github.com/dariushalipour/baft/internal/port"
)

func TestIsScannableFile(t *testing.T) {
	cases := map[string]bool{
		"src/main.zig":   true,
		"build.zig":      true,
		"src/a/b/c.zig":  true,
		"build.zig.zon":  false,
		"src/config.zon": false,
		"src/main.zi":    false,
		"README.md":      false,
	}
	for rel, want := range cases {
		if got := (Language{}).IsScannableFile(rel); got != want {
			t.Errorf("IsScannableFile(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestParseImports(t *testing.T) {
	src := `//! module doc @import("doc.zig")
const std = @import("std");
/// @import("doccomment.zig")
const a = @import ( "a.zig" );
pub usingnamespace @import("ns.zig");
const B = @import("b.zig").B;
// const gone = @import("gone.zig");
const url = "http://example.com"; const c = @import("c.zig");
const text =
    \\@import("quoted.zig")
;
const nested = "@import(\"inner.zig\")";
const e = @embedFile("data.txt");
const ci = @cImport(@cInclude("stdio.h"));
test "t" {
    _ = @import("a.zig");
    _ = @import("cfg.zon");
}
`
	fs := memfs.New()
	fs.WriteFile("/x.zig", []byte(src), 0o644)
	got, err := (Language{}).ParseImports(fs, "/x.zig")
	if err != nil {
		t.Fatal(err)
	}
	want := []port.ImportSpec{
		{Path: "std", Line: 2, Col: 22, ColEnd: 25},
		{Path: "a.zig", Line: 4, Col: 22, ColEnd: 27},
		{Path: "ns.zig", Line: 5, Col: 29, ColEnd: 35},
		{Path: "b.zig", Line: 6, Col: 20, ColEnd: 25},
		{Path: "c.zig", Line: 8, Col: 54, ColEnd: 59},
		{Path: "cfg.zon", Line: 17, Col: 18, ColEnd: 25},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseImportsEdgeCases(t *testing.T) {
	cases := map[string]struct {
		src  string
		want port.ImportSpec
	}{
		"trailing comma":     {"const b = @import(\n    \"b.zig\",\n);", port.ImportSpec{Path: "b.zig", Line: 2, Col: 6, ColEnd: 11}},
		"start of file":      {`@import("a.zig")`, port.ImportSpec{Path: "a.zig", Line: 1, Col: 10, ColEnd: 15}},
		"crlf":               {"// x\r\nconst a = @import(\"a.zig\");\r\n", port.ImportSpec{Path: "a.zig", Line: 2, Col: 20, ColEnd: 25}},
		"quote char literal": {`const q = '"'; const a = @import("a.zig");`, port.ImportSpec{Path: "a.zig", Line: 1, Col: 35, ColEnd: 40}},
		"escaped backslash":  {`const s = "a\\b"; const a = @import("a.zig");`, port.ImportSpec{Path: "a.zig", Line: 1, Col: 38, ColEnd: 43}},
		"comment in parens":  {"const a = @import( // why\n    \"a.zig\");", port.ImportSpec{Path: "a.zig", Line: 2, Col: 6, ColEnd: 11}},
	}
	for name, tc := range cases {
		fs := memfs.New()
		fs.WriteFile("/x.zig", []byte(tc.src), 0o644)
		got, err := (Language{}).ParseImports(fs, "/x.zig")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("%s: got %+v, want [%+v]", name, got, tc.want)
		}
	}
}

func TestResolveInternalTarget(t *testing.T) {
	c := port.Capsule{Dir: "/shop", CapsuleID: "shop"}
	cases := []struct {
		spec, file, want string
		internal         bool
	}{
		{"model.zig", "src/domain/order.zig", "src/domain/model.zig", true},
		{"domain/model.zig", "src/main.zig", "src/domain/model.zig", true},
		{"../domain/model.zig", "src/app/order.zig", "src/domain/model.zig", true},
		{"src/main.zig", "build.zig", "src/main.zig", true},
		{"config.zon", "src/main.zig", "src/config.zon", true},
		{"../../outside.zig", "src/main.zig", "", false},
		{"../outside.zig", "build.zig", "", false},
		{"std", "src/main.zig", "", false},
		{"builtin", "src/main.zig", "", false},
		{"root", "src/main.zig", "", false},
		{"shop", "src/main.zig", "", false},
		{"http", "src/main.zig", "", false},
		{"/abs/x.zig", "src/main.zig", "", false},
		{"./a.zig", "src/main.zig", "src/a.zig", true},
		{"a/../b.zig", "src/main.zig", "src/b.zig", true},
		{"foo.zig/bar", "src/main.zig", "", false},
	}
	for _, tc := range cases {
		got, internal := (Language{}).ResolveInternalTarget(nil, port.ImportSpec{Path: tc.spec}, c, tc.file)
		if got != tc.want || internal != tc.internal {
			t.Errorf("%s from %s: got (%q, %v), want (%q, %v)", tc.spec, tc.file, got, internal, tc.want, tc.internal)
		}
	}
}

func TestGetFileNamespace(t *testing.T) {
	ns, err := (Language{}).GetFileNamespace(nil, "/x.zig")
	if ns != "" || err != nil {
		t.Errorf("got (%q, %v)", ns, err)
	}
}

func TestReadCapsuleName(t *testing.T) {
	cases := map[string]string{
		"enum literal":      `.{ .name = .my_pkg, .version = "0.0.0" }`,
		"quoted literal":    `.{ .name = .@"my-pkg" }`,
		"legacy string":     ".{\n    .name = \"my_pkg\",\n}",
		"comment before":    ".{\n    // .name = .wrong,\n    .url = \"https://x//y\",\n    .name = .my_pkg,\n}",
		"nested first":      ".{\n    .dependencies = .{ .dep = .{ .name = .wrong } },\n    .name = .my_pkg,\n}",
		"same-line comment": ".{ .name = .my_pkg, // .name = .bad\n}",
		"brace in string":   ".{\n    .description = \"}{\",\n    .name = .my_pkg,\n}",
	}
	for name, src := range cases {
		fs := memfs.New()
		fs.WriteFile("/p/build.zig.zon", []byte(src), 0o644)
		got, err := readCapsuleName(fs, "/p/build.zig.zon")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		want := "my_pkg"
		if name == "quoted literal" {
			want = "my-pkg"
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestReadCapsuleNameMissing(t *testing.T) {
	for _, src := range []string{
		".{ .version = \"0.0.0\" }",
		".{\n    // .name = .commented,\n}",
		".{ .dependencies = .{ .name = .nested } }",
	} {
		fs := memfs.New()
		fs.WriteFile("/p/build.zig.zon", []byte(src), 0o644)
		if got, err := readCapsuleName(fs, "/p/build.zig.zon"); err == nil {
			t.Errorf("%q: got %q, want an error", src, got)
		}
	}
}

func TestReadCapsuleNameBuildZigFallback(t *testing.T) {
	got, err := readCapsuleName(memfs.New(), "/work/tool/build.zig")
	if got != "tool" || err != nil {
		t.Errorf("got (%q, %v), want (tool, nil)", got, err)
	}
}

func TestDiscover(t *testing.T) {
	fsys := memfs.New()
	fsys.WriteFile("/shop/build.zig.zon", []byte(".{\n    // .name = .wrong,\n    .name = .store,\n}"), 0o644)
	fsys.WriteFile("/shop/build.zig", []byte(`const std = @import("std");`), 0o644)
	fsys.WriteFile("/tool/build.zig", []byte(`const std = @import("std");`), 0o644)
	fsys.WriteFile("/shop/zig-out/nested/build.zig.zon", []byte(`.{ .name = .out }`), 0o644)
	fsys.WriteFile("/shop/.zig-cache/o/build.zig", []byte(""), 0o644)

	disco := service.NewCapsuleDiscovery()
	Language{}.Register(disco)
	ignored, err := ignorefs.Wrap(fsys, ignorefs.Options{RootDir: "/", BaseIgnoreEntries: disco.BaseIgnoreEntries()})
	if err != nil && !errors.Is(err, ignorefs.ErrRepoRootUnreachable) {
		t.Fatal(err)
	}
	got, err := disco.Discover(context.Background(), ignored, "/")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, e := range got {
		ids[e.Capsule.Dir] = e.Capsule.CapsuleID
	}
	want := map[string]string{"/shop": "store", "/tool": "tool"}
	if len(ids) != len(want) {
		t.Fatalf("got %v, want %v", ids, want)
	}
	for dir, id := range want {
		if ids[dir] != id {
			t.Errorf("%s: got %q, want %q", dir, ids[dir], id)
		}
	}
}
