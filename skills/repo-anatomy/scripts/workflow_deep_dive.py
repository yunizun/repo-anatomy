"""Phase 3: RepoAnatomy Parallel Deep-Dive workflow.

Fans out three specialized worker pools with per-item disk checkpointing,
structured metadata sidecars (*.meta.json), fault isolation, and a Phase 3
citation verification gate:
  1. Module Anatomists -> analysis/03_modules/<cluster-id>.md (+ .meta.json)
  2. Execution Tracers -> analysis/03_traces/<scenario-id>.md (+ .meta.json)
  3. Domain & Library Researchers -> profiles/<profile-id>/03_prereqs/<topic-id>.md (+ .meta.json)

Supports `prereqs_only=True` for /repo-anatomy-reedit (skips modules & traces).
"""

import json
import os
import subprocess
from pathlib import Path

run_dir = Path(args["run_dir"]).resolve()
repo_path = Path(args["repo_path"]).resolve()
profile_id = str(args.get("profile_id", "default"))
force = bool(args.get("force", False))
prereqs_only = bool(args.get("prereqs_only", False))
core_model = args.get("model", "inherit")
light_model = args.get("light_model", "flash")
analyst_type = args.get("analyst_type", "repo-anatomy-analyst")
researcher_type = args.get("researcher_type", "repo-anatomy-researcher")
cli_bin = str(args.get("cli_bin", "")).strip()

if not cli_bin:
    # Auto-discover sibling CLI binary relative to this script when omitted.
    script_root = Path(__file__).resolve().parents[3]
    for candidate_name in ("repo-anatomy-cli", "repo-anatomy-cli.exe"):
        cand = script_root / "bin" / candidate_name
        if cand.exists() and os.access(cand, os.X_OK):
            cli_bin = str(cand)
            break

recon = json.loads((run_dir / "analysis" / "01_recon.json").read_text(encoding="utf-8"))
profile_path = run_dir / "profiles" / profile_id / "reader_profile.json"
reader_profile = json.loads(profile_path.read_text(encoding="utf-8"))
language = reader_profile.get("language", "ko")

static_dir = run_dir / "analysis" / "00_static"
symbols_deps = json.loads((static_dir / "symbols_deps.json").read_text(encoding="utf-8"))
lib_usage = json.loads((static_dir / "lib_usage.json").read_text(encoding="utf-8"))
git_signals = json.loads((static_dir / "git_signals.json").read_text(encoding="utf-8"))

modules_dir = run_dir / "analysis" / "03_modules"
traces_dir = run_dir / "analysis" / "03_traces"
prereqs_dir = run_dir / "profiles" / profile_id / "03_prereqs"
for d in (modules_dir, traces_dir, prereqs_dir):
    d.mkdir(parents=True, exist_ok=True)

NOTE_SCHEMA = {
    "type": "object",
    "required": [
        "markdown",
        "key_takeaways",
        "symbols_covered",
        "must_keep_invariants",
        "pivotal_excerpts",
        "extension_seams",
    ],
    "properties": {
        "markdown": {"type": "string"},
        "key_takeaways": {"type": "array", "items": {"type": "string"}},
        "symbols_covered": {"type": "array", "items": {"type": "string"}},
        "must_keep_invariants": {"type": "array", "items": {"type": "string"}},
        "pivotal_excerpts": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["path", "start_line", "end_line", "symbol", "why_pivotal"],
                "properties": {
                    "path": {"type": "string"},
                    "start_line": {"type": "integer"},
                    "end_line": {"type": "integer"},
                    "symbol": {"type": "string"},
                    "why_pivotal": {"type": "string"},
                },
            },
        },
        "extension_seams": {"type": "array", "items": {"type": "string"}},
    },
}

REPAIR_SCHEMA = {
    "type": "object",
    "required": ["markdown"],
    "properties": {"markdown": {"type": "string"}},
}


