"""Phase 1: RepoAnatomy Recon workflow.

Reads deterministic Phase 0 static analysis outputs (00_static/*.json),
inspects key docs/entrypoints/hubs via repo-anatomy-analyst, and writes
analysis/01_recon.json with core constraints, 80/20 module clusters,
prerequisites (with dependency_names and calibration quiz candidates),
and 3-5 representative execution scenarios.
"""

import json
from pathlib import Path

run_dir = Path(args["run_dir"]).resolve()
repo_path = Path(args["repo_path"]).resolve()
force = bool(args.get("force", False))
model_tier = args.get("model", "inherit")
agent_type = args.get("analyst_type", "repo-anatomy-analyst")

static_dir = run_dir / "analysis" / "00_static"
recon_path = run_dir / "analysis" / "01_recon.json"


def load_json(path: Path) -> dict:
    if not path.exists():
        return {}
    return json.loads(path.read_text(encoding="utf-8"))


def compact_static_digest() -> str:
    meta = load_json(run_dir / "meta.json")
    tree = load_json(static_dir / "tree_stats.json")
    manifests = load_json(static_dir / "manifests.json")
    sym_deps = load_json(static_dir / "symbols_deps.json")
    lib_usage = load_json(static_dir / "lib_usage.json")
    git_sig = load_json(static_dir / "git_signals.json")

    digest = {
        "meta": meta,
        "tree_stats": {
            "total_files": tree.get("total_files", 0),
            "total_loc": tree.get("total_loc", 0),
            "prod_files": tree.get("prod_files", 0),
            "prod_loc": tree.get("prod_loc", 0),
            "test_files": tree.get("test_files", 0),
            "test_loc": tree.get("test_loc", 0),
            "languages": tree.get("languages") or {},
            "key_docs": (tree.get("key_docs") or [])[:20],
            "top_directories": (tree.get("top_directories") or [])[:35],
            "entrypoint_candidates": (tree.get("entrypoint_candidates") or [])[:25],
        },
        "manifests": (manifests.get("manifests") or [])[:15],
        "top_hubs": (sym_deps.get("top_hubs") or [])[:30],
        "internal_edges_sample": (sym_deps.get("internal_edges") or [])[:120],
        "lib_usage": (lib_usage.get("entries") or [])[:25],
        "git_signals": {
            "analyzed_commits": git_sig.get("analyzed_commits", 0),
            "hotspots": (git_sig.get("hotspots") or [])[:20],
            "co_change_pairs": (git_sig.get("co_change_pairs") or [])[:15],
            "architectural_commits": (git_sig.get("architectural_commits") or [])[:12],
        },
    }
    return json.dumps(digest, ensure_ascii=False, indent=2)


RECON_SCHEMA = {
    "type": "object",
    "required": [
        "project_summary",
        "core_constraints",
        "system_boundaries",
        "module_clusters",
        "prerequisites",
        "scenarios",
    ],
    "properties": {
        "project_summary": {"type": "string"},
        "core_constraints": {
            "type": "array",
            "items": {"type": "string"},
        },
        "system_boundaries": {
            "type": "object",
            "required": ["inputs", "outputs", "external_systems"],
            "properties": {
                "inputs": {"type": "array", "items": {"type": "string"}},
                "outputs": {"type": "array", "items": {"type": "string"}},
                "external_systems": {"type": "array", "items": {"type": "string"}},
            },
        },
        "module_clusters": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["id", "name", "tier", "paths", "rationale"],
                "properties": {
                    "id": {"type": "string"},
                    "name": {"type": "string"},
                    "tier": {"type": "string", "enum": ["core", "pattern", "peripheral"]},
                    "paths": {"type": "array", "items": {"type": "string"}},
                    "representative_file": {"type": "string"},
                    "sibling_files": {"type": "array", "items": {"type": "string"}},
                    "rationale": {"type": "string"},
                },
            },
        },
        "prerequisites": {
            "type": "array",
            "items": {
                "type": "object",
                "required": [
                    "id",
                    "name",
                    "category",
                    "dependency_names",
                    "why_needed",
                    "usage_files",
                    "quiz_question",
                    "quiz_options",
                    "quiz_answer_index",
                ],
                "properties": {
                    "id": {"type": "string"},
                    "name": {"type": "string"},
                    "category": {"type": "string", "enum": ["domain", "library", "paradigm"]},
                    "dependency_names": {"type": "array", "items": {"type": "string"}},
                    "why_needed": {"type": "string"},
                    "usage_files": {"type": "array", "items": {"type": "string"}},
                    "quiz_question": {"type": "string"},
                    "quiz_options": {"type": "array", "items": {"type": "string"}},
                    "quiz_answer_index": {"type": "integer"},
                },
            },
        },
        "scenarios": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["id", "name", "entry_file", "trigger", "expected_outcome"],
                "properties": {
                    "id": {"type": "string"},
                    "name": {"type": "string"},
                    "entry_file": {"type": "string"},
                    "trigger": {"type": "string"},
                    "expected_outcome": {"type": "string"},
                },
            },
        },
    },
}

