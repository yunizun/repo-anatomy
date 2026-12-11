"""Phase 4-5: Deep Technical Book Synthesis, Markdown/Citation Verification, and Blind Persona Audit Loop.

Synthesizes Phase 3 notes into 5 cohesive, narrative-driven technical book chapters
plus a combined GUIDE.md (preserving 100% technical depth while enforcing readable
book prose, clean citation placement, zero cross-chapter repetition, and zero
CommonMark bold breakage), then verifies citations + markdown deterministically
via repo-anatomy-cli and runs a fresh-context blind persona audit loop.
"""

import json
import subprocess
from pathlib import Path

run_dir = Path(args["run_dir"]).resolve()
repo_path = Path(args["repo_path"]).resolve()
profile_id = str(args.get("profile_id", "default"))
cli_bin = str(args["cli_bin"])
max_audit_rounds = int(args.get("max_audit_rounds", 2))
model_tier = args.get("model", "inherit")
analyst_type = args.get("analyst_type", "repo-anatomy-analyst")
auditor_type = args.get("auditor_type", "repo-anatomy-auditor")

meta = json.loads((run_dir / "meta.json").read_text(encoding="utf-8"))
recon = json.loads((run_dir / "analysis" / "01_recon.json").read_text(encoding="utf-8"))
profile_path = run_dir / "profiles" / profile_id / "reader_profile.json"
reader_profile = json.loads(profile_path.read_text(encoding="utf-8"))
language = reader_profile.get("language", "ko")

modules_dir = run_dir / "analysis" / "03_modules"
traces_dir = run_dir / "analysis" / "03_traces"
prereqs_dir = run_dir / "profiles" / profile_id / "03_prereqs"
guide_dir = run_dir / "profiles" / profile_id / "04_guide"
chapters_dir = guide_dir / "chapters"
audit_log_path = run_dir / "profiles" / profile_id / "05_audit_log.json"
chapters_dir.mkdir(parents=True, exist_ok=True)


def list_md_files(directory: Path) -> list[str]:
    if not directory.exists():
        return []
    return [str(p) for p in sorted(directory.glob("*.md"))]


CHAPTER_SPECS = [
    (
        "01_big_picture.md",
        "Chapter 1: Prologue & System Big Picture",
        "Open the book like a master technical author. First explain what problem this system exists to solve "
        "and the 2-4 core constraints (performance, memory, security, domain, legal, or operational) that shape "
        "nearly every design decision in the repo. Then present system boundaries (inputs, outputs, external systems), "
        "a clean Mermaid architecture & dependency map, and an 80/20 map (`core` vs `pattern` vs `peripheral`). "
        "End with a smooth bridge explaining which domain/library concepts Chapter 2 will arm the reader with next. "
        "Do NOT dump deep implementation details here — set up the mental map and curiosity hook.",
    ),
    (
        "02_prerequisites.md",
        "Chapter 2: Prerequisite Bridge (Concepts & Libraries)",
        "Build the exact mental models the reader needs before tracing real code, connected directly to the constraints "
        "introduced in Chapter 1. Strictly calibrate depth per topic to `reader_profile.json` (`none` = first principles "
        "with concrete analogies scoped to this repo; `concept` = runtime mechanics, lifecycle, and repo wiring; "
        "`production` = ONLY this repo's distinctive conventions/gotchas). Order topics by learning dependency and connect "
        "each section smoothly to the next. Focus on mental models and integration seams — do NOT preemptively duplicate "
        "full step-by-step request flows or internal module mechanics that belong in Chapters 3 and 4.",
    ),
    (
        "03_execution_traces.md",
        "Chapter 3: Living Execution Traces",
        "Walk every representative scenario end-to-end as a connected narrative journey from entrypoint to final output "
        "or storage. Preserve 100% of the real control flow, data transformations, validations, branches, error exits, and "
        "verified `file:line` anchors, using short breathing paragraphs plus a clean Mermaid `sequenceDiagram` or `flowchart LR` "
        "per trace. Back-reference Chapter 2 concepts cleanly in one phrase instead of re-explaining them.",
    ),
    (
        "04_module_dissection.md",
        "Chapter 4: Deep Module Dissection & Design Rationale (Why)",
        "Dissect every `core` cluster down to its bones: key data structures, ownership/lifecycle, state transitions, "
        "invariants, implicit assumptions, subtle edge cases, failure handling, and WHY the authors made these trade-offs. "
        "For `pattern` clusters, dissect ONE representative implementation thoroughly and compress siblings into a comparison "
        "table. For `peripheral` clusters, provide a compact index table. CRITICAL: Do NOT repeat mechanisms already explained "
        "in Chapters 2-3 — back-reference them cleanly and use the space for deeper internal invariants and design rationale.",
    ),
    (
        "05_modification_walkthrough.md",
        "Chapter 5: Practical Extension & Debugging Walkthrough",
        "Equip the reader to modify the repo as if they wrote it. Provide concrete, ordered playbooks ('To add feature X, "
        "open and edit these files in this exact order, preserving these invariants') and debugging runbooks ('When failure Y "
        "happens, inspect these checkpoints first'), followed by a concise 'Where to Look First' lookup table grounded in `file:line`.",
    ),
]

