# Baft Manual: Working in Baft-Tracked Code

If you are editing code in a repository containing a contract file, this guide explains how the architecture is enforced and how to work with it.

**Local command:** `baft manual`

A contract file is an **executable architecture contract**. It defines which files belong to which architectural nodes and which nodes are allowed to import each other. It serves as both live documentation and automated enforcement.

---

## 🤖 AI Agent Fast Path

When modifying code in a Baft-tracked repository, follow these steps to avoid violations:

1. **Identify the Contract:** Find the nearest contract file tracking the file you are editing.
2. **Map the Source:** Match the source file's path against the node globs in the Mermaid diagram. A glob with a `{name}` segment is a template: each folder in that position is its own node.
3. **Map the Target:** For every internal import, identify which node the target file belongs to.
4. **Verify the Edge:** The import is allowed ONLY if:
   - The source and target are in the same node (and the node is NOT marked `:::endophobic`).
   - There is an explicit edge in the diagram: `sourceNode --> targetNode`.
5. **Resolve Violations:** If an import is forbidden:
   - **Move the file** to a node that already has the required dependency.
   - **Add the edge** to the contract file if the architecture should be updated.
   - **Refactor** to use an allowed intermediary.
6. **Verify:** Run `baft check` before submitting changes.

---

## Understanding Contract Files

### Core Concepts

- **Capsule:** A supported project root (identified by a manifest like `go.mod` or `package.json`).
- **Nodes:** Groups of files defined by glob patterns.
- **Edges:** Arrows (`-->`) that define allowed import directions.
- **Endophobicity:** A modifier (`:::endophobic`) that forbids files within the same node from importing each other.

### Minimal Example

```mermaid
flowchart TD
  api["internal/api"]
  usecase["internal/usecase"]:::endophobic
  domain["internal/domain"]
  infra["internal/infra"]

  api --> usecase
  usecase --> domain
  usecase --> infra
  infra --> domain
```

**What this means:**

- Files in `api` may import `usecase`.
- Files in `usecase` may import `domain` and `infra`, but **cannot** import other files in `usecase`.
- Files in `infra` may import `domain`.

### Format & Syntax

- **Mermaid Block:** Exactly one fenced `mermaid` block is parsed; a second one is a parse error. Its header may be `flowchart <direction>` or `graph <direction>`.
- **Comments:** Use `%%` for comments inside the Mermaid block. Full-line comments are allowed, and inline comments are allowed after node or edge declarations. `%%` inside quoted labels stays part of the label.
- **Escaping:** Write every asterisk (`*`) inside a label as `&ast;` — a raw one is a parse error.
- **Constraints:** `subgraph` syntax is not supported, and so is any link that does not point one way: `---`, `===`, `~~~`, `--o`, `--x` and `<-->` are rejected by name. `flowchart`/`graph` headers and `classDef`/`style`/`linkStyle` lines are tolerated and ignored.
- **Generated styling:** `dump` and `restyle` append a generated Mermaid notice plus `style` and `linkStyle` lines after the node and edge declarations. `--color-palette` picks the palette and defaults to `vibrant`, so plain `baft dump .` and `baft restyle .` both write that tail. Treat it as machine-managed: regenerate it with `baft restyle` or by formatting the file with Baft in your IDE, not by editing it manually. `vibrant`, `muted`, and `mono` define 16 canonical colors; graphs with more than 16 nodes reuse colors in deterministic node order. `--color-palette none` skips palette coloring and only emits dashed styling for `:::endophobic` nodes.

### Node Definitions

**Syntax:** `nodeId["path/to/dir"]` or `nodeId["path/to/dir/&ast;&ast;"]` (directory-shaped), or `nodeId["path/file.go"]` (file-shaped).

- **Specificity:** The most specific match wins. File-shaped globs take precedence over directory-shaped globs.
- **Coverage:** Every tracked file must match at least one node. Unmatched files are reported as `no-node` violations.
- **Directory semantics:** `path/to/dir` claims files directly in that directory. `path/to/dir/**` claims the whole subtree rooted there.
- **Custom separator:** `%% config globSeparator "."` lets you write globs with dots instead of slashes (useful for Kotlin/Java/Python). The `%%` wrapper prevents Mermaid preview errors.
- **Namespace mode:** `%% config namespaceMode "true"` matches imports against the namespace each file declares instead of its path — for C#, Java, and Kotlin, where the `using`/`import` string is a namespace. Nodes are then written as namespaces (`api["MyApp.Api"]`) and claim the whole namespace subtree. Do not combine it with `globSeparator "."`.
- **Language Support:**
  - **TypeScript, Dart, Zig:** Support both file-shaped and directory-shaped nodes.
  - **Go, C#, Java, Kotlin, Python, Rust:** Support directory-shaped nodes only. Using a file-shaped node (e.g., `handler["path/handler.go"]`) in these languages produces a `file-glob-unsupported` error.

