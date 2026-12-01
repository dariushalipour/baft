package graph

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Template is a node glob with one named capture, such as
// "app/adapters/{adapter}/**". It stands for one ordinary node per folder the
// capture matches; Expand turns it into those nodes.
type Template struct {
	Prefix  []string
	Capture string
	Rest    []string
}

// ParseTemplate reports whether glob is a template and, if so, its parts. A
// segment written whole as {name} is a capture; braces anywhere else are
// literal, as they were before templates existed. A capture that is not a
// valid name, a second capture, or a wildcard before the capture is an error.
func ParseTemplate(glob string) (Template, bool, error) {
	segs := splitPath(glob)
	at := -1
	for i, seg := range segs {
		if !isCaptureSegment(seg) {
			continue
		}
		if !IsNodeID(seg[1 : len(seg)-1]) {
			return Template{}, false, fmt.Errorf("capture %q must name a [A-Za-z_][A-Za-z0-9_]* identifier", seg)
		}
		if at >= 0 {
			return Template{}, false, errors.New("a template glob takes one capture")
		}
		at = i
	}
	if at < 0 {
		return Template{}, false, nil
	}
	if hasWildcardInSegments(segs[:at]) {
		return Template{}, false, errors.New("segments before a capture must be literal")
	}
	return Template{
		Prefix:  segs[:at],
		Capture: segs[at][1 : len(segs[at])-1],
		Rest:    segs[at+1:],
	}, true, nil
}

func isCaptureSegment(seg string) bool {
	return len(seg) >= 2 && seg[0] == '{' && seg[len(seg)-1] == '}'
}

// Instantiate returns the glob for the folder named value.
func (t Template) Instantiate(value string) string {
	segs := make([]string, 0, len(t.Prefix)+1+len(t.Rest))
	segs = append(append(append(segs, t.Prefix...), value), t.Rest...)
	return strings.Join(segs, "/")
}

// valueFor returns the folder name the capture takes for path, and whether
// the instance for that folder claims path.
func (t Template) valueFor(path string) (string, bool) {
	segs := splitPath(path)
	if len(segs) <= len(t.Prefix)+1 {
		return "", false
	}
	for i, seg := range t.Prefix {
		if segs[i] != seg {
			return "", false
		}
	}
	value := segs[len(t.Prefix)]
	glob := t.Instantiate(value)
	if isFileGlobFast(glob) {
		return value, MatchFileGlob(glob, path)
	}
	return value, MatchDirGlob(glob, DirOf(path))
}

// InstanceID names the node a template expands into for one folder. It is not
// a mermaid identifier, so no contract can declare or reference it: it only
// appears in diagnostics.
func InstanceID(templateID, capture, value string) string {
	return templateID + " {" + capture + "=" + value + "}"
}

// Expand returns g with every template replaced by one node per folder that
// claims at least one of paths, contract-relative. Edges naming a template
// apply to each of its instances; classes, lines and toleration carry over.
// The result has no templates, so every rule for ordinary graphs applies to it.
func (g *Graph) Expand(paths []string) *Graph {
	if len(g.Templates) == 0 {
		return g
	}
	instances := make(map[string][]string, len(g.Templates))
	for id, t := range g.Templates {
		seen := map[string]bool{}
		for _, p := range paths {
			if value, ok := t.valueFor(p); ok && !seen[value] {
				seen[value] = true
				instances[id] = append(instances[id], value)
			}
		}
		sort.Strings(instances[id])
	}
	expand := func(id string) []string {
		t, ok := g.Templates[id]
		if !ok {
			return []string{id}
		}
		ids := make([]string, 0, len(instances[id]))
		for _, value := range instances[id] {
			ids = append(ids, InstanceID(id, t.Capture, value))
		}
		return ids
	}

	out := &Graph{
		Nodes:         make(map[string]string, len(g.Nodes)),
		NodeDisplays:  make(map[string]string, len(g.NodeDisplays)),
		Edges:         make(map[string]map[string]bool, len(g.Edges)),
		Classes:       make(map[string]map[string]bool, len(g.Classes)),
		NodeLines:     make(map[string]int, len(g.NodeLines)),
		EdgeLines:     make(map[string]int, len(g.EdgeLines)),
		Tolerated:     map[string]bool{},
		InstanceOf:    map[string]string{},
		GlobSeparator: g.GlobSeparator,
		NamespaceMode: g.NamespaceMode,
	}
	for _, id := range g.NodeOrder {
		t, isTemplate := g.Templates[id]
		for i, nid := range expand(id) {
			glob, display := g.Nodes[id], g.NodeDisplays[id]
			if isTemplate {
				glob = t.Instantiate(instances[id][i])
				display = glob
				out.InstanceOf[nid] = id
			}
			out.Nodes[nid] = glob
			out.NodeDisplays[nid] = display
			out.NodeLines[nid] = g.NodeLines[id]
			if classes, ok := g.Classes[id]; ok {
				out.Classes[nid] = classes
			}
			out.NodeOrder = append(out.NodeOrder, nid)
		}
	}
	for _, key := range g.EdgeOrder {
		src, dst, _ := strings.Cut(key, "\t")
		for _, s := range expand(src) {
			for _, d := range expand(dst) {
				k := EdgeKey(s, d)
				if out.Edges[s] == nil {
					out.Edges[s] = map[string]bool{}
				}
				out.Edges[s][d] = true
				out.EdgeOrder = append(out.EdgeOrder, k)
				out.EdgeLines[k] = g.EdgeLines[key]
				if g.Tolerated[key] {
					out.Tolerated[k] = true
				}
			}
		}
	}
	return out
}