VALID_CHAPTER_NAMES = {fname for fname, _, _ in CHAPTER_SPECS}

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


def clean_stale_chapters() -> None:
    for p in chapters_dir.glob("*.md"):
        if p.name not in VALID_CHAPTER_NAMES:
            p.unlink()


def run_markdown_fixer() -> dict:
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
    return json.loads(proc.stdout)


def assemble_combined_guide() -> Path:
    title = f"# RepoAnatomy Guide — {meta.get('repo_slug', repo_path.name)}"
    header = (
        f"{title}\n\n"
        f"- **Repository**: `{repo_path}`\n"
        f"- **Commit**: `{meta.get('commit_short', 'nogit')}` ({meta.get('branch', '')})\n"
        f"- **Reader Profile**: `{profile_id}` (goal: `{reader_profile.get('reading_goal', '')}`, "
        f"zero_base_skip: `{reader_profile.get('zero_base_skip', False)}`)\n\n"
        "## Chapters\n\n"
    )
    toc_lines = []
    bodies = []
    for fname, label, _ in CHAPTER_SPECS:
        p = chapters_dir / fname
        toc_lines.append(f"- [{label}](./chapters/{fname})")
        if p.exists():
            bodies.append(p.read_text(encoding="utf-8").strip())
    combined = header + "\n".join(toc_lines) + "\n\n---\n\n" + "\n\n---\n\n".join(bodies) + "\n"
    out_path = guide_dir / "GUIDE.md"
    out_path.write_text(combined, encoding="utf-8")
    return out_path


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


prereq_files = list_md_files(prereqs_dir)
module_files = list_md_files(modules_dir)
trace_files = list_md_files(traces_dir)

clean_stale_chapters()

phase("Textbook Synthesis")

editor = agent(
    f"""You are the Lead Technical Book Author for RepoAnatomy (write with the clarity, flow, and depth of *Crafting Interpreters*, *OSTEP*, or *Designing Data-Intensive Applications*).
Target repository (read-only verification only if you need to double-check a line number): `{repo_path}`
Reader profile (`{profile_path}`):
```json
{json.dumps(reader_profile, ensure_ascii=False, indent=2)}
```
Recon overview:
```json
{json.dumps(recon, ensure_ascii=False, indent=2)}
```
Available Phase 3 note files (read them via `read_file` as source material for each chapter):
- Prerequisites: {json.dumps(prereq_files)}
- Module dissections: {json.dumps(module_files)}
- Execution traces: {json.dumps(trace_files)}

Book Craft & Depth Rules (ALL mandatory):
1. **100% Technical Depth, Zero Dumbing-Down**: Keep every critical data structure, state transition, invariant, edge case, failure branch, and design trade-off so the reader truly understands every corner of the code as if they wrote it.
2. **Book Narrative Flow (NOT a spec dump)**:
   - Write in smooth, natural prose paragraphs (2-4 crisp sentences per paragraph, one idea per paragraph). Do NOT write 250-character run-on bullet sentences stuffed with 5 nested parentheses.
   - Follow a **Problem -> Intuition -> Mechanism -> Code Anchor** rhythm.
   - Open every chapter and major section with a natural transition sentence linking back to what the reader just learned ("앞 절에서 X를 해결했다. 그런데 곧바로 새로운 문제가 생긴다...").
3. **Single Source of Truth (Zero Cross-Chapter Repetition)**:
   - Explain each mechanism thoroughly ONCE in its canonical chapter. Whenever another chapter mentions it, link back in one crisp phrase (e.g. "2.3절의 트랜잭셔널 아웃박스에 이벤트를 적재한다") instead of re-explaining it.
4. **Clean Citation Placement (100% Grounded, Zero Clutter)**:
   - Ground every core claim, invariant, and trace hop in verified repo-relative ``path/to/file.ext:line`` or ``path/to/file.ext:start-end`` citations. Never invent line numbers.
   - NEVER puncture a single sentence with 3+ parenthetical file citations. Keep prose flowing, and put multi-file references in a clean blockquote at the end of each step or subsection:
     `> **코드 근거**: `internal/foo/bar.go:10-42` (역할), `internal/baz/qux.go:88` (역할)`
   - Inline citations are fine when clean and sparse (at most 1 per sentence, preferably at sentence end).
5. **CommonMark Bold Safety (CRITICAL for Korean)**:
   - NEVER put punctuation immediately before a closing `**` when followed by a Korean particle/word without a space.
   - BAD: `**저장 시 암호화(Encryption at Rest)**가`, `**"값"**을`, ``**`VerifyJWT`**가``
   - GOOD: `**저장 시 암호화**(Encryption at Rest)가`, `"**값**"을`, `` `VerifyJWT`가 `` (never wrap inline code in `**`).
6. **Language & Mermaid**:
   - Write prose in language `{language}`, keeping code identifiers, file paths, and CLI commands verbatim.
   - Mermaid safety: only `flowchart TD/LR`, `sequenceDiagram`, `stateDiagram-v2`, `classDiagram`, `erDiagram`; quote labels containing parentheses, brackets, or colons.
7. **Strictly read-only**: return only the requested chapter markdown via `finish`.""",
    role="Book Author",
    type_name=analyst_type,
    model=model_tier,
)

