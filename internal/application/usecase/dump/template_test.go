package dump

import (
	"io"
	"strings"
	"testing"

	"github.com/dariushalipour/baft/internal/adapter/fs/memfs"
	"github.com/dariushalipour/baft/internal/adapter/graph_repositories/mermaid"
	"github.com/dariushalipour/baft/internal/adapter/languages/golang"
	"github.com/dariushalipour/baft/internal/application/service"
	"github.com/dariushalipour/baft/internal/port"
)

const templateLine = "adapter[\"adapters/{adapter}/&ast;&ast;\"]"

func templateContract(lines ...string) string {
	return "```mermaid\nflowchart TD\n  " + strings.Join(append([]string{templateLine}, lines...), "\n  ") + "\n```\n"
}

func goFile(pkg string, imports ...string) string {
	src := "package " + pkg + "\n"
	for _, imp := range imports {
		src += "\nimport _ \"example.com/app/" + imp + "\"\n"
	}
	return src
}

// dumpTemplateWorkspace dumps a Go module holding files and contract, and
// returns the result with the contract as dump left it.
func dumpTemplateWorkspace(t *testing.T, contract string, files map[string]string) (*DumpResult, string) {
	t.Helper()
	const rootDir = "/w"
	fsys := memfs.New()
	files["go.mod"] = "module example.com/app"
	files["BAFT.md"] = contract
	for path, content := range files {
		if err := fsys.WriteFile(rootDir+"/"+path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	discovery := service.NewCapsuleDiscovery()
	lang := golang.Language{}
	lang.Register(discovery)
	run := func() *DumpResult {
		result, err := RunWithOptions(fsys, rootDir, []port.Language{lang}, &mermaid.MermaidRepository{}, discovery, Options{Log: io.Discard})
		if err != nil {
			t.Fatalf("RunWithOptions: %v", err)
		}
		return result
	}
	result := run()
	content, _ := fsys.ReadFile(rootDir + "/BAFT.md")
	if len(result.Errors) == 0 {
		// An amendment must settle: the contract dump wrote needs nothing more.
		if again := run(); len(again.Errors) != 0 || len(again.Contracts) != 0 {
			t.Fatalf("second dump still had work: errors %+v, contracts %+v\n%s", again.Errors, again.Contracts, content)
		}
	}
	return result, string(content)
}

func wantAmendment(t *testing.T, result *DumpResult, content string, wantEdges []string, wantLines ...string) {
	t.Helper()
	if len(result.Errors) != 0 || len(result.Contracts) != 1 || result.Contracts[0].AmendDiff == nil {
		t.Fatalf("want one amendment, got errors %+v, contracts %+v", result.Errors, result.Contracts)
	}
	if got := strings.Join(result.Contracts[0].AmendDiff.Edges, "; "); got != strings.Join(wantEdges, "; ") {
		t.Fatalf("diff edges = %q, want %q", got, strings.Join(wantEdges, "; "))
	}
	for _, line := range append([]string{templateLine}, wantLines...) {
		if !strings.Contains(content, "  "+line+"\n") {
			t.Fatalf("contract lacks %q:\n%s", line, content)
		}
	}
	if strings.Contains(content, "adapters/a") || strings.Contains(content, "adapters/b") {
		t.Fatalf("contract names an instance:\n%s", content)
	}
}

func wantRefusal(t *testing.T, result *DumpResult, content, contract, wantMsg string) {
	t.Helper()
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Err.Error(), "template-amend-unsupported") ||
		!strings.Contains(result.Errors[0].Err.Error(), wantMsg) {
		t.Fatalf("want a refusal mentioning %q, got %+v", wantMsg, result.Errors)
	}
	if content != contract {
		t.Fatalf("contract was rewritten:\n%s", content)
	}
}

// An edge an instance needs is granted to the family: instances have no name
// a contract could use.
func TestRunWithOptions_AmendsATemplateContractAtTemplateLevel(t *testing.T) {
	result, content := dumpTemplateWorkspace(t, templateContract("core[\"core\"]"), map[string]string{
		"adapters/a/a.go": goFile("a", "core"),
		"adapters/b/b.go": goFile("b"),
		"core/core.go":    goFile("core"),
	})

	wantAmendment(t, result, content, []string{"adapters/{adapter}/** --> core"}, "adapter --> core")
}

func TestRunWithOptions_AmendsAnEdgeIntoATemplate(t *testing.T) {
	result, content := dumpTemplateWorkspace(t, templateContract("wire[\"wire\"]"), map[string]string{
		"adapters/a/a.go": goFile("a"),
		"adapters/b/b.go": goFile("b"),
		"wire/wire.go":    goFile("wire", "adapters/b"),
	})

	wantAmendment(t, result, content, []string{"wire --> adapters/{adapter}/**"}, "wire --> adapter")
}

// A template that matches no folder yet expands to nothing; its declared
// edges must survive an unrelated amendment.
func TestRunWithOptions_KeepsEdgesOfATemplateWithoutInstances(t *testing.T) {
	result, content := dumpTemplateWorkspace(t, templateContract("core[\"core\"]", "adapter --> core"), map[string]string{
		"core/core.go": goFile("core"),
		"wire/wire.go": goFile("wire", "core"),
	})

	wantAmendment(t, result, content, []string{"wire --> core"}, "adapter --> core", "wire --> core")
}

func TestRunWithOptions_NewNodeNeverTakesATemplateId(t *testing.T) {
	result, content := dumpTemplateWorkspace(t, templateContract(), map[string]string{
		"adapters/a/a.go":    goFile("a"),
		"adapter/adapter.go": goFile("adapter"),
	})

	if len(result.Errors) != 0 || !strings.Contains(content, "  "+templateLine+"\n") || !strings.Contains(content, "  adapter_2[\"adapter\"]\n") {
		t.Fatalf("errors %+v, content:\n%s", result.Errors, content)
	}
}

// No edge can join two instances of one template, so dump names the import
// and writes nothing.
func TestRunWithOptions_RefusesASiblingImport(t *testing.T) {
	contract := templateContract()
	result, content := dumpTemplateWorkspace(t, contract, map[string]string{
		"adapters/a/a.go": goFile("a", "adapters/b"),
		"adapters/b/b.go": goFile("b"),
	})

	wantRefusal(t, result, content, contract, "adapters/a/** --> adapters/b/**")
}

// a → shared → b has no cycle, but both edges apply to the whole family, where
// they read adapter → shared → adapter.
func TestRunWithOptions_RefusesACycleOnlyTheFamilyHas(t *testing.T) {
	contract := templateContract("shared[\"shared\"]")
	result, content := dumpTemplateWorkspace(t, contract, map[string]string{
		"adapters/a/a.go":  goFile("a", "shared"),
		"adapters/b/b.go":  goFile("b"),
		"shared/shared.go": goFile("shared", "adapters/b"),
	})

	wantRefusal(t, result, content, contract, "would then form a cycle")
}

func TestRunWithOptions_LeavesACleanTemplateContractAlone(t *testing.T) {
	contract := templateContract()
	result, content := dumpTemplateWorkspace(t, contract, map[string]string{
		"adapters/a/a.go": goFile("a"),
		"adapters/b/b.go": goFile("b"),
	})

	if len(result.Errors) != 0 || content != contract {
		t.Fatalf("errors %+v, content:\n%s", result.Errors, content)
	}
}
