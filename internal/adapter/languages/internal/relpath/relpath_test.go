package relpath

import "testing"

func TestResolve(t *testing.T) {
	cases := []struct {
		fileRel string
		spec    string
		want    string
		wantOK  bool
	}{
		{"lib/a.dart", "b.dart", "lib/b.dart", true},
		{"lib/a.dart", "sub/b.dart", "lib/sub/b.dart", true},
		{"lib/a.dart", "./b.dart", "lib/b.dart", true},
		{"lib/a.dart", "x/../b.dart", "lib/b.dart", true},
		{"lib/x/a.dart", "../y/b.dart", "lib/y/b.dart", true},
		{"lib/a.dart", "../../x", "", false},
		{"a.ts", "../x", "", false},
		{"a.ts", "..", "", false},
		{"lib/a.zig", "/etc/b.zig", "", false},
	}
	for _, tc := range cases {
		got, ok := Resolve(tc.fileRel, tc.spec)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("Resolve(%q, %q) = (%q, %v), want (%q, %v)", tc.fileRel, tc.spec, got, ok, tc.want, tc.wantOK)
		}
	}
}