def write_sidecar(out_file: Path, item_id: str, kind: str, res: dict) -> None:
    meta_file = out_file.with_suffix(".meta.json")
    payload = {
        "id": item_id,
        "kind": kind,
        "key_takeaways": res.get("key_takeaways", []),
        "symbols_covered": res.get("symbols_covered", []),
        "must_keep_invariants": res.get("must_keep_invariants", []),
        "pivotal_excerpts": res.get("pivotal_excerpts", []),
        "extension_seams": res.get("extension_seams", []),
    }
    meta_file.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def slice_symbols_for_paths(paths: list[str]) -> list[dict]:
    prefixes = [p.rstrip("/") for p in paths if p]
    matched = []
    for f in symbols_deps.get("files", []):
        fp = f.get("path", "")
        if any(fp == pre or fp.startswith(pre + "/") for pre in prefixes):
            matched.append(
                {
                    "path": fp,
                    "loc": f.get("loc", 0),
                    "is_test": f.get("is_test", False),
                    "imports": f.get("imports", [])[:20],
                    "symbols": f.get("symbols", [])[:30],
                }
            )
    matched.sort(key=lambda x: (bool(x.get("is_test")), -x.get("loc", 0), x.get("path", "")))
    return matched[:40]


def slice_edges_for_paths(paths: list[str]) -> list[dict]:
    prefixes = [p.rstrip("/") for p in paths if p]
    matched = []
    for e in symbols_deps.get("internal_edges", []):
        frm, to = e.get("from", ""), e.get("to", "")
        if any(
            frm == pre or frm.startswith(pre + "/") or to == pre or to.startswith(pre + "/")
            for pre in prefixes
        ):
            matched.append(e)
    return matched[:60]


def slice_git_for_paths(paths: list[str]) -> dict:
    prefixes = [p.rstrip("/") for p in paths if p]
    hotspots = [
        h
        for h in git_signals.get("hotspots", [])
        if any(h["path"] == pre or h["path"].startswith(pre + "/") for pre in prefixes)
    ]
    co_changes = [
        c
        for c in git_signals.get("co_change_pairs", [])
        if any(
            c["file_a"] == pre
            or c["file_a"].startswith(pre + "/")
            or c["file_b"] == pre
            or c["file_b"].startswith(pre + "/")
            for pre in prefixes
        )
    ]
    all_commits = git_signals.get("architectural_commits", [])
    cluster_commits = [
        c
        for c in all_commits
        if any(
            tp == pre or tp.startswith(pre + "/")
            for tp in c.get("top_paths", [])
            for pre in prefixes
        )
    ]
    if not cluster_commits:
        cluster_commits = all_commits[:6]
    return {
        "hotspots": hotspots[:10],
        "co_change_pairs": co_changes[:8],
        "architectural_commits": cluster_commits[:8],
    }


def match_lib_usage(prereq: dict) -> list[dict]:
    entries = lib_usage.get("entries", [])
    dep_names = {d.lower() for d in prereq.get("dependency_names", []) if d}
    usage_files = set(prereq.get("usage_files", []))
    name_tokens = [tok for tok in prereq.get("name", "").lower().replace("/", " ").replace("-", " ").split() if len(tok) >= 3]

    scored = []
    for e in entries:
        dep_low = e.get("dependency", "").lower()
        score = 0
        if dep_low in dep_names or any(dn in dep_low or dep_low in dn for dn in dep_names):
            score += 10
        overlap = len(usage_files.intersection(set(e.get("importing_files", []))))
        if overlap > 0:
            score += overlap * 3
        if any(tok in dep_low for tok in name_tokens):
            score += 2
        if score > 0:
            scored.append((score, e))
    scored.sort(key=lambda pair: -pair[0])
    return [e for _, e in scored[:6]]


