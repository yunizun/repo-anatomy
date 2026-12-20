"""Phase 4-5: Multi-Stage Technical Book Synthesis, Deterministic Verification, Dual-Lens Audit & Copy-Edit Polish.

Upgraded 4-Stage Editorial Architecture:
  Stage 1 — Book Architect (`04_blueprint.json`, checkpointed):
    Locks exact chapter/section outline tailored to `reading_goal` & `focus_area`,
    Single-Source-of-Truth mechanism ownership matrix, Phase 3 fact-retention
    checklist, canonical terminology glossary, running worked example, and
    required verbatim code excerpts + visuals BEFORE any prose is written.
  Stage 2 — Fresh-Context Per-Chapter Authors (checkpointed per chapter):
    Each chapter runs in its OWN clean context with `04_blueprint.json`, its
    assigned Phase 3 notes, real repo `read_file` access for verbatim 6-18 line
    code excerpts, and a deterministically extracted Published Section & Symbol
    Registry from earlier chapters. Large Chapter 4s (>= 6 sections or >= 4 core
    clusters) automatically split into two focused fresh-context authoring turns
    to prevent tail-end compression.
  Stage 3 — Deterministic Gate (`fix-markdown`, `verify-citations`, `lint-guide`)
    + Parallel Dual-Lens Audit:
    (a) Grounded Fidelity & Coverage Verifier (checks chapters against blueprint
        + Phase 3 notes for dropped invariants, distortions, ghost citations)
    (b) Fresh-Context Blind Persona Auditor (checks reader comprehension, code
        excerpts, worked examples, prose craft, scaffolding leaks, diagrams)
  Stage 4 — Parallel Fresh-Context Per-Chapter Revision + Final Copy-Edit Polish:
    Revises only affected chapters in parallel fresh contexts, then runs one
    lightweight Copy-Edit Polish pass for remaining `minor_issues` and craft
    warnings before final deterministic verification, `GUIDE.md` assembly, and
    interactive `BOOK.html` rendering.
"""

import json
import re
import subprocess
from pathlib import Path

run_dir = Path(args["run_dir"]).resolve()
repo_path = Path(args["repo_path"]).resolve()
profile_id = str(args.get("profile_id", "default"))
cli_bin = str(args["cli_bin"])
max_audit_rounds = int(args.get("max_audit_rounds", 2))
force = bool(args.get("force", False))
run_polish_pass = bool(args.get("polish_pass", True))
model_tier = args.get("model", "inherit")
analyst_type = args.get("analyst_type", "repo-anatomy-analyst")
auditor_type = args.get("auditor_type", "repo-anatomy-auditor")

meta = json.loads((run_dir / "meta.json").read_text(encoding="utf-8"))
recon = json.loads((run_dir / "analysis" / "01_recon.json").read_text(encoding="utf-8"))
profile_path = run_dir / "profiles" / profile_id / "reader_profile.json"
reader_profile = json.loads(profile_path.read_text(encoding="utf-8"))
language = reader_profile.get("language", "ko")
reading_goal = reader_profile.get("reading_goal", "full_deep_understanding")
focus_area = reader_profile.get("focus_area", "")

tree_stats_path = run_dir / "analysis" / "00_static" / "tree_stats.json"
tree_stats = json.loads(tree_stats_path.read_text(encoding="utf-8")) if tree_stats_path.exists() else {}

modules_dir = run_dir / "analysis" / "03_modules"
traces_dir = run_dir / "analysis" / "03_traces"
prereqs_dir = run_dir / "profiles" / profile_id / "03_prereqs"
profile_dir = run_dir / "profiles" / profile_id
blueprint_path = profile_dir / "04_blueprint.json"
guide_dir = profile_dir / "04_guide"
chapters_dir = guide_dir / "chapters"
audit_log_path = profile_dir / "05_audit_log.json"
chapters_dir.mkdir(parents=True, exist_ok=True)


CHAPTER_SPECS = [
    (
        "01_big_picture.md",
        "Chapter 1: Prologue & System Big Picture",
        "Open like a master technical author. Explain the problem this system solves and the 2-4 core constraints "
        "in PLAIN LANGUAGE calibrated to `reader_profile.json` (do NOT bombard a `none`-level reader with 20 undefined "
        "acronyms before Chapter 2). Present system boundaries, an uncluttered Mermaid architecture map (<= 12 nodes), "
        "ASCII budget/scale visuals where helpful, and an 80/20 reading guide in natural book prose (NO `[Core]`/`[Pattern]` tags).",
    ),
    (
        "02_prerequisites.md",
        "Chapter 2: Prerequisite Bridge (Concepts & Libraries)",
        "Build the exact mental models needed before tracing live code, connected directly to Chapter 1's constraints "
        "and threaded through the blueprint's running example. Strictly calibrate depth per topic (`none` = first principles "
        "+ concrete worked example/numeric table/decoded payload + 1 short repo excerpt; `concept` = runtime mechanics, "
        "lifecycle, gotchas + repo excerpt; `production` = ONLY distinctive repo conventions/traps). Never write robotic "
        "callbacks to the calibration quiz.",
    ),
    (
        "03_execution_traces.md",
        "Chapter 3: Living Execution Traces",
        "Walk every representative scenario end-to-end as a connected narrative journey using a CONCRETE sample input / "
        "wire payload / numeric state. Preserve 100% of real control flow, data transformations, branches, error exits, "
        "and tight symbol-anchored `file:line` citations. Include 1-2 surgical verbatim code excerpts (6-18 lines) per trace, "
        "decision tables for 4+ branches, and clean Mermaid `sequenceDiagram`s (NEVER wrap sequence messages in quotes; "
        "NEVER merge distinct trust boundaries like Browser and RP). Back-reference Chapter 2 concepts in one crisp phrase.",
    ),
    (
        "04_module_dissection.md",
        "Chapter 4: Deep Module Dissection & Design Rationale (Why)",
        "Dissect every core module down to its bones: key data structures, ownership/lifecycle, state transitions "
        "(`stateDiagram-v2` or ASCII memory/struct layouts where stateful/binary), invariants, exact formulas, subtle edge "
        "cases/pitfalls in GitHub callout boxes (`> [!WARNING]`, `> [!IMPORTANT]`), **1-3 verbatim 6-18 line annotated code "
        "excerpts per core module**, and Naive-Approach-vs-Actual-Design rationale (Why). For pattern modules, dissect ONE "
        "representative deeply (with a verbatim excerpt) and index siblings in a clean comparison table (no bloated `<br>•` cells). "
        "For peripheral modules, provide a compact index table. Use clean human headings (NO `[Core]`/`[Pattern]`/slug tags). "
        "Back-reference Chapters 2-3 accurately instead of repeating mechanisms.",
    ),
    (
        "05_modification_walkthrough.md",
        "Chapter 5: Practical Extension & Debugging Walkthrough",
        "Equip the reader to modify and debug the repo as if they wrote it. Provide concrete, ordered extension playbooks "
        "WITH copy-pasteable starter skeletons / config diffs and exact build/test commands, symptom-driven debugging runbooks "
        "WITH exact log strings / error codes / exception prefixes to grep for, and a symbol-anchored 'Where to Look First' "
        "lookup table with tight `file:line` ranges (no 400-line whole-file spans). Only back-reference symbols actually introduced in Ch 1-4.",
    ),
]

