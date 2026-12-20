# RepoAnatomy

**RepoAnatomy** is an Antigravity plugin that turns large, unfamiliar codebases into textbook-grade deep-dive guides calibrated to the reader's current background knowledge.

## Architecture

1. **Phase 0 — Deterministic Static Scan (`bin/repo-anatomy-cli scan`)**: Pure Go + `go-tree-sitter` binary extracts file topology (separating production vs. test files and discovering README/ADR/schema docs), manifests, multi-language AST symbols with signatures/imports, internal dependency hubs, external library usage sites, and Git churn/co-change/architectural commit signals into disk checkpoints outside the target repository.
2. **Phase 1 — Recon (`workflow_recon.py`)**: Identifies core constraints, system boundaries, 80/20 module tiers (`core` / `pattern` / `peripheral`), required domain/library prerequisites, and 3–5 representative execution scenarios.
3. **Phase 2 — Reader Calibration (`ask_question`)**: Interactive familiarity check (with zero-base skip), 2–4 targeted calibration mini-quiz questions, and reading-goal selection saved as an independent `reader_profile.json`.
4. **Phase 3 — Parallel Deep Dive (`workflow_deep_dive.py`)**: Fans out module anatomists, E2E execution tracers, and reader-tailored domain/library researchers extracting surgical verbatim code excerpts, Naive-vs-Actual rationale, worked concrete inputs, and extension/debugging seams into per-task disk checkpoints (`*.md` + `*.meta.json` sidecars) followed by an automatic citation verification & repair gate.
5. **Phase 4–5 — Blueprint, Fresh-Context Synthesis, Deterministic Lint, Dual-Lens Audit & Book Render (`workflow_synthesize.py`)**:
   - Locks a master Book Blueprint (`04_blueprint.json`: exact outline, Single-Source-of-Truth mechanism ownership, fact-retention checklist, terminology glossary, running example, and required code excerpts/visuals).
   - Writes all 5 chapters in fresh per-chapter contexts (auto-splitting dense Chapter 4s to prevent tail compression) grounded in real verbatim code excerpts and a deterministic Published Section & Symbol Registry.
   - Verifies deterministically via `fix-markdown`, `verify-citations`, and `lint-guide` (catching broken/phantom section back-references, raw LaTeX, Mermaid syntax traps, leaked scaffolding, missing code excerpts, and readability walls).
   - Runs a parallel Dual-Lens Audit (Grounded Fidelity Verifier + Fresh-Context Blind Persona Auditor) with targeted parallel per-chapter revisions and a final Copy-Edit Polish pass, then renders an interactive, searchable, code-synced `BOOK.html` via `repo-anatomy-cli render-book`.

## Installation

### Prebuilt Release (Linux / macOS / Windows)

Download the archive for your platform from [Releases](https://git.yunizun.org/yunizun/repo-anatomy/releases) (or the [GitHub mirror](https://github.com/yunizun/repo-anatomy/releases)) and extract the `repo-anatomy` directory into `~/.gemini/config/plugins/`:

```bash
# Linux / macOS
tar -xzf repo-anatomy-<version>-<os>-<arch>.tar.gz -C ~/.gemini/config/plugins/
```

On Windows, extract `repo-anatomy-<version>-windows-amd64.zip` into `%USERPROFILE%\.gemini\config\plugins\`.

### Building from Source

```bash
go build -o bin/repo-anatomy-cli ./cmd/repo-anatomy-cli
go test ./...
```

## Checkpoint Layout

All analysis artifacts are written outside the target repository (read-only guarantee):

```text
~/.gemini/antigravity/repo-anatomy/<repo-slug>-<commit-short>/
├── meta.json
├── analysis/                  # Profile-independent code dissection (reusable)
│   ├── 00_static/*.json
│   ├── 01_recon.json
│   ├── 03_modules/*.md        # (+ *.meta.json sidecars)
│   └── 03_traces/*.md         # (+ *.meta.json sidecars)
└── profiles/<profile-id>/     # Swappable reader profile + tailored guide
    ├── reader_profile.json
    ├── 03_prereqs/*.md        # (+ *.meta.json sidecars)
    ├── 04_blueprint.json      # Master book contract (outline, ownership, glossary)
    ├── 04_guide/
    │   ├── BOOK.html
    │   ├── GUIDE.md
    │   └── chapters/*.md
    └── 05_audit_log.json
```

## License

Licensed under the [Apache 2.0-NC License](./LICENSE).
