package graph

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestParseTemplate(t *testing.T) {
	cases := []struct {
		glob    string
		want    Template
		isTpl   bool
		wantErr string
	}{
		{glob: "app/adapters/**"},
		{glob: "pkg{ver}/**"},
		{glob: "app/adapters/{adapter}/**", isTpl: true, want: Template{Prefix: []string{"app", "adapters"}, Capture: "adapter", Rest: []string{"**"}}},
		{glob: "contexts/{ctx}/domain/**", isTpl: true, want: Template{Prefix: []string{"contexts"}, Capture: "ctx", Rest: []string{"domain", "**"}}},
		{glob: "{pkg}", isTpl: true, want: Template{Prefix: []string{}, Capture: "pkg", Rest: []string{}}},
		{glob: "a/{x}/{y}/**", wantErr: "one capture"},
		{glob: "a/*/{x}/**", wantErr: "must be literal"},
		{glob: "a/{1x}/**", wantErr: "identifier"},
		{glob: "a/{}/**", wantErr: "identifier"},
	}
	for _, c := range cases {
		got, ok, err := ParseTemplate(c.glob)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("%s: err = %v, want %q", c.glob, err, c.wantErr)
			}
			continue
		}
		if err != nil || ok != c.isTpl {
			t.Errorf("%s: ok=%v err=%v, want ok=%v", c.glob, ok, err, c.isTpl)
			continue
		}
		if ok && !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.glob, got, c.want)
		}
	}
}

func templateGraph(t *testing.T, nodes map[string]string, order []string, edges [][2]string) *Graph {
	t.Helper()
	e := map[string]map[string]bool{}
	var edgeOrder []string
	for _, pair := range edges {
		if e[pair[0]] == nil {
			e[pair[0]] = map[string]bool{}
		}
		e[pair[0]][pair[1]] = true
		edgeOrder = append(edgeOrder, EdgeKey(pair[0], pair[1]))
	}
	g := NewGraph(nodes, e, order, edgeOrder)
	g.Templates = map[string]Template{}
	for id, glob := range nodes {
		if tpl, ok, err := ParseTemplate(glob); err != nil {
			t.Fatal(err)
		} else if ok {
			g.Templates[id] = tpl
		}
	}
	return g
}

var adapterFiles = []string{
	"app/adapters/storage/client.ts",
	"app/adapters/storage/deep/x.ts",
	"app/adapters/in-memory/store.ts",
	"app/adapters/index.ts",
	"app/domain/model.ts",
}

func TestExpand_OneNodePerFolderThatHoldsAFile(t *testing.T) {
	g := templateGraph(t, map[string]string{
		"adapter": "app/adapters/{adapter}/**",
		"domain":  "app/domain/**",
	}, []string{"adapter", "domain"}, nil)

	x := g.Expand(adapterFiles)

	want := map[string]string{
		"adapter {adapter=in-memory}": "app/adapters/in-memory/**",
		"adapter {adapter=storage}":   "app/adapters/storage/**",
		"domain":                      "app/domain/**",
	}
	if !reflect.DeepEqual(x.Nodes, want) {
		t.Fatalf("nodes = %v, want %v", x.Nodes, want)
	}
	if got := x.NodeOrder; !reflect.DeepEqual(got, []string{"adapter {adapter=in-memory}", "adapter {adapter=storage}", "domain"}) {
		t.Fatalf("order = %v", got)
	}
	if len(x.Templates) != 0 {
		t.Fatalf("expanded graph still has templates: %v", x.Templates)
	}
}

// A capture followed by literal segments names only folders that have them.
func TestExpand_CaptureBeforeLiteralSegments(t *testing.T) {
	g := templateGraph(t, map[string]string{"dom": "contexts/{ctx}/domain/**"}, []string{"dom"}, nil)

	x := g.Expand([]string{"contexts/billing/domain/a.go", "contexts/auth/api/b.go", "contexts/c.go"})

	if want := map[string]string{"dom {ctx=billing}": "contexts/billing/domain/**"}; !reflect.DeepEqual(x.Nodes, want) {
		t.Fatalf("nodes = %v, want %v", x.Nodes, want)
	}
}

func TestExpand_EdgesFanOutToEveryInstance(t *testing.T) {
	g := templateGraph(t, map[string]string{
		"adapter":     "app/adapters/{adapter}/**",
		"domain":      "app/domain/**",
		"composition": "app/composition.ts",
	}, []string{"adapter", "domain", "composition"}, [][2]string{{"adapter", "domain"}, {"composition", "adapter"}})
	g.Tolerated[EdgeKey("composition", "adapter")] = true
	g.EdgeLines[EdgeKey("adapter", "domain")] = 7
	g.Classes["adapter"] = map[string]bool{"endophobic": true}

	x := g.Expand(adapterFiles)

	var edges []string
	for src, dsts := range x.Edges {
		for dst := range dsts {
			edges = append(edges, src+" --> "+dst)
		}
	}
	sort.Strings(edges)
	want := []string{
		"adapter {adapter=in-memory} --> domain",
		"adapter {adapter=storage} --> domain",
		"composition --> adapter {adapter=in-memory}",
		"composition --> adapter {adapter=storage}",
	}
	if !reflect.DeepEqual(edges, want) {
		t.Fatalf("edges = %v, want %v", edges, want)
	}
	if x.Allows("adapter {adapter=storage}", "adapter {adapter=in-memory}") {
		t.Fatal("instances of one template must not allow each other")
	}
	if !x.IsTolerated("composition", "adapter {adapter=storage}") {
		t.Fatal("toleration must carry over to every instance")
	}
	if x.EdgeLines[EdgeKey("adapter {adapter=storage}", "domain")] != 7 {
		t.Fatal("instance edges must keep the declaring line")
	}
	if !x.IsEndophobic("adapter {adapter=storage}") || !x.IsEndophobic("adapter {adapter=in-memory}") {
		t.Fatal("endophobic must apply to each instance")
	}
}

func TestExpand_WithoutTemplatesIsIdentity(t *testing.T) {
	g := templateGraph(t, map[string]string{"a": "a/**"}, []string{"a"}, nil)
	g.Templates = nil
	if g.Expand(adapterFiles) != g {
		t.Fatal("a graph without templates must be returned as is")
	}
}

func TestNormalizeGlobSeparator_KeepsCaptureSegments(t *testing.T) {
	if got := normalizeGlobSeparator("app.adapters.{adapter}.**", "."); got != "app/adapters/{adapter}/**" {
		t.Fatalf("got %q", got)
	}
}
