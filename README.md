# RepoAnatomy

**RepoAnatomy** is an Antigravity plugin that turns large, unfamiliar codebases into textbook-grade deep-dive guides calibrated to the reader's current background knowledge.

## Architecture

1. **Phase 0 — Deterministic Static Scan (`bin/repo-anatomy-cli scan`)**: Pure Go + `go-tree-sitter` binary extracts file topology, manifests, multi-language AST symbols/imports, internal dependency hubs, external library usage sites, and Git churn/co-change signals into disk checkpoints outside the target repository.
2. **Phase 1 — Recon (`workflow_recon.py`)**: Identifies system boundaries, 80/20 module tiers (`core` / `pattern` / `peripheral`), required domain/library prerequisites, and 3–5 representative execution scenarios.
3. **Phase 2 — Reader Calibration (`ask_question`)**: Interactive familiarity check (with zero-base skip), 2–4 targeted calibration mini-quiz questions, and reading-goal selection saved as an independent `reader_profile.json`.
4. **Phase 3 — Parallel Deep Dive (`workflow_deep_dive.py`)**: Fans out module anatomists, E2E execution tracers, and reader-tailored domain/library researchers with per-task disk checkpoints and fault isolation.
5. **Phase 4–5 — Textbook Synthesis, Markdown/Citation Verification, Blind Audit & Book Render (`workflow_synthesize.py`)**: Compiles a 5-chapter technical book (`chapters/` + combined `GUIDE.md`), normalizes CommonMark emphasis via `repo-anatomy-cli fix-markdown`, verifies every `file:line` citation via `repo-anatomy-cli verify-citations`, runs a fresh-context blind persona audit (`repo-anatomy-auditor`) with up to 2 targeted revision loops, and renders an interactive 3-pane code-synced `BOOK.html` via `repo-anatomy-cli render-book`.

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
│   ├── 03_modules/*.md
│   └── 03_traces/*.md
└── profiles/<profile-id>/     # Swappable reader profile + tailored guide
    ├── reader_profile.json
    ├── 03_prereqs/*.md
    ├── 04_guide/
    │   ├── BOOK.html
    │   ├── GUIDE.md
    │   └── chapters/*.md
    └── 05_audit_log.json
```

## License

Licensed under the [Apache License, Version 2.0](./LICENSE).
