"""Phase 3: RepoAnatomy Parallel Deep-Dive workflow.

Fans out three specialized worker pools with per-item disk checkpointing and
fault isolation (one failed worker never cancels siblings):
  1. Module Anatomists -> analysis/03_modules/<cluster-id>.md (profile-independent)
  2. Execution Tracers -> analysis/03_traces/<scenario-id>.md (profile-independent)
  3. Domain & Library Researchers -> profiles/<profile-id>/03_prereqs/<topic-id>.md (profile-tailored)

Supports `prereqs_only=True` for /repo-anatomy-reedit (skips modules & traces).
"""

import json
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
    "required": ["markdown", "key_takeaways"],
    "properties": {
        "markdown": {"type": "string"},
        "key_takeaways": {"type": "array", "items": {"type": "string"}},
    },
}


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
                    "imports": f.get("imports", [])[:20],
                    "symbols": f.get("symbols", [])[:30],
                }
            )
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
    return {"hotspots": hotspots[:10], "architectural_commits": git_signals.get("architectural_commits", [])[:6]}


async def dissect_module(cluster: dict) -> dict:
    cid = cluster["id"]
    out_file = modules_dir / f"{cid}.md"
    if out_file.exists() and not force:
        log(f"[skip] module checkpoint exists: {cid}")
        return {"id": cid, "status": "cached", "path": str(out_file)}

    tier = cluster.get("tier", "core")
    model = core_model if tier == "core" else light_model
    sym_slice = slice_symbols_for_paths(cluster.get("paths", []))
    edge_slice = slice_edges_for_paths(cluster.get("paths", []))
    git_slice = slice_git_for_paths(cluster.get("paths", []))

    if tier == "core":
        depth_instruction = (
            "CORE TIER (deep dissection): Read the actual implementation files thoroughly. "
            "Extract: (1) core data structures & ownership/lifecycle, (2) state transitions & control flow, "
            "(3) invariants & implicit assumptions, (4) error/edge handling, and (5) Design Rationale (WHY this design, "
            "using comments or read-only `git log` clues if helpful)."
        )
    elif tier == "pattern":
        rep = cluster.get("representative_file", "")
        sibs = cluster.get("sibling_files", [])
        depth_instruction = (
            f"PATTERN TIER (80/20 compression): Deeply dissect ONLY the representative file `{rep}` "
            f"(or the clearest primary implementation in paths). Then compress the sibling files ({sibs}) "
            "into a concise Markdown comparison table (Name | File | Key Difference) without repeating boilerplate."
        )
    else:
        depth_instruction = (
            "PERIPHERAL TIER (compact index): Summarize the cluster's responsibility in 1 short paragraph "
            "plus a compact table of key entry files (File | Role) with verified file:line pointers."
        )

    prompt = f"""Dissect module cluster `{cid}` ({cluster['name']}) in target repository `{repo_path}`.

Project summary: {recon.get('project_summary', '')}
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

Git churn / architectural commit clues:
```json
{json.dumps(git_slice, ensure_ascii=False)}
```

Rules:
- Read real files under `{repo_path}` using `read_file` before stating any claim.
- Every structural claim, invariant, and design observation MUST cite exact repo-relative ``path/to/file.ext:line`` or ``path/to/file.ext:start-end``.
- Write markdown prose in language `{language}`, keeping code identifiers and paths verbatim.
- Strictly read-only. Return your structured dissection via `finish`.
"""
    try:
        res = await agent(
            prompt,
            schema=NOTE_SCHEMA,
            role=f"Module: {cluster['name']}",
            type_name=analyst_type,
            model=model,
        )
        out_file.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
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
Scenario spec: {json.dumps(scenario, ensure_ascii=False)}

Instructions:
1. Start at `{repo_path}/{scenario['entry_file']}` using `read_file` and follow the ACTUAL call chain step by step to the final output, return value, or side effect. Use read-only `rg` via `run_command` only to locate definitions/callers when needed.
2. Document every hop across module boundaries:
   - Step number, function/method name, exact repo-relative ``path/to/file.ext:start-end``
   - What input data arrives, how state or data transforms, and what gets passed onward
   - Key branches, validation checks, or failure exits along the path
3. Include one clean Mermaid `sequenceDiagram` or `flowchart LR` summarizing the hop sequence (quote labels with special characters).
4. Write markdown prose in language `{language}`, keeping identifiers and paths verbatim.
5. Strictly read-only. Never guess hops you did not read. Return via `finish`.
"""
    try:
        res = await agent(
            prompt,
            schema=NOTE_SCHEMA,
            role=f"Trace: {scenario['name']}",
            type_name=analyst_type,
            model=core_model,
        )
        out_file.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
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

    # Match relevant external library usage samples if available.
    name_lower = prereq["name"].lower()
    matched_usage = [
        e
        for e in lib_usage.get("entries", [])
        if e["dependency"].lower() in name_lower or name_lower in e["dependency"].lower()
    ][:5]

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
1. Calibrate strictly to `{calibrated_level}`:
   - `none`: Teach the minimal mental model from scratch with a concrete analogy/mini-example, covering ONLY what is needed to understand this repo.
   - `concept`: Skip textbook intro; explain the exact runtime mechanics, lifecycle, pitfalls, and how this repo integrates it.
   - `production`: Skip basics completely; focus ONLY on this repo's distinctive conventions, wrappers, or non-obvious usage patterns.
2. Read at least 1-2 files from `usage_files` under `{repo_path}` via `read_file` and anchor your explanation to real ``path/to/file.ext:line`` call sites.
3. If an external library's semantics need verification, use `search_web` for official docs.
4. Write markdown prose in language `{language}`, keeping identifiers and paths verbatim.
5. Return via `finish`.
"""
    model = core_model if calibrated_level == "none" else light_model
    try:
        res = await agent(
            prompt,
            schema=NOTE_SCHEMA,
            role=f"Prereq: {prereq['name']}",
            type_name=researcher_type,
            model=model,
        )
        out_file.write_text(res["markdown"].strip() + "\n", encoding="utf-8")
        log(f"[done] prereq {pid} (level={calibrated_level})")
        return {"id": pid, "status": "ok", "path": str(out_file)}
    except Exception as exc:
        log(f"[error] prereq {pid}: {exc}")
        return {"id": pid, "status": "error", "error": str(exc)}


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
}
print(json.dumps(summary, ensure_ascii=False, indent=2))
