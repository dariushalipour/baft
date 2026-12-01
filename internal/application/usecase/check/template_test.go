package check

import (
	"strings"
	"testing"

	"github.com/dariushalipour/baft/internal/adapter/fs/memfs"
	"github.com/dariushalipour/baft/internal/adapter/graph_repositories/mermaid"
	golangLang "github.com/dariushalipour/baft/internal/adapter/languages/golang"
	"github.com/dariushalipour/baft/internal/port"
)

const adapterTemplate = `  adapter["adapters/{adapter}/&ast;&ast;"]`

// adapterTree is a hexagonal Go module: two adapters, a domain and a
// composition root. storage imports inside itself, from domain, and from email.
var adapterTree = map[string]string{
	"/pkg/go.mod":                     "module example\n\ngo 1.21\n",
	"/pkg/domain/d.go":                "package domain\n",
	"/pkg/adapters/storage/client.go": "package storage\n\nimport (\n\t\"example/adapters/email\"\n\t\"example/adapters/storage/wire\"\n\t\"example/domain\"\n)\n",
	"/pkg/adapters/storage/wire/w.go": "package wire\n",
	"/pkg/adapters/email/email.go":    "package email\n\nimport \"example/domain\"\n",
	"/pkg/composition/c.go":           "package composition\n\nimport (\n\t\"example/adapters/email\"\n\t\"example/adapters/storage\"\n)\n",
}

func runTemplateCapsule(t *testing.T, files map[string]string, contractLines ...string) *port.CapsuleResult {
	t.Helper()
	fsys := memfs.New()
	for path, content := range files {
		if err := fsys.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	contract := "```mermaid\nflowchart TD\n" + strings.Join(contractLines, "\n") + "\n```\n"
	if err := fsys.WriteFile("/pkg/BAFT.md", []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := RunCapsule(fsys, "/pkg", port.Capsule{Dir: "/pkg", CapsuleID: "example"}, golangLang.Language{}, &mermaid.MermaidRepository{}, nil)
	if err != nil || res == nil {
		t.Fatalf("RunCapsule: %v %v", res, err)
	}
	return res
}

func messages(vs []port.Violation) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, "["+v.Rule+"] "+v.Message)
	}
	return out
}

var adapterContract = []string{
	adapterTemplate,
	`  domain["domain"]`,
	`  composition["composition"]`,
	"  adapter --> domain",
	"  composition --> adapter",
}

// A sibling import is refused only because no edge permits it, and the
// diagnostic names the folder on each side.
func TestTemplate_SiblingImportIsRefusedAndNamed(t *testing.T) {
	res := runTemplateCapsule(t, adapterTree, adapterContract...)

	if len(res.Errors) != 0 {
		t.Fatalf("unexpected contract errors: %v", messages(res.Errors))
	}
	if len(res.Violations) != 1 {
		t.Fatalf("want exactly the sibling import refused, got %v", messages(res.Violations))
	}
	v := res.Violations[0]
	if v.Rule != "import-not-allowed" || !strings.Contains(v.Message, "(adapter {adapter=storage}) → adapters/email (adapter {adapter=email}) — relation not allowed") {
		t.Fatalf("got %s", v.Message)
	}
	if res.Nodes != 4 || res.Edges != 4 {
		t.Fatalf("expanded graph: %d nodes, %d edges; want 4 and 4", res.Nodes, res.Edges)
	}
}

func TestTemplate_EndophobicAppliesToEachInstance(t *testing.T) {
	lines := append([]string{adapterTemplate + ":::endophobic"}, adapterContract[1:]...)
	res := runTemplateCapsule(t, adapterTree, lines...)

	var endophobic []string
	for _, v := range res.Violations {
		if v.Rule == "endophobic" {
			endophobic = append(endophobic, v.Message)
		}
	}
	if len(endophobic) != 1 || !strings.Contains(endophobic[0], "adapter {adapter=storage} is endophobic") {
		t.Fatalf("want storage's inner import refused, got %v", messages(res.Violations))
	}
}

// A new adapter folder is claimed without a contract change; a file beside
// the adapter folders is not claimed by the template.
func TestTemplate_CoversNewFoldersButNotTheirParent(t *testing.T) {
	files := map[string]string{
		"/pkg/go.mod":              "module example\n\ngo 1.21\n",
		"/pkg/adapters/fresh/f.go": "package fresh\n",
		"/pkg/adapters/doc.go":     "package adapters\n",
	}
	res := runTemplateCapsule(t, files, adapterTemplate)

	if len(res.Violations) != 1 || res.Violations[0].Rule != "no-node" || !strings.Contains(res.Violations[0].Message, "adapters/doc.go") {
		t.Fatalf("want only adapters/doc.go unclaimed, got %v", messages(res.Violations))
	}
}

// An explicit directory node inside an instance's folder is the ordinary
// two-directory-globs overlap, reported against the instance.
func TestTemplate_OverlapWithExplicitDirectoryNode(t *testing.T) {
	res := runTemplateCapsule(t, adapterTree, append(adapterContract, `  wire["adapters/storage/wire"]`)...)

	if len(res.Errors) != 1 || res.Errors[0].Rule != "node-overlap" || !strings.Contains(res.Errors[0].Message, `node "adapter {adapter=storage}"`) {
		t.Fatalf("want a node-overlap naming the storage instance, got %v", messages(res.Errors))
	}
}

func TestTemplate_CycleNamesInstances(t *testing.T) {
	res := runTemplateCapsule(t, adapterTree, append(adapterContract, "  domain --> adapter")...)

	var cycles []string
	for _, e := range res.Errors {
		if e.Rule == "circular-dependency" {
			cycles = append(cycles, e.Message)
		}
	}
	if len(cycles) != 2 || !strings.Contains(strings.Join(cycles, "\n"), "adapter {adapter=email} → domain → adapter {adapter=email}") {
		t.Fatalf("want one cycle per instance, got %v", cycles)
	}
}

// A scoped contract's templates expand over the files beside it.
func TestTemplate_ExpandsInScopedContract(t *testing.T) {
	files := map[string]string{
		"/pkg/go.mod":              "module example\n\ngo 1.21\n",
		"/pkg/svc/BAFT.md":         "```mermaid\nflowchart TD\n" + adapterTemplate + "\n```\n",
		"/pkg/svc/adapters/a/a.go": "package a\n\nimport \"example/svc/adapters/b\"\n",
		"/pkg/svc/adapters/b/b.go": "package b\n",
	}
	res := runTemplateCapsule(t, files, `  svc["svc/&ast;&ast;"]`)

	if len(res.Violations) != 1 || !strings.Contains(res.Violations[0].Message, "(adapter {adapter=a}) → adapters/b (adapter {adapter=b})") {
		t.Fatalf("want the scoped sibling import refused, got %v", messages(res.Violations))
	}
}
