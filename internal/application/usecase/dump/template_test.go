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

const templateDumpContract = "```mermaid\nflowchart TD\n  adapter[\"adapters/{adapter}/&ast;&ast;\"]\n```\n"

func dumpTemplateWorkspace(t *testing.T, files map[string]string) (*DumpResult, string) {
	t.Helper()
	const rootDir = "/w"
	fsys := memfs.New()
	files["go.mod"] = "module example.com/app"
	files["BAFT.md"] = templateDumpContract
	for path, content := range files {
		if err := fsys.WriteFile(rootDir+"/"+path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	discovery := service.NewCapsuleDiscovery()
	lang := golang.Language{}
	lang.Register(discovery)
	result, err := RunWithOptions(fsys, rootDir, []port.Language{lang}, &mermaid.MermaidRepository{}, discovery, Options{Log: io.Discard})
	if err != nil {
		t.Fatalf("RunWithOptions: %v", err)
	}
	content, _ := fsys.ReadFile(rootDir + "/BAFT.md")
	return result, string(content)
}

// Saving rewrites a contract from its expanded graph, which would replace the
// template with its instances, so dump names what is missing and writes nothing.
func TestRunWithOptions_RefusesToRewriteATemplateContract(t *testing.T) {
	result, content := dumpTemplateWorkspace(t, map[string]string{
		"adapters/a/a.go": "package a\n\nimport \"example.com/app/adapters/b\"\n\nfunc A() { b.B() }\n",
		"adapters/b/b.go": "package b\n\nfunc B() {}\n",
	})

	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Err.Error(), "template-amend-unsupported") ||
		!strings.Contains(result.Errors[0].Err.Error(), "edge adapters/a/** --> adapters/b/**") {
		t.Fatalf("want a refusal naming the missing edge, got %+v", result.Errors)
	}
	if content != templateDumpContract {
		t.Fatalf("contract was rewritten:\n%s", content)
	}
}

func TestRunWithOptions_LeavesACleanTemplateContractAlone(t *testing.T) {
	result, content := dumpTemplateWorkspace(t, map[string]string{
		"adapters/a/a.go": "package a\n",
		"adapters/b/b.go": "package b\n",
	})

	if len(result.Errors) != 0 || content != templateDumpContract {
		t.Fatalf("errors %+v, content:\n%s", result.Errors, content)
	}
}