### Template Nodes

**Syntax:** `adapter["app/adapters/{adapter}/&ast;&ast;"]` — a node glob with one segment written as `{name}`.

A template stands for a family of sibling folders that may each import freely within themselves but never from each other, such as the adapters of a hexagonal app.

- **Expansion:** `check` turns the template into one ordinary node per folder in the capture position that holds a tracked file that the instance glob claims. A new folder is covered without a contract change.
- **Edges:** written once, at template level. `adapter --> domain` lets every instance import `domain`; `composition --> adapter` lets `composition` import every instance. No edge joins two instances, so a sibling import is `import-not-allowed`. There is no syntax for one instance, and `adapter --> adapter` is refused as a self-edge. If one folder needs an edge of its own, move it out of the family and give it an ordinary node.
- **Classes:** `:::endophobic` on a template applies to each instance.
- **Diagnostics** name an instance as `<template> {<capture>=<folder>}`, e.g. `(adapter {adapter=storage}) → app/adapters/email/calls.ts (adapter {adapter=email}) — relation not allowed`.
- **Every other rule is unchanged**, applied to the expanded nodes: specificity, `no-node`, `node-overlap`, `duplicate-node-glob` and cycles. A file-shaped node such as `app/adapters/storage/&ast;.test.ts` still beats the instance that contains it; a directory node inside an instance's folder is a `node-overlap`.
- **Limits:** one capture per glob, written as a whole segment, after literal segments only (`contexts/{ctx}/domain/&ast;&ast;` is fine, `&ast;/{x}` is not). Braces that are not a whole segment stay literal. Not available with `namespaceMode`. Malformed templates are `contract-load-error`s.
- **Tooling:** `restyle` styles a template as the single box it renders as. `dump` amends at template level: an edge one instance needs is added for the whole family (`adapter --> ports`). It writes nothing and reports `template-amend-unsupported` when the code needs an import between two instances, or edges that only form a cycle once they apply to every instance.

### Ignoring Files with `.baftignore`

If some files should be completely invisible to Baft (e.g., generated code, build artifacts, or temporary files), use a `.baftignore` file.

- **Syntax:** Uses standard `.gitignore` syntax (including negations with `!`).
- **Precedence:** `.baftignore` files are processed alongside `.gitignore`. If both exist at the same level, `.baftignore` takes precedence.
- **Hierarchy:** Like git, `.baftignore` files can be nested. A `.baftignore` in a subdirectory applies to that directory and its children.
- **Use Case:** Use this to exempt files that are not part of your architectural design. 
- **No inline suppression:** Baft intentionally does not support inline suppression comments (e.g. `// baft:ignore`) inside source files to keep architecture visibility centralized.

### Edges & Rules

**Syntax:** `nodeA --> nodeB`

- **Directional:** `A --> B` allows A to import B, but not vice versa.
- **Non-Transitive:** `A --> B --> C` does **not** imply `A --> C`.
- **Self-Imports:** Allowed by default unless the node is `:::endophobic`.
- **Fan-out and fan-in:** `A --> B & C` and `A & B --> C` expand to one edge per pair.
- **Tolerated:** `A -.-> B` (dotted) allows the import but reports it as a warning instead of failing the check — the phase-in path for a legacy repo.
- **Decoration:** `-->` and `==>` mean the same thing; edge labels (`A -->|reads| B`, `A -- reads --> B`) and trailing `;` are discarded.

---

## Advanced Workflow

### Nested Capsules (Bounded Contexts)

A child directory with its own contract file is treated as an independent bounded context.

**Child Scope:**

- Only evaluates imports where both source and target are within the child directory.
- Cannot reference sibling directories (e.g., `../sibling/**` is forbidden).

**Parent Scope:**