VALID_CHAPTER_NAMES = [fname for fname, _, _ in CHAPTER_SPECS]
VALID_CHAPTER_SET = set(VALID_CHAPTER_NAMES)


def list_md_files(directory: Path) -> list[str]:
    if not directory.exists():
        return []
    return [str(p) for p in sorted(directory.glob("*.md"))]


def normalize_chapter_name(raw: str) -> str:
    if not raw:
        return ""
    base = Path(raw.strip()).name
    if base in VALID_CHAPTER_SET:
        return base
    low = raw.strip().lower()
    for idx, fname in enumerate(VALID_CHAPTER_NAMES, start=1):
        stem = fname[:-3]
        if (
            stem in low
            or f"chapter {idx}" in low
            or f"ch {idx}" in low
            or f"ch{idx}" in low
            or f"{idx}장" in low
            or low.startswith(f"0{idx}")
        ):
            return fname
    return ""


def summarize_phase3_note(md_path: Path) -> dict:
    """Build a compact structured digest for the Book Architect (supports v2 sidecars & legacy v1 notes)."""
    meta_path = md_path.with_suffix(".meta.json")
    entry = {"path": str(md_path), "name": md_path.stem}
    if meta_path.exists():
        try:
            sidecar = json.loads(meta_path.read_text(encoding="utf-8"))
            entry.update(
                {
                    "kind": sidecar.get("kind", ""),
                    "key_takeaways": sidecar.get("key_takeaways", [])[:8],
                    "symbols_covered": sidecar.get("symbols_covered", [])[:25],
                    "must_keep_invariants": sidecar.get("must_keep_invariants", [])[:12],
                    "pivotal_excerpts": sidecar.get("pivotal_excerpts", [])[:5],
                    "extension_seams": sidecar.get("extension_seams", [])[:6],
                }
            )
            return entry
        except Exception:
            pass
    # Legacy fallback: extract headings + first lines directly from markdown.
    text = md_path.read_text(encoding="utf-8")
    lines = text.splitlines()
    headings = [ln.strip() for ln in lines if ln.lstrip().startswith("#")][:15]
    symbols = sorted(set(re.findall(r"`([A-Za-z_][A-Za-z0-9_.]*(?:\(\))?)`", text)))[:25]
    entry["headings"] = headings
    entry["sample_symbols"] = symbols
    entry["line_count"] = len(lines)
    entry["preview"] = "\n".join(lines[:18])
    return entry


def build_published_registry() -> dict:
    """Extract actual section numbers, headings, symbols, and closing lines from written chapters."""
    registry = {}
    re_sec = re.compile(r"^(#{2,3})\s+(\d+\.\d+)\b(.*)$")
    re_cite_range = re.compile(r"`([A-Za-z0-9_./\[\]()+@+-]+:\d+(?:-\d+)?)`")
    for fname in VALID_CHAPTER_NAMES:
        p = chapters_dir / fname
        if not p.exists():
            continue
        text = p.read_text(encoding="utf-8")
        lines = text.splitlines()
        sections = []
        cur_sec = None
        cur_buf: list[str] = []

        def flush():
            if cur_sec is None:
                return
            body = "\n".join(cur_buf)
            syms = sorted(set(re.findall(r"`([A-Za-z_][A-Za-z0-9_.]{2,})`", body)))[:30]
            sections.append({"id": cur_sec["id"], "heading": cur_sec["heading"], "symbols": syms})

        # Track file:start-end spans adjacent to non-mermaid fenced code blocks so later chapters don't re-quote identical snippets.
        excerpted_ranges: list[str] = []
        in_fence = False
        for i, ln in enumerate(lines):
            stripped = ln.strip()
            if stripped.startswith("```"):
                if not in_fence and not stripped.lower().startswith("```mermaid"):
                    ctx_window = "\n".join(lines[max(0, i - 3) : min(len(lines), i + 2)])
                    for m in re_cite_range.findall(ctx_window):
                        if m not in excerpted_ranges:
                            excerpted_ranges.append(m)
                in_fence = not in_fence
                continue
            if in_fence:
                continue
            m = re_sec.match(stripped)
            if m:
                flush()
                cur_sec = {"id": m.group(2), "heading": (m.group(2) + m.group(3)).strip()}
                cur_buf = []
            elif cur_sec is not None:
                cur_buf.append(ln)
        flush()

        non_empty = [ln.strip() for ln in lines if ln.strip() and not ln.strip().startswith("```")]
        registry[fname] = {
            "title": next((ln.strip() for ln in lines if ln.startswith("# ")), ""),
            "sections": sections,
            "excerpted_code_spans": excerpted_ranges[:25],
            "closing_lines": non_empty[-3:] if non_empty else [],
        }
    return registry


BLUEPRINT_SCHEMA = {
    "type": "object",
    "required": [
        "book_title",
        "running_example",
        "voice_and_style_rules",
        "terminology_glossary",
        "mechanism_ownership",
        "chapters",
    ],
    "properties": {
        "book_title": {"type": "string"},
        "running_example": {"type": "string"},
        "voice_and_style_rules": {"type": "array", "items": {"type": "string"}},
        "terminology_glossary": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["term", "preferred_form", "first_defined_section"],
                "properties": {
                    "term": {"type": "string"},
                    "preferred_form": {"type": "string"},
                    "first_defined_section": {"type": "string"},
                    "avoid_forms": {"type": "array", "items": {"type": "string"}},
                },
            },
        },
        "mechanism_ownership": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["mechanism", "canonical_chapter", "canonical_section", "backref_chapters"],
                "properties": {
                    "mechanism": {"type": "string"},
                    "canonical_chapter": {"type": "string"},
                    "canonical_section": {"type": "string"},
                    "backref_chapters": {"type": "array", "items": {"type": "string"}},
                },
            },
        },
        "chapters": {
            "type": "array",
            "items": {
                "type": "object",
                "required": [
                    "chapter_file",
                    "title",
                    "goal_emphasis",
                    "sections",
                    "assigned_notes",
                    "must_keep_facts",
                    "required_code_excerpts",
                    "required_visuals",
                    "bridge_to_next",
                ],
                "properties": {
                    "chapter_file": {"type": "string"},
                    "title": {"type": "string"},
                    "goal_emphasis": {"type": "string"},
                    "sections": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "required": ["id", "heading", "summary"],
                            "properties": {
                                "id": {"type": "string"},
                                "heading": {"type": "string"},
                                "summary": {"type": "string"},
                            },
                        },
                    },
                    "assigned_notes": {"type": "array", "items": {"type": "string"}},
                    "must_keep_facts": {"type": "array", "items": {"type": "string"}},
                    "required_code_excerpts": {"type": "array", "items": {"type": "string"}},
                    "required_visuals": {"type": "array", "items": {"type": "string"}},
                    "bridge_to_next": {"type": "string"},
                },
            },
        },
    },
}

CHAPTER_SCHEMA = {
    "type": "object",
    "required": ["markdown"],
    "properties": {"markdown": {"type": "string"}},
}