for fname, label, goal in CHAPTER_SPECS:
    out_file = chapters_dir / fname
    res = await editor(
        f"Write `{fname}` ({label}).\n\nChapter requirements:\n{goal}\n\n"
        "Read the relevant Phase 3 note files via `read_file` first so all real invariants, edge cases, and verified "
        "line numbers are accurate — then weave them into a genuine, readable book chapter (not a pasted bullet dump). "
        "Avoid repeating full explanations you already wrote in earlier chapters; use crisp back-references instead. "
        "Start with a `#` chapter heading and return via `finish`.",
        schema=CHAPTER_SCHEMA,
    )
    out_file.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
    log(f"[synthesized] {fname}")

md_fix = run_markdown_fixer()
log(
    f"[fix-markdown] fixed={md_fix.get('fixed_spans', 0)}, "
    f"remaining={md_fix.get('remaining_broken_spans', 0)}"
)
guide_path = assemble_combined_guide()
log(f"Assembled initial guide: {guide_path}")

phase("Verification & Blind Persona Audit")

audit_history = []
final_passed = False
last_citations = {}
last_md_fix = md_fix
last_audit = {}

for round_idx in range(1, max_audit_rounds + 2):
    md_fix = run_markdown_fixer()
    last_md_fix = md_fix
    citations = run_citation_verifier()
    last_citations = citations
    log(
        f"[round {round_idx}] citations: {citations.get('valid_citations', 0)}/"
        f"{citations.get('total_citations', 0)} valid ({citations.get('invalid_citations', 0)} invalid), "
        f"markdown broken_bold: {md_fix.get('remaining_broken_spans', 0)}"
    )

    chapter_paths = [str(chapters_dir / fname) for fname, _, _ in CHAPTER_SPECS]
    blind_prompt = f"""Perform a fresh-context BLIND BOOK AUDIT (Round {round_idx}) of this RepoAnatomy guide.

You have NO access to the codebase. Read ONLY:
1. Reader profile: `{profile_path}`
2. Guide chapters (in exact book reading order):
{json.dumps(chapter_paths, indent=2)}

Read every file above with `read_file`. Adopt strictly the background knowledge in `reader_profile.json` and check:
- Comprehension: any undefined jargon/concept before explanation, or any logical jump where step A does not clearly lead to step B?
- Completeness: are all mandatory book elements genuinely thorough (prologue & big picture + diagram, calibrated prerequisite bridge, living E2E traces, deep core module dissection + Why, practical modification walkthrough, verified `file:line` grounding)?
- Book Readability & Flow (WITHOUT cutting technical depth!):
  - Flag `readability_wall` where sentences are crammed with 3+ parentheticals/inline citations or read like raw bullet spec dumps instead of flowing prose paragraphs.
  - Flag `weak_narrative_flow` where sections/chapters lack natural transitions or list disconnected facts without a Problem -> Intuition -> Mechanism arc.
  - Flag `redundant_repetition` where the same mechanism is explained at full length across multiple chapters instead of once + back-reference.
  - Flag `broken_markdown` if any broken CommonMark bold span (e.g. `**개념(Eng)**은`) remains.
- Remember: NEVER ask the editor to remove real code mechanics, invariants, or edge cases — ask for cleaner prose, better transitions, deduplication, and `> **코드 근거**` citation blocks.

Set `passed: true` ONLY if `critical_issues` is empty. Return exact `chapter_file` basenames (e.g. `01_big_picture.md`) and concrete fix instructions via `finish`."""

    audit = await agent(
        blind_prompt,
        schema=AUDIT_SCHEMA,
        role=f"Blind Auditor (R{round_idx})",
        type_name=auditor_type,
        model=model_tier,
    )
    last_audit = audit

    invalid_cit_count = citations.get("invalid_citations", 0)
    broken_md_count = md_fix.get("remaining_broken_spans", 0)
    critical_issues = audit.get("critical_issues", [])
    round_passed = (
        bool(audit.get("passed"))
        and invalid_cit_count == 0
        and broken_md_count == 0
        and len(critical_issues) == 0
    )

    audit_history.append(
        {
            "round": round_idx,
            "markdown_fix": md_fix,
            "citations": citations,
            "blind_audit": audit,
            "passed": round_passed,
        }
    )
    audit_log_path.write_text(json.dumps(audit_history, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    if round_passed:
        final_passed = True
        log(f"[round {round_idx}] PASSED citation check, markdown lint, and blind book audit.")
        break

    if round_idx > max_audit_rounds:
        log(f"[round {round_idx}] Reached max audit rounds ({max_audit_rounds}); stopping with remaining findings logged.")
        break

    affected = set()
    for iss in citations.get("issues", []):
        affected.add(Path(iss["source_doc"]).name)
    for iss in md_fix.get("issues", []):
        affected.add(Path(iss["doc"]).name)
    for iss in critical_issues:
        affected.add(Path(iss["chapter_file"]).name)
    affected = sorted(f for f in affected if f in VALID_CHAPTER_NAMES)
    if not affected:
        affected = [CHAPTER_SPECS[0][0]]

    log(f"[round {round_idx}] Revising affected chapters: {affected}")
    for fname in affected:
        chap_cit_issues = [i for i in citations.get("issues", []) if Path(i["source_doc"]).name == fname]
        chap_md_issues = [i for i in md_fix.get("issues", []) if Path(i["doc"]).name == fname]
        chap_audit_issues = [i for i in critical_issues if Path(i["chapter_file"]).name == fname]
        chap_path = chapters_dir / fname
        rev_prompt = f"""Revise `{fname}` (currently at `{chap_path}`) to resolve EVERY issue below while keeping 100% of real technical depth and invariants.

1. Invalid `file:line` citations to verify against `{repo_path}` using `read_file` and correct:
```json
{json.dumps(chap_cit_issues, ensure_ascii=False, indent=2)}
```

2. Broken CommonMark bold spans to fix (`**개념**(Eng)은`, `"**값**"을`, `` `code`가 ``):
```json
{json.dumps(chap_md_issues, ensure_ascii=False, indent=2)}
```

3. Blind book auditor critical findings to resolve:
```json
{json.dumps(chap_audit_issues, ensure_ascii=False, indent=2)}
```

Read `{chap_path}` first, improve prose flow/transitions/deduplication/citation blocks as instructed without losing real code details, and return the complete updated chapter markdown via `finish`."""
        rev = await editor(rev_prompt, schema=CHAPTER_SCHEMA)
        chap_path.write_text(rev["markdown"].strip() + "\n", encoding="utf-8")
        log(f"[revised] {fname}")

    run_markdown_fixer()
    guide_path = assemble_combined_guide()

del editor

book_render = run_book_renderer()
log(
    f"[render-book] output={book_render.get('output_path', '')}, "
    f"pills={book_render.get('citation_pills', 0)}, files={book_render.get('embedded_files', 0)}"
)

summary = {
    "guide_path": str(guide_path),
    "book_html_path": book_render.get("output_path", str(guide_dir / "BOOK.html")),
    "chapters_dir": str(chapters_dir),
    "audit_log_path": str(audit_log_path),
    "audit_passed": final_passed,
    "rounds_run": len(audit_history),
    "total_citations": last_citations.get("total_citations", 0),
    "invalid_citations": last_citations.get("invalid_citations", 0),
    "fixed_markdown_spans": sum(r.get("markdown_fix", {}).get("fixed_spans", 0) for r in audit_history),
    "remaining_broken_markdown": last_md_fix.get("remaining_broken_spans", 0),
    "remaining_critical": len(last_audit.get("critical_issues", [])),
    "book_citation_pills": book_render.get("citation_pills", 0),
    "book_embedded_files": book_render.get("embedded_files", 0),
}
print(json.dumps(summary, ensure_ascii=False, indent=2))