async def dissect_module(cluster: dict) -> dict:
    cid = cluster["id"]
    out_file = modules_dir / f"{cid}.md"
    if out_file.exists() and not force:
        log(f"[skip] module checkpoint exists: {cid}")
        return {"id": cid, "status": "cached", "path": str(out_file)}

    tier = cluster.get("tier", "core")
    # Reserve light_model ONLY for peripheral index clusters; core and pattern both need full depth.
    model = light_model if tier == "peripheral" else core_model
    sym_slice = slice_symbols_for_paths(cluster.get("paths", []))
    edge_slice = slice_edges_for_paths(cluster.get("paths", []))
    git_slice = slice_git_for_paths(cluster.get("paths", []))

    if tier == "core":
        depth_instruction = (
            "CORE TIER (deep dissection): Read the actual implementation files thoroughly. Extract:\n"
            "1. **Core data structures, ownership/lifecycle & state transitions**: include an explicit state list / `stateDiagram-v2` or ASCII memory/byte/struct layout whenever stateful or binary.\n"
            "2. **Surgical verbatim code excerpts (1-3 excerpts, 6-18 lines each)**: copy the exact pivotal lines (key struct, dispatch loop, invariant guard, concurrency/memory/security trick) directly from `read_file` with verified `path/to/file.ext:start-end`.\n"
            "3. **Invariants, exact formulas/numeric bounds & subtle edge/failure cases** (e.g. exact retry/rollback guards, alignment math, buffer caps, timeouts, error paths).\n"
            "4. **Naive Approach vs. Actual Design (WHY)**: state what breaks concretely if implemented naively (OOM, race, rollback bug, drift, ABI crash) and why the authors chose this design (use comments or read-only `git log` clues).\n"
            "5. **Extension & Debugging Seams**: exact files that must be edited together (check `co_change_pairs`), concrete log strings / error codes / exception prefixes to grep when debugging, and relevant test files or build/test commands."
        )
    elif tier == "pattern":
        rep = cluster.get("representative_file", "")
        sibs = cluster.get("sibling_files", [])
        depth_instruction = (
            f"PATTERN TIER (80/20 compression): Deeply dissect ONLY the representative file `{rep}` "
            "(or the clearest primary implementation in paths), including 1-2 surgical verbatim code excerpts (6-18 lines), "
            "its invariants, Naive-vs-Actual rationale, and extension seams (how to add a new variant cleanly). "
            f"Then compress the sibling files ({sibs}) into a clean Markdown comparison table "
            "(Name | File | Key Difference) with tight `file:line` anchors (no cramped multi-bullet `<br>` cells)."
        )
    else:
        depth_instruction = (
            "PERIPHERAL TIER (compact index): Summarize the cluster's responsibility in 1 short paragraph "
            "plus a compact table of key entry files (File | Role | Key Symbols) with verified tight `file:line` pointers."
        )

    prompt = f"""Dissect module cluster `{cid}` ({cluster['name']}) in target repository `{repo_path}`.

Project summary: {recon.get('project_summary', '')}
Core system constraints: {json.dumps(recon.get('core_constraints', []), ensure_ascii=False)}
Cluster metadata: {json.dumps(cluster, ensure_ascii=False)}

{depth_instruction}

Static AST symbols & imports for this cluster:
```json
{json.dumps(sym_slice, ensure_ascii=False)}
```

Internal dependency edges touching this cluster:
```json
{json.dumps(edge_slice, ensure_ascii=False)}
```

Git churn, co-change coupling & architectural commit clues:
```json
{json.dumps(git_slice, ensure_ascii=False)}
```

Rules:
- Read real files under `{repo_path}` using `read_file` before stating any claim.
- Every structural claim, invariant, and design observation MUST cite exact repo-relative ``path/to/file.ext:line`` or ``path/to/file.ext:start-end`` paired with the symbol name. Keep line ranges tight (<= 60-100 lines when targeting a symbol). Never abbreviate paths to bare filenames.
- Populate `symbols_covered`, `must_keep_invariants` (exact safety rules/formulas that MUST NOT be dropped during book synthesis), `pivotal_excerpts`, and `extension_seams` accurately in the finish schema.
- Never emit raw LaTeX `$...$`. In Mermaid `sequenceDiagram`/`stateDiagram-v2`, never wrap labels in `"..."` and never use raw `<TypeName>` generics.
- Write markdown prose in language `{language}`, keeping code identifiers and paths verbatim.
- Strictly read-only. Return via `finish`."""
    try:
        res = await agent(
            prompt,
            schema=NOTE_SCHEMA,
            role=f"Module: {cluster['name']}",
            type_name=analyst_type,
            model=model,
        )
        out_file.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
        write_sidecar(out_file, cid, f"module:{tier}", res)
        log(f"[done] module {cid} ({tier})")
        return {"id": cid, "status": "ok", "path": str(out_file)}
    except Exception as exc:
        log(f"[error] module {cid}: {exc}")
        return {"id": cid, "status": "error", "error": str(exc)}


