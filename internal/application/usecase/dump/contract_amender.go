package dump

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dariushalipour/baft/internal/application/service"
	"github.com/dariushalipour/baft/internal/application/usecase/check"
	"github.com/dariushalipour/baft/internal/domain/graph"
	"github.com/dariushalipour/baft/internal/port"
)

// amendContract widens an existing contract so that it allows the imports the
// code actually has. It returns nil when nothing had to be added.
func amendContract(cc capsuleCtx, contractPath string, declared *graph.Graph, cfg draftConfig) (*AmendDiff, error) {
	validation := check.ValidateContract(cc.fsys, cc.lang, contractPath, declared)
	if len(validation.Errors) > 0 {
		return nil, &contractError{
			contractPath: contractPath,
			kind:         contractValidationKind(validation.Errors),
			message:      summarizeContractValidationErrors(validation.Errors),
			cycleGroups:  validation.Cycles,
		}
	}

	updated, diff, err := applyCheckAmendments(cc, contractPath, declared, cfg)
	if err != nil || diff == nil {
		return nil, err
	}
	content := cc.repo.Save(updated, cfg.saveOpts)
	if err := cc.fsys.WriteFile(contractPath, []byte(content), 0o644); err != nil {
		return nil, err
	}
	return diff, nil
}

func applyCheckAmendments(cc capsuleCtx, contractPath string, declared *graph.Graph, cfg draftConfig) (*graph.Graph, *AmendDiff, error) {
	res, err := check.RunCapsule(cc.fsys, cc.rootDir, cc.capsule, cc.lang, cc.repo, cc.nestedDirs)
	if err != nil || res == nil || len(res.Violations) == 0 {
		return nil, nil, err
	}

	// check reports against the expanded contract, so violations are resolved
	// against it too. Template ids stay reserved so no new node can take one.
	expanded := check.ExpandContract(cc.fsys, cc.lang, contractPath, declared)
	contractDir := filepath.Dir(contractPath)
	nodes := cloneNodes(expanded.Nodes)
	for id := range declared.Templates {
		nodes[id] = declared.Nodes[id]
	}
	edges := cloneEdges(expanded.Edges)

	for _, violation := range res.Violations {
		switch violation.Rule {
		case "no-node":
			err = applyNoNodeViolation(nodes, cc, contractDir, violation, cfg)
		case "import-no-node", "import-not-allowed":
			err = ensureEdgeForImport(nodes, edges, cc, contractDir, violation, cfg)
		}
		if err != nil {
			return nil, nil, err
		}
	}

	if len(declared.Templates) > 0 {
		perInstance := graph.NewGraph(nodes, edges, nil, nil)
		perInstance.Tolerated = expanded.Tolerated
		var siblings []string
		nodes, edges, siblings = foldInstances(declared, expanded, nodes, edges)
		if len(siblings) > 0 {
			return nil, nil, templateAmendError(contractPath, "the code needs "+strings.Join(siblings, ", ")+
				", but no edge can join two instances of one template node; remove the import, or move a folder out of the family and give it its own node")
		}
		if err := familyCycleError(contractPath, declared, perInstance, nodes, edges); err != nil {
			return nil, nil, err
		}
	}

	diff := amendDiff(declared, nodes, edges)
	if diff == nil {
		return nil, nil, nil
	}

	updated := graph.NewGraph(nodes, edges, appendOrder(declared.NodeOrder, nodeKeys(nodes)), appendOrder(declared.EdgeOrder, edgeKeys(edges)))
	updated.NodeDisplays = cloneNodes(declared.NodeDisplays)
	updated.NamespaceMode = declared.NamespaceMode
	updated.GlobSeparator = declared.GlobSeparator
	updated.Classes = cloneClasses(declared.Classes)
	updated.Tolerated = declared.Tolerated
	if !cc.lang.SupportsFileGlobs() {
		for id, glob := range updated.Nodes {
			if _, ok := updated.NodeDisplays[id]; !ok {
				updated.NodeDisplays[id] = glob
			}
		}
	}
	nameGraphNodes(updated, keySet(declared.Nodes))
	return updated, diff, nil
}

// foldInstances restates an amendment worked out on the expanded contract in
// terms of the contract as declared. A contract cannot name one instance, so
// whatever an instance needs is granted to its whole family: its edges move to
// its template. An edge between two instances of one template has no such
// form, since it would be the template's self-edge; those are returned in
// siblings, named by glob.
func foldInstances(declared, expanded *graph.Graph, nodes map[string]string, edges map[string]map[string]bool) (map[string]string, map[string]map[string]bool, []string) {
	fold := func(id string) string {
		if template, ok := expanded.InstanceOf[id]; ok {
			return template
		}
		return id
	}
	foldedNodes := make(map[string]string, len(nodes))
	for id, glob := range nodes {
		if fold(id) == id {
			foldedNodes[id] = glob
		}
	}
	// A template without instances has no expanded edges to fold back.
	foldedEdges := cloneEdges(declared.Edges)
	var siblings []string
	for src, dsts := range edges {
		for dst := range dsts {
			s, d := fold(src), fold(dst)
			if s == d {
				siblings = append(siblings, nodes[src]+" --> "+nodes[dst])
				continue
			}
			if foldedEdges[s] == nil {
				foldedEdges[s] = map[string]bool{}
			}
			foldedEdges[s][d] = true
		}
	}
	sort.Strings(siblings)
	return foldedNodes, foldedEdges, siblings
}