AUDIT_SCHEMA = {
    "type": "object",
    "required": ["passed", "summary", "critical_issues", "minor_issues"],
    "properties": {
        "passed": {"type": "boolean"},
        "summary": {"type": "string"},
        "critical_issues": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["chapter_file", "category", "location", "problem", "fix_instruction"],
                "properties": {
                    "chapter_file": {"type": "string"},
                    "category": {
                        "type": "string",
                        "enum": [
                            "undefined_term",
                            "logic_jump",
                            "missing_element",
                            "density_violation",
                            "uncited_claim",
                            "readability_wall",
                            "weak_narrative_flow",
                            "redundant_repetition",
                            "broken_markdown",
                        ],
                    },
                    "location": {"type": "string"},
                    "problem": {"type": "string"},
                    "fix_instruction": {"type": "string"},
                },
            },
        },
        "minor_issues": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["chapter_file", "location", "suggestion"],
                "properties": {
                    "chapter_file": {"type": "string"},
                    "location": {"type": "string"},
                    "suggestion": {"type": "string"},
                },
            },
        },
    },
}

FIDELITY_SCHEMA = {
    "type": "object",
    "required": ["passed", "summary", "critical_issues", "minor_issues"],
    "properties": {
        "passed": {"type": "boolean"},
        "summary": {"type": "string"},
        "critical_issues": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["chapter_file", "category", "location", "problem", "fix_instruction"],
                "properties": {
                    "chapter_file": {"type": "string"},
                    "category": {
                        "type": "string",
                        "enum": [
                            "dropped_invariant",
                            "factual_distortion",
                            "ghost_citation",
                            "code_excerpt_mismatch",
                            "orphaned_ch5_symbol",
                        ],
                    },
                    "location": {"type": "string"},
                    "problem": {"type": "string"},
                    "fix_instruction": {"type": "string"},
                },
            },
        },
        "minor_issues": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["chapter_file", "location", "suggestion"],
                "properties": {
                    "chapter_file": {"type": "string"},
                    "location": {"type": "string"},
                    "suggestion": {"type": "string"},
                },
            },
        },
    },
}


def clean_stale_chapters() -> None:
    for p in chapters_dir.glob("*.md"):
        if p.name not in VALID_CHAPTER_SET:
            p.unlink()


total_fixed_md_spans = 0


def run_markdown_fixer() -> dict:
    global total_fixed_md_spans
    proc = subprocess.run(
        [cli_bin, "fix-markdown", str(chapters_dir)],
        capture_output=True,
        text=True,
        check=False,
    )
    if not proc.stdout.strip():
        return {
            "checked_docs": 0,
            "modified_docs": 0,
            "fixed_spans": 0,
            "remaining_broken_spans": 0,
            "error": proc.stderr.strip() or f"exit {proc.returncode}",
            "issues": [],
        }
    rep = json.loads(proc.stdout)
    total_fixed_md_spans += rep.get("fixed_spans", 0)
    return rep


def run_citation_verifier() -> dict:
    proc = subprocess.run(
        [cli_bin, "verify-citations", str(repo_path), str(chapters_dir), "--no-fail"],
        capture_output=True,
        text=True,
        check=False,
    )
    if not proc.stdout.strip():
        return {
            "checked_docs": 0,
            "total_citations": 0,
            "valid_citations": 0,
            "invalid_citations": 0,
            "error": proc.stderr.strip() or f"exit {proc.returncode}",
            "issues": [],
        }
    return json.loads(proc.stdout)


def run_guide_linter() -> dict:
    proc = subprocess.run(
        [cli_bin, "lint-guide", str(repo_path), str(chapters_dir), "--no-fail"],
        capture_output=True,
        text=True,
        check=False,
    )
    if not proc.stdout.strip():
        return {
            "checked_docs": 0,
            "error_count": 0,
            "warning_count": 0,
            "error": proc.stderr.strip() or f"exit {proc.returncode}",
            "issues": [],
        }
    return json.loads(proc.stdout)


def assemble_combined_guide(book_title: str = "") -> Path:
    title = f"# {book_title}" if book_title else f"# RepoAnatomy Guide — {meta.get('repo_slug', repo_path.name)}"
    header = (
        f"{title}\n\n"
        f"- **Repository**: `{repo_path}`\n"
        f"- **Commit**: `{meta.get('commit_short', 'nogit')}` ({meta.get('branch', '')})\n"
        f"- **Reader Profile**: `{profile_id}` (goal: `{reading_goal}`, "
        f"zero_base_skip: `{reader_profile.get('zero_base_skip', False)}`)\n\n"
        "## Chapters\n\n"
    )
    toc_lines = []
    bodies = []
    for fname, label, _ in CHAPTER_SPECS:
        p = chapters_dir / fname
        heading_label = label
        if p.exists():
            txt = p.read_text(encoding="utf-8").strip()
            first_h1 = next((ln[2:].strip() for ln in txt.splitlines() if ln.startswith("# ")), "")
            if first_h1:
                heading_label = first_h1
            bodies.append(txt)
        toc_lines.append(f"- [{heading_label}](./chapters/{fname})")
    combined = header + "\n".join(toc_lines) + "\n\n---\n\n" + "\n\n---\n\n".join(bodies) + "\n"
    out_path = guide_dir / "GUIDE.md"
    out_path.write_text(combined, encoding="utf-8")
    return out_path