async def trace_scenario(scenario: dict) -> dict:
    sid = scenario["id"]
    out_file = traces_dir / f"{sid}.md"
    if out_file.exists() and not force:
        log(f"[skip] trace checkpoint exists: {sid}")
        return {"id": sid, "status": "cached", "path": str(out_file)}

    prompt = f"""Trace end-to-end execution scenario `{sid}` ({scenario['name']}) in target repository `{repo_path}`.

Project summary: {recon.get('project_summary', '')}
Core system constraints: {json.dumps(recon.get('core_constraints', []), ensure_ascii=False)}
Scenario spec: {json.dumps(scenario, ensure_ascii=False)}

Instructions:
1. Start at `{repo_path}/{scenario['entry_file']}` using `read_file` and follow the ACTUAL call chain step by step to the final output, return value, or side effect. Use read-only `rg` via `run_command` only to locate definitions/callers when needed.
2. Construct ONE **concrete sample input** (realistic HTTP request/headers/JSON body, CLI command, or concrete numeric frame/state parameters) and trace how that concrete data transforms at every hop!
3. Document every hop across module boundaries:
   - Step number, function/method symbol name, exact tight repo-relative ``path/to/file.ext:start-end``
   - Concrete data entering, state/data transformation, and output passed onward
   - Exact branches, validation guards, and failure/error exits (including exact HTTP status codes, error types, or log strings)
4. Include **1-2 surgical verbatim code excerpts (6-18 lines)** at the most pivotal decision/dispatch/guard points along the trace.
5. Include one clean Mermaid `sequenceDiagram` or `flowchart LR` summarizing the hop sequence:
   - Keep distinct trust boundaries as separate participants (e.g. NEVER merge `Browser` and `RP` into one participant).
   - In `sequenceDiagram`, **NEVER** wrap messages, `Note over`, or `alt`/`loop`/`opt` headers in `"..."` quotes!
   - Never put raw `<TypeName>` generics inside Mermaid labels.
6. Populate `symbols_covered`, `must_keep_invariants`, `pivotal_excerpts`, and `extension_seams` (debugging checkpoints/log strings for this flow) in the finish schema.
7. Never emit raw LaTeX `$...$`. Write markdown prose in language `{language}`, keeping identifiers and paths verbatim.
8. Strictly read-only. Never guess hops you did not read. Return via `finish`."""
    try:
        res = await agent(
            prompt,
            schema=NOTE_SCHEMA,
            role=f"Trace: {scenario['name']}",
            type_name=analyst_type,
            model=core_model,
        )
        out_file.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
        write_sidecar(out_file, sid, "trace", res)
        log(f"[done] trace {sid}")
        return {"id": sid, "status": "ok", "path": str(out_file)}
    except Exception as exc:
        log(f"[error] trace {sid}: {exc}")
        return {"id": sid, "status": "error", "error": str(exc)}