// familyCycleError refuses an amendment that is acyclic folder by folder but
// cyclic once each edge applies to a whole family: one instance imports a node
// that imports another instance.
func familyCycleError(contractPath string, declared, perInstance *graph.Graph, nodes map[string]string, edges map[string]map[string]bool) error {
	folded := graph.NewGraph(nodes, edges, nil, nil)
	folded.Tolerated = declared.Tolerated
	cycles := check.Cycles(folded)
	if len(cycles) == 0 || len(check.Cycles(perInstance)) > 0 {
		return nil
	}
	globs := make([]string, len(cycles[0]))
	for i, id := range cycles[0] {
		globs[i] = nodes[id]
	}
	return templateAmendError(contractPath, "an edge of a template node applies to every instance, and the edges the code needs would then form a cycle: "+
		strings.Join(globs, " → ")+"; move the folder that differs out of the family and give it its own node")
}

// templateAmendError reports an amendment no template contract can express.
// Nothing is written.
func templateAmendError(contractPath, message string) error {
	return &contractError{contractPath: contractPath, kind: "template-amend-unsupported", message: message}
}

// amendDiff reports what the amendment added, or nil when it added nothing. It
// names nodes by their glob, which is what the user reads, not by the mermaid
// identifier the contract file carries.
func amendDiff(current *graph.Graph, nodes map[string]string, edges map[string]map[string]bool) *AmendDiff {
	var diff AmendDiff
	for id, glob := range nodes {
		if _, ok := current.Nodes[id]; !ok {
			diff.Nodes = append(diff.Nodes, glob)
		}
	}
	for src, dsts := range edges {
		for dst := range dsts {
			if !current.Edges[src][dst] {
				diff.Edges = append(diff.Edges, nodes[src]+" --> "+nodes[dst])
			}
		}
	}
	if len(diff.Nodes) == 0 && len(diff.Edges) == 0 {
		return nil
	}
	sort.Strings(diff.Nodes)
	sort.Strings(diff.Edges)
	return &diff
}

func ensureEdgeForImport(nodes map[string]string, edges map[string]map[string]bool, cc capsuleCtx, contractDir string, violation port.Violation, cfg draftConfig) error {
	srcID, err := ensureNodeForFile(nodes, cc, contractDir, violation.File, cfg, false)
	if err != nil {
		return err
	}
	dstID, err := ensureNodeForImportTarget(nodes, cc, contractDir, violation, cfg)
	if err != nil {
		return err
	}
	if srcID == "" || dstID == "" || srcID == dstID {
		return nil
	}
	if edges[srcID] == nil {
		edges[srcID] = map[string]bool{}
	}
	edges[srcID][dstID] = true
	return nil
}

func applyNoNodeViolation(nodes map[string]string, cc capsuleCtx, contractDir string, violation port.Violation, cfg draftConfig) error {
	if service.TrackingScope(cc.fsys, violation.File, cc.capsule.Dir) != contractDir {
		return nil
	}
	if _, err := cc.lang.ParseImports(cc.fsys, violation.File); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	_, err := ensureNodeForFile(nodes, cc, contractDir, violation.File, cfg, false)
	return err
}

func ensureNodeForImportTarget(nodes map[string]string, cc capsuleCtx, contractDir string, violation port.Violation, cfg draftConfig) (string, error) {
	spec, err := importSpecForViolation(cc.lang, cc.fsys, violation.File, violation.Line, violation.Column)
	if err != nil || spec == nil {
		return "", err
	}
	fileRel, err := filepath.Rel(cc.capsule.Dir, violation.File)
	if err != nil {
		return "", err
	}
	targetPath, internal := cc.lang.ResolveInternalTarget(cc.fsys, *spec, cc.capsule, filepath.ToSlash(fileRel))
	if !internal {
		return "", nil
	}
	targetAbs := targetPath
	if !filepath.IsAbs(targetAbs) {
		targetAbs = filepath.Join(cc.capsule.Dir, targetAbs)
	}
	targetAbs = filepath.Clean(targetAbs)
	if targetAbs != contractDir && !strings.HasPrefix(targetAbs, contractDir+string(filepath.Separator)) {
		if scopeDir := service.TrackingScope(cc.fsys, targetAbs, cc.capsule.Dir); scopeDir != contractDir {
			return ensureDirNode(nodes, contractDir, scopeDir)
		}
	}
	if cfg.namespaceMode && spec.Namespace != "" {
		return ensureExactNode(nodes, spec.Namespace, spec.Namespace), nil
	}
	return ensureNodeForFile(nodes, cc, contractDir, targetAbs, cfg, false)
}

// appendOrder keeps the user's declaration order for everything that survived
// and appends whatever the amendment added, sorted.
func appendOrder(existing []string, keys []string) []string {
	present := make(map[string]bool, len(keys))
	for _, key := range keys {
		present[key] = true
	}
	kept := make(map[string]bool, len(existing))
	order := make([]string, 0, len(keys))
	for _, key := range existing {
		if present[key] && !kept[key] {
			kept[key] = true
			order = append(order, key)
		}
	}
	added := make([]string, 0, len(keys)-len(order))
	for _, key := range keys {
		if !kept[key] {
			added = append(added, key)
		}
	}
	sort.Strings(added)
	return append(order, added...)
}

func keySet(nodes map[string]string) map[string]bool {
	keys := make(map[string]bool, len(nodes))
	for id := range nodes {
		keys[id] = true
	}
	return keys
}

func nodeKeys(nodes map[string]string) []string {
	keys := make([]string, 0, len(nodes))
	for id := range nodes {
		keys = append(keys, id)
	}
	return keys
}

func edgeKeys(edges map[string]map[string]bool) []string {
	keys := make([]string, 0, len(edges))
	for src, dsts := range edges {
		for dst := range dsts {
			keys = append(keys, src+"\t"+dst)
		}
	}
	return keys
}