def run_book_renderer() -> dict:
    proc = subprocess.run(
        [
            cli_bin,
            "render-book",
            str(repo_path),
            str(guide_dir),
            "--meta",
            str(run_dir / "meta.json"),
            "--profile",
            str(profile_path),
        ],
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0 or not proc.stdout.strip():
        return {"error": proc.stderr.strip() or f"exit {proc.returncode}"}
    return json.loads(proc.stdout)


COMMON_BOOK_CRAFT_RULES = f"""Book Craft & Depth Rules (ALL mandatory — write like *Crafting Interpreters*, *DDIA*, or *OSTEP*):
1. **100% Technical Depth & Zero Dropped Safety Facts**: Preserve every `must_keep_facts` invariant, exact formula, ownership rule, failure branch, and design trade-off assigned to this chapter.
2. **Show the Code & Work the Numbers**:
   - Embed **verbatim, surgical 6-18 line code excerpts** directly from `{repo_path}` (verify via `read_file` so every line is 100% verbatim and exact!) with brief inline comments highlighting the decisive lines. Never write an entire systems/architecture chapter with zero source code blocks, and NEVER re-quote an identical `file:start-end` code snippet already listed in `excerpted_code_spans` of an earlier chapter (back-reference it instead).
   - Ground non-trivial protocols, math, and state machines with concrete worked examples: when the repo speaks HTTP/REST/gRPC/JWT/OAuth/CLI, show at least 1-2 **real wire transcripts** (HTTP headers + body or decoded JWT Header+Payload JSON) alongside numeric walkthrough tables, byte-offset layouts, or compact ASCII anatomy/budget diagrams.
3. **Intellectual Tension First (Naive Approach -> Failure -> Actual Mechanism)**:
   - Before showing a clever trick or invariant guard, show what breaks if done naively.
   - Highlight real bugs, pitfalls, ABI hazards, and subtle invariants in GitHub-style callouts (`> [!WARNING]`, `> [!IMPORTANT]`, `> [!TIP]`) so they stand out visually.
4. **Crisp Prose Rhythm & Zero AI Scaffolding**:
   - Short breathing paragraphs (2-4 sentences, max 2 clauses per sentence). Turn 4+ branch conditionals into clean Markdown **decision tables** instead of 300-character run-on sentences.
   - Weave canonical glossary terms naturally into target-language grammar; NEVER bold-paste long multi-clause glossary labels verbatim mid-sentence.
   - In Chapter 1, briefly gloss any infra/systems jargon (e.g., `distroless`, `gRPC`, `세마포어`, `O(1) LRU`, `DAG`, `Graceful Shutdown`) on first mention if not known by the reader. In Chapter 5, close with a crisp 2-sentence wrap-up instead of ending abruptly on a `> **코드 근거**:` strip.
   - **NEVER** leak internal tags (`[Core]`, `[Pattern]`, `[Peripheral]`, `(80/20 Compression)`, kebab-case cluster IDs) in headings or prose.
   - **NEVER** repeat mechanical bookends (`"N장에서는 ~을 살펴보았다. 이제 ~할 차례다"`, `"기초 무기"`, formulaic `"X.Y N+1장으로 가는 다리"` ToC recaps) or verbatim quiz callbacks (`"이미 파악하고 계시므로"`).
   - Avoid literal translationese (`단일 비행`, `고팬인`, `유계 다중 패스`) and cliché intensifiers (`원천 차단`, `정면 돌파`, `흥미로운 점은`).
5. **Single Source of Truth & Accurate Cross-References**:
   - Follow `mechanism_ownership` in `04_blueprint.json`. Explain a mechanism deeply ONLY in its canonical chapter/section; in other chapters back-reference it in one crisp phrase (`X.Y절의 ...`) using ONLY section IDs and symbols verified to exist in `X.Y`.
6. **Tight, Symbol-Anchored Citations (Zero Ghost Citations)**:
   - Always use full repo-relative paths (`path/to/file.ext:start-end`), NEVER bare filenames (`models.go:10`). Pair citations with symbol names and keep ranges tight (<= 60-100 lines where possible; avoid > 150-line spans).
   - Never stuff >= 3 inline citations into one prose sentence. Collect multi-file citations in a clean subsection strip:
     `> **코드 근거**: `internal/foo/bar.go:10-38` (`RunEngine`), `internal/baz/qux.go:88-102` (`Guard`)` (use `> **Code Evidence**:` for English).
   - Every feature named in a `코드 근거` strip MUST actually be explained in the preceding subsection body.
7. **CommonMark, No-LaTeX & Mermaid Safety**:
   - **NO raw LaTeX `$...$`** (`BOOK.html` is offline-first without KaTeX). Use Unicode + inline code (`O(N²)`, `PTS × time_base`, `≈ 2³²`).
   - **CommonMark emphasis (Korean/Unicode)**: NEVER put punctuation right before closing `**`/`*`/`__` followed by a Korean particle, and never wrap inline code in `**`. Write `**저장 시 암호화**(Encryption at Rest)가`, `"**값**"을`, `` `VerifyJWT`가 ``.
   - **Mermaid**:
     - `flowchart`: quote node labels containing `()[]::`, use `<br/>` (NEVER `\n`), keep <= 12 focused nodes.
     - `sequenceDiagram` & `stateDiagram-v2`: **NEVER** wrap messages, `Note over`, `alt`/`loop`/`opt` headers, or transition labels in `"..."` (quotes render literally!). Keep distinct trust boundaries (`Browser` vs `RP`) separate.
     - **NEVER** put raw `<TypeName>` generics inside Mermaid blocks (write `AddComponent(RenderManager)` instead).
8. **Language**: Write all prose in `{language}` (keeping code identifiers, file paths, commands, and log/error strings verbatim). Strictly read-only on `{repo_path}`."""


prereq_files = list_md_files(prereqs_dir)
module_files = list_md_files(modules_dir)
trace_files = list_md_files(traces_dir)

clean_stale_chapters()

# =============================================================================
# STAGE 1: Book Architect (`04_blueprint.json`)
# =============================================================================
phase("Stage 1: Book Blueprint Architecture")

if blueprint_path.exists() and not force:
    log(f"Reusing existing blueprint checkpoint: {blueprint_path}")
    blueprint = json.loads(blueprint_path.read_text(encoding="utf-8"))
else:
    prereq_digests = [summarize_phase3_note(Path(p)) for p in prereq_files]
    module_digests = [summarize_phase3_note(Path(p)) for p in module_files]
    trace_digests = [summarize_phase3_note(Path(p)) for p in trace_files]

    architect_prompt = f"""You are the Lead Book Architect for RepoAnatomy. Design the complete master blueprint (`04_blueprint.json`) BEFORE any chapter prose is written so that 5 independent chapter authors write one seamless, cohesive technical book with ZERO cross-chapter repetition, ZERO dropped invariants, ZERO chapter-boundary mismatches, and ZERO scaffolding leakage.

Target repository: `{repo_path}`
Reader profile (`{profile_path}`):
```json
{json.dumps(reader_profile, ensure_ascii=False, indent=2)}
```
Recon overview:
```json
{json.dumps(recon, ensure_ascii=False, indent=2)}
```
Key docs & repo stats:
```json
{json.dumps({"prod_files": tree_stats.get("prod_files"), "prod_loc": tree_stats.get("prod_loc"), "key_docs": tree_stats.get("key_docs", [])[:15]}, ensure_ascii=False)}
```
Phase 3 Prerequisite note digests:
```json
{json.dumps(prereq_digests, ensure_ascii=False)}
```
Phase 3 Trace note digests:
```json
{json.dumps(trace_digests, ensure_ascii=False)}
```
Phase 3 Module note digests:
```json
{json.dumps(module_digests, ensure_ascii=False)}
```

Blueprint Requirements:
1. **Exact 5 Chapters** with `chapter_file` set to EXACTLY:
   `01_big_picture.md`, `02_prerequisites.md`, `03_execution_traces.md`, `04_module_dissection.md`, `05_modification_walkthrough.md`.
2. **Honor `reading_goal` (`{reading_goal}`) and `focus_area` (`{focus_area}`)**:
   - If `modify_specific_area`, allocate extra depth/playbooks to `{focus_area}` and keep unrelated peripheral modules ultra-compact.
   - If `architecture_overview`, emphasize system boundaries, data flow, and high-level trade-offs while keeping core invariants accurate.
   - If `full_deep_understanding`, give every core module full textbook depth.
3. **Numbered Human Book Titles & Sections**:
   - Prefix every chapter `title` with its chapter number matching `{language}` (`1장. ...`..`5장. ...` for `ko`; `Chapter 1. ...`..`Chapter 5. ...` for `en`) so H1 titles align cleanly with `1.1`..`5.4` H2 sections and in-book `N장` cross-references.
   - Give every section an exact `id` (`1.1`, `1.2`, ..., `5.4`) and clean human `heading` in `{language}` — NEVER include `[Core]`, `[Pattern]`, `[Peripheral]`, `80/20 Compression`, or kebab-case cluster slugs!
4. **Mechanism Ownership Matrix (Single Source of Truth)**:
   - Assign every recurring architectural mechanism (pipelines, crypto schemes, caches, pools, outboxes, schedulers, state machines) to ONE canonical `(canonical_chapter, canonical_section)` and list the other chapters under `backref_chapters`.
5. **Fact-Retention Checklist (`must_keep_facts`)**:
   - Pull EVERY critical invariant, memory/safety rule, exact formula, and failure edge case from `must_keep_invariants` / Phase 3 digests into its assigned chapter's `must_keep_facts` so nothing gets silently compressed away.
6. **Required Code Excerpts & Visuals (Non-Overlapping)**:
   - Assign concrete, NON-OVERLAPPING `file:start-end` verbatim excerpts (`required_code_excerpts`) across Chapters 2, 3, 4 (never assign the same `file:line` span to two chapters!), plus starter skeletons/config snippets and high-gotcha extension playbooks to Chapter 5.
   - When the repo speaks HTTP/REST/gRPC/JWT/OAuth/CLI, explicitly schedule at least 1-2 concrete wire transcripts or decoded payloads (e.g., HTTP request/response or decoded JWT Header+Payload JSON) in Chapters 2-3.
   - Assign focused diagrams (`required_visuals`): uncluttered architecture map (Ch 1), worked numeric/decoded tables & ASCII layouts (Ch 2), separate-participant sequence diagrams (Ch 3), and `stateDiagram-v2` / memory-layout visuals for stateful subsystems (Ch 4).
7. **Assigned Notes**:
   - In `assigned_notes`, list exact full file paths from the Phase 3 digests above that each chapter author should read via `read_file`.
8. **Running Example & Concise Terminology Glossary**:
   - Pick ONE concrete `running_example` (e.g. a realistic user action/request/file) threaded cleanly across Chapters 2–5.
   - Keep `terminology_glossary[].preferred_form` concise (1-3 words, NOT a compound multi-clause phrase) and set `first_defined_section` so Ch 1 never drops unglossed domain or infra jargon before Ch 2 defines it!
   - Set accurate `bridge_to_next` matching the REAL next chapter (`01 -> 02 prereqs`, `02 -> 03 execution traces`, `03 -> 04 module dissection`, `04 -> 05 playbooks & debugging`, `05 -> ""`).

Return the complete blueprint JSON via `finish`."""
    blueprint = await agent(
        architect_prompt,
        schema=BLUEPRINT_SCHEMA,
        role="Book Architect",
        type_name=analyst_type,
        model=model_tier,
    )
    blueprint_path.write_text(json.dumps(blueprint, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    log(f"Saved blueprint checkpoint: {blueprint_path}")

bp_by_file = {}
for ch in blueprint.get("chapters", []):
    norm = normalize_chapter_name(ch.get("chapter_file", ""))
    if norm:
        ch["chapter_file"] = norm
        bp_by_file[norm] = ch

# =============================================================================
# STAGE 2: Fresh-Context Per-Chapter Authors (Checkpointed)
# =============================================================================
phase("Stage 2: Fresh-Context Chapter Authoring")

book_contract_header = json.dumps(
    {
        "book_title": blueprint.get("book_title", ""),
        "running_example": blueprint.get("running_example", ""),
        "voice_and_style_rules": blueprint.get("voice_and_style_rules", []),
        "terminology_glossary": blueprint.get("terminology_glossary", []),
        "mechanism_ownership": blueprint.get("mechanism_ownership", []),
        "all_chapters_outline": [
            {
                "chapter_file": c.get("chapter_file"),
                "title": c.get("title"),
                "sections": [{"id": s["id"], "heading": s["heading"]} for s in c.get("sections", [])],
            }
            for c in blueprint.get("chapters", [])
        ],
    },
    ensure_ascii=False,
    indent=2,
)

for fname, label, fallback_goal in CHAPTER_SPECS:
    out_file = chapters_dir / fname
    if out_file.exists() and not force:
        log(f"[skip] chapter checkpoint exists: {fname}")
        continue

    ch_bp = bp_by_file.get(fname, {})
    published_reg = build_published_registry()
    sections = ch_bp.get("sections", [])
    core_cluster_count = sum(1 for c in recon.get("module_clusters", []) if c.get("tier") == "core")

    # Anti-compression split for dense Chapter 4s (>= 6 sections or >= 4 core clusters).
    if fname == "04_module_dissection.md" and len(sections) >= 6 and core_cluster_count >= 4:
        mid = len(sections) // 2
        part_a_secs = sections[:mid]
        part_b_secs = sections[mid:]
        log(f"[split-author] {fname} into 2 focused fresh-context parts ({len(part_a_secs)} + {len(part_b_secs)} sections)")

        part_a_prompt = f"""You are the Book Author for **Part 1 of `{fname}`** ({ch_bp.get('title', label)}).
Write `# {ch_bp.get('title', label)}`, a crisp 2-sentence opening bridging naturally from Chapter 3, and ONLY these sections:
```json
{json.dumps(part_a_secs, ensure_ascii=False, indent=2)}
```

Target repository (read via `read_file` to copy exact verbatim 6-18 line code excerpts and verify line numbers): `{repo_path}`
Reader profile:
```json
{json.dumps(reader_profile, ensure_ascii=False, indent=2)}
```
Book Master Contract:
```json
{book_contract_header}
```
Chapter 4 Blueprint Spec:
```json
{json.dumps(ch_bp, ensure_ascii=False, indent=2)}
```
Published Earlier Chapters Registry (exact section IDs & symbols you may back-reference):
```json
{json.dumps(published_reg, ensure_ascii=False, indent=2)}
```

Read the assigned Phase 3 notes relevant to Part 1 sections via `read_file`, then read the real source files under `{repo_path}` to include 1-3 verbatim 6-18 line code excerpts per core module!
Do NOT write Part 2 sections ({[s['id'] for s in part_b_secs]}) and do NOT write a chapter-ending bridge yet.

{COMMON_BOOK_CRAFT_RULES}
Return Part 1 markdown via `finish`."""

        part_a = await agent(
            part_a_prompt,
            schema=CHAPTER_SCHEMA,
            role=f"Author: {fname} (Part 1)",
            type_name=analyst_type,
            model=model_tier,
        )
        part_a_md = part_a["markdown"].strip()
        part_a_tail = "\n".join(part_a_md.splitlines()[-12:])

        part_b_prompt = f"""You are the Book Author for **Part 2 of `{fname}`** ({ch_bp.get('title', label)}).
Part 1 already wrote `# {ch_bp.get('title', label)}` and sections {[s['id'] for s in part_a_secs]}.
Start directly with `## {part_b_secs[0]['id']} {part_b_secs[0]['heading']}` (do NOT repeat the `#` chapter title) and write ONLY these remaining sections with FULL, UNCOMPRESSED textbook depth:
```json
{json.dumps(part_b_secs, ensure_ascii=False, indent=2)}
```
End with a crisp 1-2 sentence transition into Chapter 5 (`{ch_bp.get('bridge_to_next', '')}`).

Tail of Part 1 (for smooth continuity):
```markdown
{part_a_tail}
```

Target repository (read via `read_file` to copy exact verbatim 6-18 line code excerpts and verify line numbers): `{repo_path}`
Reader profile:
```json
{json.dumps(reader_profile, ensure_ascii=False, indent=2)}
```
Book Master Contract:
```json
{book_contract_header}
```
Chapter 4 Blueprint Spec:
```json
{json.dumps(ch_bp, ensure_ascii=False, indent=2)}
```
Published Earlier Chapters Registry:
```json
{json.dumps(published_reg, ensure_ascii=False, indent=2)}
```

Read ALL assigned Phase 3 notes relevant to Part 2 sections via `read_file`, and read real source files under `{repo_path}` for verbatim 6-18 line excerpts. Keep EVERY `must_keep_facts` invariant and formula intact!

{COMMON_BOOK_CRAFT_RULES}
Return Part 2 markdown via `finish`."""

        part_b = await agent(
            part_b_prompt,
            schema=CHAPTER_SCHEMA,
            role=f"Author: {fname} (Part 2)",
            type_name=analyst_type,
            model=model_tier,
        )
        part_b_md = part_b["markdown"].strip()
        # Strip accidental duplicate H1 if emitted.
        if part_b_md.startswith("# "):
            part_b_md = "\n".join(part_b_md.splitlines()[1:]).lstrip()
        out_file.write_text(part_a_md + "\n\n" + part_b_md + "\n", encoding="utf-8")
        log(f"[synthesized] {fname} (2-part full depth)")
        continue

    ch_prompt = f"""You are the Book Author for `{fname}` ({ch_bp.get('title', label)}).
Write ONLY `{fname}` in a clean, focused, high-craft book voice following `04_blueprint.json` strictly.

Target repository (read via `read_file` to copy exact verbatim 6-18 line code excerpts and verify line numbers): `{repo_path}`
Reader profile:
```json
{json.dumps(reader_profile, ensure_ascii=False, indent=2)}
```
Book Master Contract (outline, running example, glossary, single-source-of-truth mechanism ownership):
```json
{book_contract_header}
```
Your Chapter Blueprint (`{fname}`):
```json
{json.dumps(ch_bp, ensure_ascii=False, indent=2)}
```
Chapter role reminder: {fallback_goal}

Published Earlier Chapters Registry (exact section IDs, headings, symbols, and closing lines ACTUALLY written so far — use ONLY these for back-references!):
```json
{json.dumps(published_reg, ensure_ascii=False, indent=2)}
```

Instructions:
1. Read your `assigned_notes` (and if `assigned_notes` is empty, read relevant files from `{json.dumps(prereq_files + trace_files + module_files)}`) via `read_file`.
2. Read the exact source lines under `{repo_path}` for every `required_code_excerpts` item so all embedded code snippets are 100% verbatim and every `file:line` citation is verified.
3. Follow the exact section IDs (`sections`) from your blueprint, satisfy EVERY item in `must_keep_facts`, include EVERY planned visual/worked example (`required_visuals`), and end cleanly with the bridge to the real next chapter (`bridge_to_next`).
4. Start with `# {ch_bp.get('title', label)}` and return the complete chapter markdown via `finish`.

{COMMON_BOOK_CRAFT_RULES}"""

    res = await agent(
        ch_prompt,
        schema=CHAPTER_SCHEMA,
        role=f"Author: {fname}",
        type_name=analyst_type,
        model=model_tier,
    )
    out_file.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
    log(f"[synthesized] {fname}")

md_fix = run_markdown_fixer()
log(
    f"[fix-markdown] fixed={md_fix.get('fixed_spans', 0)}, "
    f"remaining={md_fix.get('remaining_broken_spans', 0)}"
)
guide_path = assemble_combined_guide(blueprint.get("book_title", ""))
log(f"Assembled initial guide: {guide_path}")

# =============================================================================
# STAGE 3-4: Deterministic Verification, Parallel Dual-Lens Audit & Revisions
# =============================================================================
phase("Stage 3-4: Verification, Dual-Lens Audit & Targeted Revisions")

audit_history = []
final_passed = False
last_citations = {}
last_md_fix = md_fix
last_lint = {}
last_audit = {}
last_fidelity = {}


async def run_dual_lens_audit(round_idx: int) -> tuple[dict, dict]:
    chapter_paths = [str(chapters_dir / fname) for fname in VALID_CHAPTER_NAMES]

    blind_prompt = f"""Perform a fresh-context BLIND BOOK AUDIT (Round {round_idx}) of this RepoAnatomy guide.

You have NO access to the codebase. Read ONLY:
1. Reader profile: `{profile_path}`
2. Guide chapters (in exact book reading order):
{json.dumps(chapter_paths, indent=2)}

Read every file above with `read_file`. Adopt strictly the background knowledge in `reader_profile.json` and check:
- Comprehension & Calibration: any undefined jargon/acronym/flag before explanation (STRICTLY check Chapter 1 too!), any logical jump, or any robotic verbatim callback to the quiz?
- Concrete Grounding & Completeness: do Chapters 2-5 include concrete worked examples (real payloads, decoded tokens, numeric tables), surgical verbatim code excerpts (Ch 3-5 MUST NOT have 0 code blocks), Naive-vs-Actual tension, state/memory visuals where stateful, copy-pasteable Ch 5 playbooks + exact log strings in debugging runbooks?
- Book Prose Craft & Scaffolding Hygiene (WITHOUT cutting technical depth!):
  - Flag `weak_narrative_flow` for leaked `[Core]`/`[Pattern]`/`(80/20 Compression)`/cluster slugs, repeated robotic `"N장에서는... 이제 ~할 차례다"` / `"N+1장으로 가는 다리"` bookends, chapter-boundary mismatches, or awkward translationese (`단일 비행`, `고팬인`).
  - Flag `readability_wall` for crammed 3+ clause/citation sentences, 5-branch paragraphs that should be decision tables, or bloated `<br>•` table cells.
  - Flag `redundant_repetition` for full re-explanations across chapters OR phantom/wrong `X.Y절` / `X.Y절의 Symbol` back-references.
  - Flag `broken_markdown` for broken CommonMark emphasis, raw LaTeX `$...$`, or Mermaid bugs (literal `"..."` quotes in `sequenceDiagram`/`stateDiagram-v2`, raw `<T>` generics, merged `Browser / RP` participants).
- NEVER ask the author to cut real invariants, formulas, or edge cases.

Set `passed: true` ONLY if `critical_issues` is empty. Return exact `chapter_file` basenames (e.g. `03_execution_traces.md`) and concrete fix instructions via `finish`."""

    fidelity_prompt = f"""Perform a fresh-context GROUNDED FIDELITY & COVERAGE AUDIT (Round {round_idx}) of this RepoAnatomy guide against its Blueprint and Phase 3 dissection notes.

Read:
1. Master Blueprint (including `must_keep_facts` and `mechanism_ownership`): `{blueprint_path}`
2. Phase 3 notes (and `.meta.json` sidecars if present):
   - Modules: {json.dumps(module_files)}
   - Traces: {json.dumps(trace_files)}
   - Prereqs: {json.dumps(prereq_files)}
3. Draft book chapters:
{json.dumps(chapter_paths, indent=2)}

Check strictly for factual/coverage regressions (do NOT nitpick writing style — the Blind Auditor handles style):
1. **`dropped_invariant`**: Was any critical safety rule, memory ownership invariant, exact formula, or failure edge case listed in `must_keep_facts` or Phase 3 notes silently dropped during chapter compression (especially in Chapter 4)?
2. **`factual_distortion`**: Does any chapter contradict the Phase 3 notes or actual code under `{repo_path}` (spot-check suspicious claims via `read_file`)?
3. **`ghost_citation`**: Does any `> **코드 근거**` / `> **Code Evidence**` label mention a feature/mechanism that was dropped from the preceding subsection body?
4. **`code_excerpt_mismatch`**: Does any embedded code excerpt in Chapters 2-5 fabricate non-existent symbols/lines that contradict the cited source file (spot-check key excerpts against `{repo_path}`)?
5. **`orphaned_ch5_symbol`**: Does Chapter 5 back-reference or depend on a repo-specific internal symbol (`X.Y절의 Foo`) that was never introduced in Chapters 1-4?

Set `passed: true` ONLY if `critical_issues` is empty. Return exact `chapter_file` basenames (e.g. `04_module_dissection.md`) and exact restoration/fix instructions via `finish`."""

    async def run_task(kind: str) -> dict:
        if kind == "blind":
            return await agent(
                blind_prompt,
                schema=AUDIT_SCHEMA,
                role=f"Blind Auditor (R{round_idx})",
                type_name=auditor_type,
                model=model_tier,
            )
        return await agent(
            fidelity_prompt,
            schema=FIDELITY_SCHEMA,
            role=f"Fidelity Auditor (R{round_idx})",
            type_name=analyst_type,
            model=model_tier,
        )

    blind_res, fidelity_res = await parallel(["blind", "fidelity"], run_task)
    return blind_res, fidelity_res


async def revise_chapter(payload: dict) -> dict:
    fname = payload["fname"]
    chap_path = chapters_dir / fname
    ch_bp = bp_by_file.get(fname, {})
    published_reg = payload["published_reg"]

    rev_prompt = f"""Revise `{fname}` (currently at `{chap_path}`) in a clean focused pass to resolve EVERY defect below while keeping 100% of real technical depth, invariants, and verified code excerpts.

Target repository (verify line numbers and copy verbatim excerpts via `read_file`): `{repo_path}`
Reader profile (`{profile_path}`):
```json
{json.dumps(reader_profile, ensure_ascii=False)}
```
Chapter Blueprint (`{fname}`):
```json
{json.dumps(ch_bp, ensure_ascii=False, indent=2)}
```
Published All-Chapters Section & Symbol Registry (verify every `X.Y절` and `X.Y절의 Symbol` against this):
```json
{json.dumps(published_reg, ensure_ascii=False, indent=2)}
```

1. Invalid `file:line` citations to verify against `{repo_path}` and fix:
```json
{json.dumps(payload['cit_issues'], ensure_ascii=False, indent=2)}
```
2. Broken CommonMark emphasis spans to fix:
```json
{json.dumps(payload['md_issues'], ensure_ascii=False, indent=2)}
```
3. Deterministic `lint-guide` defects to fix (errors AND warnings — fix broken/phantom section refs, raw LaTeX `$...$`, Mermaid literal quotes / `<T>` generics / `\n`, leaked `[Core]` tags, missing code excerpts, overbroad ranges, readability walls):
```json
{json.dumps(payload['lint_issues'], ensure_ascii=False, indent=2)}
```
4. Grounded Fidelity Auditor findings (read assigned Phase 3 notes {json.dumps(ch_bp.get('assigned_notes', []))} if needed to restore dropped invariants/formulas):
```json
{json.dumps(payload['fidelity_issues'], ensure_ascii=False, indent=2)}
```
5. Blind Book Auditor findings to resolve:
```json
{json.dumps(payload['blind_issues'], ensure_ascii=False, indent=2)}
```

Read `{chap_path}` first. Apply every fix cleanly without regressing untouched sections or losing real code depth.

{COMMON_BOOK_CRAFT_RULES}
Return the complete updated `{fname}` markdown via `finish`."""

    rev = await agent(
        rev_prompt,
        schema=CHAPTER_SCHEMA,
        role=f"Revise: {fname} (R{payload['round_idx']})",
        type_name=analyst_type,
        model=model_tier,
    )
    chap_path.write_text(rev["markdown"].strip() + "\n", encoding="utf-8")
    log(f"[revised] {fname}")
    return {"fname": fname, "status": "ok"}


for round_idx in range(1, max_audit_rounds + 2):
    md_fix = run_markdown_fixer()
    last_md_fix = md_fix
    citations = run_citation_verifier()
    last_citations = citations
    lint_rep = run_guide_linter()
    last_lint = lint_rep
    log(
        f"[round {round_idx}] citations={citations.get('valid_citations', 0)}/{citations.get('total_citations', 0)} "
        f"(invalid={citations.get('invalid_citations', 0)}), "
        f"md_broken={md_fix.get('remaining_broken_spans', 0)}, "
        f"lint_err={lint_rep.get('error_count', 0)}, lint_warn={lint_rep.get('warning_count', 0)}"
    )

    audit, fidelity = await run_dual_lens_audit(round_idx)
    last_audit = audit
    last_fidelity = fidelity

    invalid_cit_count = citations.get("invalid_citations", 0)
    broken_md_count = md_fix.get("remaining_broken_spans", 0)
    lint_err_count = lint_rep.get("error_count", 0)
    blind_critical = audit.get("critical_issues", [])
    fidelity_critical = fidelity.get("critical_issues", [])

    round_passed = (
        bool(audit.get("passed"))
        and bool(fidelity.get("passed"))
        and invalid_cit_count == 0
        and broken_md_count == 0
        and lint_err_count == 0
        and len(blind_critical) == 0
        and len(fidelity_critical) == 0
    )

    audit_history.append(
        {
            "round": round_idx,
            "markdown_fix": md_fix,
            "citations": citations,
            "lint_guide": lint_rep,
            "grounded_fidelity": fidelity,
            "blind_audit": audit,
            "passed": round_passed,
        }
    )
    audit_log_path.write_text(json.dumps(audit_history, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    if round_passed:
        final_passed = True
        log(f"[round {round_idx}] PASSED citations, markdown lint, guide lint, fidelity audit, and blind book audit.")
        break

    if round_idx > max_audit_rounds:
        log(f"[round {round_idx}] Reached max audit rounds ({max_audit_rounds}); stopping with remaining findings logged.")
        break

    affected = set()
    for iss in citations.get("issues", []):
        fn = normalize_chapter_name(iss.get("source_doc", ""))
        if fn:
            affected.add(fn)
    for iss in md_fix.get("issues", []):
        fn = normalize_chapter_name(iss.get("doc", ""))
        if fn:
            affected.add(fn)
    for iss in lint_rep.get("issues", []):
        if iss.get("severity") == "error":
            fn = normalize_chapter_name(iss.get("doc", ""))
            if fn:
                affected.add(fn)
    for iss in fidelity_critical:
        fn = normalize_chapter_name(iss.get("chapter_file", ""))
        if fn:
            affected.add(fn)
    for iss in blind_critical:
        fn = normalize_chapter_name(iss.get("chapter_file", ""))
        if fn:
            affected.add(fn)

    affected_list = sorted(f for f in affected if f in VALID_CHAPTER_SET)
    if not affected_list:
        log(f"[round {round_idx}] Warning: round failed but no valid chapter_file could be mapped; skipping revision.")
        break

    published_reg = build_published_registry()
    payloads = []
    for fname in affected_list:
        payloads.append(
            {
                "fname": fname,
                "round_idx": round_idx,
                "published_reg": published_reg,
                "cit_issues": [i for i in citations.get("issues", []) if normalize_chapter_name(i.get("source_doc", "")) == fname],
                "md_issues": [i for i in md_fix.get("issues", []) if normalize_chapter_name(i.get("doc", "")) == fname],
                "lint_issues": [i for i in lint_rep.get("issues", []) if normalize_chapter_name(i.get("doc", "")) == fname],
                "fidelity_issues": [i for i in fidelity_critical if normalize_chapter_name(i.get("chapter_file", "")) == fname],
                "blind_issues": [i for i in blind_critical if normalize_chapter_name(i.get("chapter_file", "")) == fname],
            }
        )

    log(f"[round {round_idx}] Revising affected chapters in parallel: {affected_list}")
    await parallel(payloads, revise_chapter)

    run_markdown_fixer()
    guide_path = assemble_combined_guide(blueprint.get("book_title", ""))

# =============================================================================
# FINAL COPY-EDIT POLISH PASS (for remaining minor_issues & lint warnings)
# =============================================================================
polish_chapters_run = []
if run_polish_pass and final_passed:
    blind_minors = last_audit.get("minor_issues", [])
    fidelity_minors = last_fidelity.get("minor_issues", [])
    lint_warnings = [i for i in last_lint.get("issues", []) if i.get("severity") == "warning"]

    polish_targets = set()
    for iss in blind_minors + fidelity_minors:
        fn = normalize_chapter_name(iss.get("chapter_file", ""))
        if fn:
            polish_targets.add(fn)
    for iss in lint_warnings:
        fn = normalize_chapter_name(iss.get("doc", ""))
        if fn:
            polish_targets.add(fn)

    polish_list = sorted(f for f in polish_targets if f in VALID_CHAPTER_SET)
    if polish_list:
        phase("Final Copy-Edit Polish Pass")
        published_reg = build_published_registry()
        polish_payloads = []
        for fname in polish_list:
            polish_payloads.append(
                {
                    "fname": fname,
                    "published_reg": published_reg,
                    "minors": [i for i in blind_minors + fidelity_minors if normalize_chapter_name(i.get("chapter_file", "")) == fname],
                    "warnings": [i for i in lint_warnings if normalize_chapter_name(i.get("doc", "")) == fname],
                }
            )

        async def polish_chapter(p: dict) -> dict:
            fname = p["fname"]
            chap_path = chapters_dir / fname
            prompt = f"""Perform a targeted, surgical COPY-EDIT POLISH on `{fname}` (`{chap_path}`).
Resolve the remaining minor polish suggestions and deterministic craft warnings below WITHOUT deleting any technical depth, invariants, verified citations, or code excerpts:

Minor reviewer suggestions:
```json
{json.dumps(p['minors'], ensure_ascii=False, indent=2)}
```
Craft linter warnings (e.g., tighten >150-line citations to specific symbols, add missing code excerpts, replace Mermaid `\\n` with `<br/>`, break cramped sentences):
```json
{json.dumps(p['warnings'], ensure_ascii=False, indent=2)}
```
Published Section & Symbol Registry:
```json
{json.dumps(p['published_reg'], ensure_ascii=False, indent=2)}
```

Read `{chap_path}` first (and verify any tightened line numbers in `{repo_path}` via `read_file`). Keep every existing verified invariant and citation intact.

{COMMON_BOOK_CRAFT_RULES}
Return the polished `{fname}` markdown via `finish`."""
            res = await agent(
                prompt,
                schema=CHAPTER_SCHEMA,
                role=f"Copy-Edit: {fname}",
                type_name=analyst_type,
                model=model_tier,
            )
            chap_path.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
            log(f"[polished] {fname}")
            return {"fname": fname, "status": "ok"}

        log(f"[polish] Copy-editing chapters with minor/warning items: {polish_list}")
        await parallel(polish_payloads, polish_chapter)
        polish_chapters_run = polish_list

        # Re-run deterministic gates to verify polish pass introduced zero regressions.
        last_md_fix = run_markdown_fixer()
        last_citations = run_citation_verifier()
        last_lint = run_guide_linter()
        if (
            last_citations.get("invalid_citations", 0) > 0
            or last_md_fix.get("remaining_broken_spans", 0) > 0
            or last_lint.get("error_count", 0) > 0
        ):
            log("[polish] Warning: polish introduced a deterministic issue; running 1 quick repair pass.")
            fix_set = set()
            for iss in last_citations.get("issues", []):
                fn = normalize_chapter_name(iss.get("source_doc", ""))
                if fn:
                    fix_set.add(fn)
            for iss in last_md_fix.get("issues", []):
                fn = normalize_chapter_name(iss.get("doc", ""))
                if fn:
                    fix_set.add(fn)
            for iss in last_lint.get("issues", []):
                if iss.get("severity") == "error":
                    fn = normalize_chapter_name(iss.get("doc", ""))
                    if fn:
                        fix_set.add(fn)
            if fix_set:
                reg = build_published_registry()
                await parallel(
                    [
                        {
                            "fname": fn,
                            "round_idx": "polish-fix",
                            "published_reg": reg,
                            "cit_issues": [i for i in last_citations.get("issues", []) if normalize_chapter_name(i.get("source_doc", "")) == fn],
                            "md_issues": [i for i in last_md_fix.get("issues", []) if normalize_chapter_name(i.get("doc", "")) == fn],
                            "lint_issues": [i for i in last_lint.get("issues", []) if normalize_chapter_name(i.get("doc", "")) == fn],
                            "fidelity_issues": [],
                            "blind_issues": [],
                        }
                        for fn in sorted(fix_set)
                    ],
                    revise_chapter,
                )
                last_md_fix = run_markdown_fixer()
                last_citations = run_citation_verifier()
                last_lint = run_guide_linter()
        final_passed = (
            final_passed
            and last_citations.get("invalid_citations", 0) == 0
            and last_md_fix.get("remaining_broken_spans", 0) == 0
            and last_lint.get("error_count", 0) == 0
        )
        audit_history.append(
            {
                "round": "polish",
                "polished_chapters": polish_chapters_run,
                "markdown_fix": last_md_fix,
                "citations": last_citations,
                "lint_guide": last_lint,
                "passed": final_passed,
            }
        )
        audit_log_path.write_text(json.dumps(audit_history, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

guide_path = assemble_combined_guide(blueprint.get("book_title", ""))
book_render = run_book_renderer()
log(
    f"[render-book] output={book_render.get('output_path', '')}, "
    f"pills={book_render.get('citation_pills', 0)}, files={book_render.get('embedded_files', 0)}"
)

summary = {
    "blueprint_path": str(blueprint_path),
    "guide_path": str(guide_path),
    "book_html_path": book_render.get("output_path", str(guide_dir / "BOOK.html")),
    "chapters_dir": str(chapters_dir),
    "audit_log_path": str(audit_log_path),
    "audit_passed": final_passed,
    "rounds_run": len([r for r in audit_history if isinstance(r.get("round"), int)]),
    "polished_chapters": polish_chapters_run,
    "total_citations": last_citations.get("total_citations", 0),
    "invalid_citations": last_citations.get("invalid_citations", 0),
    "fixed_markdown_spans": total_fixed_md_spans,
    "remaining_broken_markdown": last_md_fix.get("remaining_broken_spans", 0),
    "lint_errors": last_lint.get("error_count", 0),
    "lint_warnings": last_lint.get("warning_count", 0),
    "remaining_critical_blind": len(last_audit.get("critical_issues", [])),
    "remaining_critical_fidelity": len(last_fidelity.get("critical_issues", [])),
    "book_citation_pills": book_render.get("citation_pills", 0),
    "book_embedded_files": book_render.get("embedded_files", 0),
}
print(json.dumps(summary, ensure_ascii=False, indent=2))
