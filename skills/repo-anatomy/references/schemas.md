# RepoAnatomy Checkpoint Schemas

All artifacts live outside the target repository under:
`~/.gemini/antigravity/repo-anatomy/<repo-slug>-<commit-short>/`

## 1. `analysis/01_recon.json`

Produced by Phase 1 (`workflow_recon.py`). Profile-independent and reusable across readers.

```json
{
  "project_summary": "One-paragraph verified description of what this repository does.",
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

## 3. `profiles/<profile-id>/05_audit_log.json`

Produced by Phase 5 (`workflow_synthesize.py`). Stores each verification round's deterministic citation report and blind persona audit findings.