async def research_prereq(prereq: dict) -> dict:
    pid = prereq["id"]
    out_file = prereqs_dir / f"{pid}.md"
    if out_file.exists() and not force:
        log(f"[skip] prereq checkpoint exists: {pid}")
        return {"id": pid, "status": "cached", "path": str(out_file)}

    topic_prof = reader_profile.get("topics", {}).get(pid, {})
    calibrated_level = topic_prof.get("calibrated_level", "none")
    if reader_profile.get("zero_base_skip"):
        calibrated_level = "none"

    matched_usage = match_lib_usage(prereq)

    prompt = f"""Prepare a reader-calibrated prerequisite bridge for topic `{prereq['name']}` ({prereq['category']}) in repository `{repo_path}`.

Reader calibrated level for this topic: `{calibrated_level}`
Full topic profile note: {json.dumps(topic_prof, ensure_ascii=False)}
Reading goal: `{reader_profile.get('reading_goal', 'full_deep_understanding')}`
Why this repo needs this topic: {prereq.get('why_needed', '')}
Repo files using it: {json.dumps(prereq.get('usage_files', []), ensure_ascii=False)}
External library usage samples from static scan:
```json
{json.dumps(matched_usage, ensure_ascii=False)}
```

Instructions:
1. Calibrate strictly to `{calibrated_level}` (naturally — NEVER mention the reader's quiz or write "이미 알고 계시므로..."):
   - `none`: Teach the minimal mental model from scratch using **Problem -> Naive Failure -> Intuition -> Mechanism** plus **at least one concrete worked mini-example** (e.g., real decoded JSON/JWT payload, concrete numeric walkthrough table, or concrete before/after failure trace) scoped ONLY to what this repo relies on.
   - `concept`: Skip textbook definitions; explain exact runtime mechanics, lifecycle, non-obvious gotchas with a concrete edge-case example, and how this repo wires it up.
   - `production`: Skip fundamentals completely; focus ONLY on this repo's distinctive conventions, custom wrappers, version quirks, or pitfalls.
2. Read at least 1-2 files from `usage_files` under `{repo_path}` via `read_file`, anchor your explanation to tight repo-relative ``path/to/file.ext:start-end`` call sites paired with symbol names, and include **at least 1 surgical verbatim code excerpt (5-15 lines)** showing real repo usage.
3. If an external library's semantics, lifecycle, or version behavior is non-obvious, verify with `search_web` against official docs.
4. Populate `symbols_covered`, `must_keep_invariants`, `pivotal_excerpts`, and `extension_seams` in the finish schema.
5. Never emit raw LaTeX `$...$`. In Mermaid `sequenceDiagram`/`stateDiagram-v2`, never wrap labels in `"..."` and never use raw `<TypeName>` generics.
6. Write markdown prose in language `{language}`, keeping identifiers and paths verbatim. Return via `finish`."""
    # Use core_model across all prerequisite levels (production/concept need high discernment too).
    try:
        res = await agent(
            prompt,
            schema=NOTE_SCHEMA,
            role=f"Prereq: {prereq['name']}",
            type_name=researcher_type,
            model=core_model,
        )
        out_file.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
        write_sidecar(out_file, pid, f"prereq:{calibrated_level}", res)
        log(f"[done] prereq {pid} (level={calibrated_level})")
        return {"id": pid, "status": "ok", "path": str(out_file)}
    except Exception as exc:
        log(f"[error] prereq {pid}: {exc}")
        return {"id": pid, "status": "error", "error": str(exc)}


def verify_dir_citations(target_dir: Path) -> dict:
    if not cli_bin or not target_dir.exists():
        return {"checked_docs": 0, "total_citations": 0, "valid_citations": 0, "invalid_citations": 0, "issues": []}
    proc = subprocess.run(
        [cli_bin, "verify-citations", str(repo_path), str(target_dir), "--no-fail"],
        capture_output=True,
        text=True,
        check=False,
    )
    if not proc.stdout.strip():
        return {"checked_docs": 0, "total_citations": 0, "valid_citations": 0, "invalid_citations": 0, "issues": []}
    return json.loads(proc.stdout)


