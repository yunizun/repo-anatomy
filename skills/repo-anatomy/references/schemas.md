# RepoAnatomy Checkpoint Schemas

All artifacts live outside the target repository under:
`~/.gemini/antigravity/repo-anatomy/<repo-slug>-<commit-short>/`

## 1. `analysis/01_recon.json`

Produced by Phase 1 (`workflow_recon.py`). Profile-independent and reusable across readers.

```json
{
  "project_summary": "One-paragraph verified description of what this repository does.",
  "core_constraints": [
    "2-4 fundamental physical, security, memory, protocol, or operational constraints that explain why the architecture looks the way it does."
  ],
  "system_boundaries": {
    "inputs": ["CLI args / HTTP requests / config files"],
    "outputs": ["Generated artifacts / DB writes / API responses"],
    "external_systems": ["Databases, third-party APIs, OS services"]
  },
  "module_clusters": [
    {
      "id": "core-engine",
      "name": "Core Execution Engine",
      "tier": "core",
      "paths": ["internal/engine/", "internal/state/"],
      "representative_file": "internal/engine/runner.go",
      "sibling_files": [],
      "rationale": "Owns primary state machine and highest fan-in hub."
    }
  ],
  "prerequisites": [
    {
      "id": "event-sourcing",
      "name": "Event Sourcing & Projection",
      "category": "domain",
      "dependency_names": ["github.com/example/eventstore"],
      "why_needed": "Core state transitions are replayed from append-only events.",
      "usage_files": ["internal/store/log.go"],
      "quiz_question": "In this pattern, how is current aggregate state typically reconstructed after a restart?",
      "quiz_options": [
        "By replaying persisted events (optionally from a snapshot)",
        "By querying a normalized SQL view updated in place",
        "By deserializing the last HTTP response cache"
      ],
      "quiz_answer_index": 0
    }
  ],
  "scenarios": [
    {
      "id": "cli-scan-flow",
      "name": "End-to-End Scan Command",
      "entry_file": "cmd/app/main.go",
      "trigger": "User invokes `app scan ./target`",
      "expected_outcome": "Writes static analysis JSON checkpoints to output directory."
    }
  ]
}
```

## 2. `profiles/<profile-id>/reader_profile.json`

Produced by Phase 2 (Main Agent via `ask_question`). Swappable without re-running `analysis/`.

```json
{
  "profile_id": "default",
  "created_at": "2026-12-11T00:00:00Z",
  "language": "ko",
  "zero_base_skip": false,
  "reading_goal": "full_deep_understanding",
  "focus_area": "",
  "topics": {
    "event-sourcing": {
      "name": "Event Sourcing & Projection",
      "category": "domain",
      "self_reported": "concept",
      "quiz_result": "incorrect",
      "calibrated_level": "none",
      "notes": "Treat from first principles; missed snapshot/replay mechanism."
    }
  }
}
```

Calibration rules:
- `self_reported` values: `"none"` | `"concept"` | `"production"`
- `reading_goal` values: `"full_deep_understanding"` | `"modify_specific_area"` | `"architecture_overview"`
- If `zero_base_skip` is `true`, every prerequisite gets `calibrated_level: "none"`.
- If a calibration mini-quiz question is answered incorrectly, downgrade `calibrated_level` by one step (`production -> concept`, `concept -> none`) and note the gap.

## 3. Phase 3 Sidecars (`*.meta.json`)

Produced alongside every `analysis/03_modules/<id>.md`, `analysis/03_traces/<id>.md`, and `profiles/<profile-id>/03_prereqs/<id>.md` by `workflow_deep_dive.py`. Feeds the Stage 1 Book Architect and Stage 3 Grounded Fidelity Verifier without re-reading raw markdown walls.

```json
{
  "id": "core-engine",
  "kind": "module",
  "key_takeaways": ["Concise verified findings"],
  "symbols_covered": ["Engine", "Engine.Transition", "VerifyEvent"],
  "must_keep_invariants": ["Exact safety/correctness invariant or formula that must survive synthesis"],
  "pivotal_excerpts": [
    {
      "path": "internal/engine/runner.go",
      "start_line": 42,
      "end_line": 58,
      "symbol": "Engine.Transition",
      "why_pivotal": "Shows optimistic lock retry and rollback prevention"
    }
  ],
  "extension_seams": [
    "To add a new state handler: register in internal/engine/registry.go:18-40 and add table test in runner_test.go"
  ]
}
```

## 4. `profiles/<profile-id>/04_blueprint.json`

Produced by Stage 1 Book Architect inside `workflow_synthesize.py` before any chapter prose is written. Locks book structure, single-source-of-truth mechanism ownership, fact-retention checklists, terminology glossary, running worked example, and visual/code-excerpt plans across all 5 fresh-context chapter authors.

```json
{
  "book_title": "Human book title (no internal pipeline tags)",
  "running_example": "Concrete user/request/data story threaded across Chapters 2-5",
  "voice_and_style_rules": ["Concrete voice register and banned translationese"],
  "terminology_glossary": [
    {
      "term": "Structured jti",
      "preferred_form": "구조화 jti",
      "first_defined_section": "2.5",
      "avoid_forms": ["정형화된 jti"]
    }
  ],
  "mechanism_ownership": [
    {
      "mechanism": "Transactional webhook outbox & backoff",
      "canonical_chapter": "02_prerequisites.md",
      "canonical_section": "2.6",
      "backref_chapters": ["03_execution_traces.md", "04_module_dissection.md"]
    }
  ],
  "chapters": [
    {
      "chapter_file": "01_big_picture.md",
      "title": "1장. 프롤로그와 시스템 조감도",
      "goal_emphasis": "Tailored to reading_goal & focus_area",
      "sections": [
        {"id": "1.1", "heading": "왜 이 시스템이 존재하는가", "summary": "..."}
      ],
      "assigned_notes": ["..."],
      "must_keep_facts": ["Critical invariants/formulas that must not be dropped"],
      "required_code_excerpts": ["internal/foo/bar.go:10-25 (why)"],
      "required_visuals": ["ASCII 256 MiB memory bar", "Mermaid architecture diagram"],
      "bridge_to_next": "One specific narrative bridge into the next chapter's actual topic"
    }
  ]
}
```

## 5. `profiles/<profile-id>/05_audit_log.json`

Produced by Phase 5 (`workflow_synthesize.py`). Stores each verification round's deterministic `markdown_fix`, `citations`, and `lint_guide` reports alongside `grounded_fidelity` and `blind_audit` findings.