- The parent contract can treat child directories as nodes (e.g., `auth["auth/&ast;&ast;"]`).
- The parent tracks edges _between_ children (e.g., `billing --> auth`).
- The parent does not check for unmatched files inside children; that is the child's responsibility.

### Handling Violations

Every diagnostic carries a rule id, printed in brackets by the text reporter and in the `rule` field of `--reporter=json`.

Source-level violations — the code broke the contract:

| Rule                   | Meaning                                                                | Fix                                                        |
| ---------------------- | ---------------------------------------------------------------------- | ---------------------------------------------------------- |
| `import-not-allowed`   | `src → dst` has no edge in the contract                                | Add the edge, move the file, or route through an allowed node |
| `endophobic`           | Two files in the same `:::endophobic` node import each other           | Extract the shared code into a node both may import        |
| `no-node`              | A tracked file matches no node glob                                    | Widen a glob or add a node that claims the file            |
| `import-no-node`       | The import target is tracked but matches no node glob                  | Same, for the target's directory                           |
| `import-resolve-error` | The language adapter failed while resolving the import target          | Not a contract problem — report it as a Baft bug            |

An import along a tolerated (`-.->`) edge is reported as an `import-tolerated` warning instead: it never fails `check`.

Contract-level errors — the contract itself is wrong. These are reported against `BAFT.md`, not against source files:

| Rule                           | Meaning                                                              |
| ------------------------------ | -------------------------------------------------------------------- |
| `contract-load-error`          | The contract could not be read or parsed into a usable graph         |
| `empty-node-glob`              | A node declares an empty glob                                        |
| `invalid-node-glob`            | A node glob is malformed — escaping the capsule with `..`, and so on |
| `duplicate-node-glob`          | Two nodes claim the same glob                                        |
| `node-overlap`                 | Two node globs both match the same file                              |
| `undefined-edge-node`          | An edge names a node that is never declared                          |
| `circular-dependency`          | The declared edges form a cycle                                      |
| `file-glob-unsupported`        | A file-shaped node in a language that only supports directory nodes  |
| `namespace-mode-no-namespaces` | `namespaceMode` is on but no scanned file declares a namespace       |

**Exit codes:** `0` no violations, `1` violations or a run error, `2` a usage error such as an unknown flag or language.

**Color:** the text reporter emits ANSI color only when stdout is a terminal and `NO_COLOR` is unset, so `baft check > report.txt` stays plain.

### Refreshing a Contract

`baft dump` writes a fresh contract for a capsule that has none (`[new] BAFT.md (…)`), but **amends** one that already exists: it adds the nodes and edges needed to make current imports legal and prints `[amended] BAFT.md (+N nodes, +N edges)`. Amending widens the architecture, so run `baft dump --dry-run` first to see what would be added without writing, and review the diff before committing.

## Styling Workflow

- **`baft dump`** writes a styled contract; `--color-palette <name>` only picks the palette, and never changes which nodes and edges are discovered.
- **`baft restyle`** rewrites the generated Mermaid styling block for every contract file under the selected root. Every other byte is kept verbatim: prose, headings, the flowchart direction, `%%` comments, node and edge lines, and inline semantic classes such as `:::endophobic`. The rewritten styling block starts with a Mermaid `%%` notice marking it as generated.
- **`baft restyle --stdin --path <file> --color-palette <name>`** restyles one in-memory contract from stdin and writes the result to stdout. Editor integrations use this mode for the VS Code contract formatter invoked through `Format Document`, the VS Code `Baft: Restyle Contract` command, opt-in VS Code format on save, and IntelliJ Reformat Code so only the active contract changes.
- **Edge colors:** Each edge is styled with the same stroke color as its source node.
- **Endophobic nodes:** `:::endophobic` remains the semantic marker in the contract. Generated styling renders those nodes with a dashed stroke rather than a generated Mermaid class.

---

## Agent Guardrails

- **No Implicit Edges:** Do not add imports just because they compile; check the contract.
- **Claim New Files:** Ensure every new file is covered by a node glob.
- **Scope Respect:** Authorize sibling imports in the **parent** contract, never the child.
- **Atomic Updates:** Update the contract file in the same commit as the code changes that require it.
- **Dump Widens:** `baft dump` amends an existing contract by allowing every import it currently forbids. Never run it to "refresh" a contract; use `baft dump --dry-run` and fix the import instead.
- **Final Check:** Always run `baft check` before finishing.