async def repair_note_citations(item: tuple[Path, list[dict]]) -> dict:
    note_path, issues = item
    prompt = f"""Repair ONLY the invalid `file:line` citations in Phase 3 note `{note_path}` against target repository `{repo_path}`.

Invalid citations detected deterministically:
```json
{json.dumps(issues, ensure_ascii=False, indent=2)}
```

Instructions:
1. Read `{note_path}` via `read_file`.
2. For each invalid citation, verify the real repo-relative path and exact line numbers under `{repo_path}` via `read_file` (or read-only `rg` via `run_command`). Replace bare filenames (`models.go:10`) with full repo-relative paths (`internal/store/models.go:10`), and fix any out-of-bounds line ranges.
3. Preserve all other prose, code excerpts, and structure intact. Return the complete corrected markdown via `finish`."""
    try:
        res = await agent(
            prompt,
            schema=REPAIR_SCHEMA,
            role=f"Fix Citations: {note_path.name}",
            type_name=analyst_type,
            model=core_model,
        )
        note_path.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
        log(f"[repaired citations] {note_path.name}")
        return {"path": str(note_path), "status": "repaired"}
    except Exception as exc:
        log(f"[error repairing citations] {note_path.name}: {exc}")
        return {"path": str(note_path), "status": "error", "error": str(exc)}


results = {"modules": [], "traces": [], "prereqs": []}

if not prereqs_only:
    phase("Module Dissection (Fan-out)")
    results["modules"] = await parallel(recon.get("module_clusters", []), dissect_module)

    phase("Execution Traces (Fan-out)")
    results["traces"] = await parallel(recon.get("scenarios", []), trace_scenario)
else:
    log("prereqs_only=True: reusing existing analysis/03_modules and analysis/03_traces")

phase(f"Prerequisite Research (Profile: {profile_id})")
results["prereqs"] = await parallel(recon.get("prerequisites", []), research_prereq)

citation_gate = {"checked": False, "initial_invalid": 0, "remaining_invalid": 0, "repaired_files": 0}
if cli_bin:
    phase("Phase 3 Citation Verification Gate")
    dirs_to_check = [prereqs_dir] if prereqs_only else [modules_dir, traces_dir, prereqs_dir]
    offending: list[tuple[Path, list[dict]]] = []
    initial_invalid = 0
    for d in dirs_to_check:
        rep = verify_dir_citations(d)
        initial_invalid += rep.get("invalid_citations", 0)
        by_doc: dict[str, list[dict]] = {}
        for iss in rep.get("issues", []):
            by_doc.setdefault(iss["source_doc"], []).append(iss)
        for doc_rel, doc_issues in sorted(by_doc.items()):
            p = d / doc_rel
            if p.exists():
                offending.append((p, doc_issues))
    citation_gate["checked"] = True
    citation_gate["initial_invalid"] = initial_invalid

    if offending:
        log(f"[citation-gate] found {initial_invalid} invalid citations across {len(offending)} note(s); repairing...")
        repairs = await parallel(offending, repair_note_citations)
        citation_gate["repaired_files"] = sum(1 for r in repairs if r.get("status") == "repaired")
        remaining = sum(verify_dir_citations(d).get("invalid_citations", 0) for d in dirs_to_check)
        citation_gate["remaining_invalid"] = remaining
        log(f"[citation-gate] remaining invalid citations after repair: {remaining}")
    else:
        log("[citation-gate] 0 invalid citations across Phase 3 notes.")

errors = [
    item
    for group in results.values()
    for item in group
    if item.get("status") == "error"
]
summary = {
    "profile_id": profile_id,
    "modules_count": len(results["modules"]),
    "traces_count": len(results["traces"]),
    "prereqs_count": len(results["prereqs"]),
    "error_count": len(errors),
    "errors": errors,
    "citation_gate": citation_gate,
}
print(json.dumps(summary, ensure_ascii=False, indent=2))
