package mermaid

import (
	"errors"
	"strings"
	"testing"

	"github.com/dariushalipour/baft/internal/port"
)

const templateContract = "```mermaid\nflowchart TD\n" +
	`  adapter["app/adapters/{adapter}/&ast;&ast;"]:::endophobic` + "\n" +
	`  domain["app/domain/&ast;&ast;"]` + "\n" +
	`  composition["app/composition.ts"]` + "\n" +
	"  adapter --> domain\n" +
	"  composition --> adapter\n" +
	"```\n"

func TestLoad_RegistersTemplateNodes(t *testing.T) {
	g, err := (&MermaidRepository{}).Load(templateContract)
	if err != nil {
		t.Fatal(err)
	}
	tpl, ok := g.Templates["adapter"]
	if !ok || tpl.Capture != "adapter" || len(g.Templates) != 1 {
		t.Fatalf("templates = %+v", g.Templates)
	}
	if g.Nodes["adapter"] != "app/adapters/{adapter}/**" || !g.Edges["composition"]["adapter"] {
		t.Fatalf("template must stay a declared node until expanded: %+v", g)
	}
}

func TestLoad_TemplateWithGlobSeparator(t *testing.T) {
	md := "```mermaid\nflowchart TD\n  %% config globSeparator \".\"\n" +
		`  adapter["app.adapters.{adapter}.&ast;&ast;"]` + "\n```\n"
	g, err := (&MermaidRepository{}).Load(md)
	if err != nil {
		t.Fatal(err)
	}
	if got := g.Templates["adapter"].Instantiate("storage"); got != "app/adapters/storage/**" {
		t.Fatalf("instance glob = %q", got)
	}
}

func TestLoad_RejectsMalformedTemplates(t *testing.T) {
	cases := map[string]string{
		"two captures":         `  a["x/{p}/{q}/&ast;&ast;"]`,
		"wildcard before":      `  a["x/&ast;/{p}/&ast;&ast;"]`,
		"invalid capture name": `  a["x/{p-q}/&ast;&ast;"]`,
	}
	for name, line := range cases {
		_, err := (&MermaidRepository{}).Load("```mermaid\nflowchart TD\n" + line + "\n```\n")
		var pe *port.ParseError
		if !errors.As(err, &pe) || pe.Line != 3 || !strings.Contains(pe.Msg, `node "a"`) {
			t.Errorf("%s: want a line-3 parse error naming the node, got %v", name, err)
		}
	}
}

func TestLoad_RejectsTemplateInNamespaceMode(t *testing.T) {
	md := "```mermaid\nflowchart TD\n  %% config namespaceMode \"true\"\n" +
		`  a["MyApp/{svc}"]` + "\n```\n"
	_, err := (&MermaidRepository{}).Load(md)
	if err == nil || !strings.Contains(err.Error(), "not supported in namespaceMode") {
		t.Fatalf("want a namespaceMode error, got %v", err)
	}
}

func TestLoad_RefusesTemplateSelfEdge(t *testing.T) {
	md := "```mermaid\nflowchart TD\n" +
		`  adapter["app/adapters/{adapter}/&ast;&ast;"]` + "\n  adapter --> adapter\n```\n"
	_, err := (&MermaidRepository{}).Load(md)
	if err == nil || !strings.Contains(err.Error(), "edge references same node on both sides: adapter → adapter") {
		t.Fatalf("want the self-edge error, got %v", err)
	}
}

// Restyle styles a template as the single box it renders as, and keeps its
// label verbatim.
func TestRestyle_KeepsTemplateAsOneNode(t *testing.T) {
	out, err := (&MermaidRepository{}).Restyle(templateContract, port.GraphSaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `adapter["app/adapters/{adapter}/&ast;&ast;"]:::endophobic`) {
		t.Fatalf("template label changed:\n%s", out)
	}
	if !strings.Contains(out, "style adapter stroke:") || !strings.Contains(out, "linkStyle 0 ") || !strings.Contains(out, "linkStyle 1 ") {
		t.Fatalf("template not styled as one node with two links:\n%s", out)
	}
}