phase("Recon")

if recon_path.exists() and not force:
    log(f"Reusing existing recon checkpoint: {recon_path}")
    recon = load_json(recon_path)
else:
    digest_text = compact_static_digest()
    prompt = f"""Perform Phase 1 Recon for RepoAnatomy on target repository: {repo_path}

You are given deterministic Phase 0 static analysis facts below (tree_stats including prod/test split and key_docs, manifests, AST hub files, internal edges, external library usage, git churn/co-change signals).

Instructions:
1. Read the repository README / architecture docs / schemas listed in `key_docs` (if present) and 2-5 highest-signal entrypoints/hub files using `read_file` under `{repo_path}` to confirm real boundaries and design rationale without guessing from filenames.
2. Identify 2-4 `core_constraints`: the real physical, memory, concurrency, security, protocol, legal, or operational forces that explain WHY this codebase is shaped the way it is.
3. Partition the codebase into 4-10 cohesive `module_clusters` using the 80/20 density principle:
   - `core` (top ~20%): skeleton, primary domain models, core state/control flow, key abstractions.
   - `pattern`: repetitive handlers/adapters/plugins where explaining ONE `representative_file` deeply and indexing `sibling_files` in a table is better than repeating boilerplate.
   - `peripheral`: utilities, scripts, configs, or secondary glue.
   Use clean kebab-case `id` values and readable human `name` values (without `[Core]`/`[Pattern]` prefixes).
4. Identify 4-8 essential `prerequisites` (`domain`, `library`, or `paradigm`) that a reader MUST understand to follow this repository.
   - Populate `dependency_names` with exact manifest package/module names from `manifests`/`lib_usage` if tied to external dependencies (or `[]` for pure domain/paradigm concepts).
   - Populate `usage_files` with 2-5 real repo-relative paths where this prerequisite actually manifests.
   - Include a crisp 1-question conceptual calibration check (`quiz_question`, 3 concise `quiz_options`, and 0-based `quiz_answer_index`) testing a principle this repo actually relies on (not trivia).
5. Select 3-5 representative end-to-end `scenarios` spanning distinct primary user/system flows from a real `entry_file` to final output or storage (avoid picking two scenarios that trace almost identical lifecycles).
6. Keep all file paths repo-relative. Never modify any file.

Phase 0 Static Facts Digest:
```json
{digest_text}
```
"""
    recon = await agent(
        prompt,
        schema=RECON_SCHEMA,
        role="Recon Architect",
        type_name=agent_type,
        model=model_tier,
    )
    recon_path.parent.mkdir(parents=True, exist_ok=True)
    recon_path.write_text(json.dumps(recon, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    log(f"Saved recon checkpoint: {recon_path}")

summary = {
    "recon_path": str(recon_path),
    "core_constraints": len(recon.get("core_constraints", [])),
    "module_clusters": len(recon.get("module_clusters", [])),
    "prerequisites": [
        {"id": p["id"], "name": p["name"], "category": p["category"]}
        for p in recon.get("prerequisites", [])
    ],
    "scenarios": [s["id"] for s in recon.get("scenarios", [])],
}
print(json.dumps(summary, ensure_ascii=False, indent=2))
