---
name: repo-anatomy-reedit
description: >-
  Re-calibrate and regenerate a RepoAnatomy textbook guide for a new or updated
  reader_profile by reusing existing code dissection checkpoints (00_static,
  01_recon, 03_modules, 03_traces) without re-analyzing the codebase. Use when
  the user invokes /repo-anatomy-reedit or asks to rewrite an existing
  RepoAnatomy guide for a different background level.
---

# RepoAnatomy Re-Edit (Profile Swap)

Regenerate a tailored guide for a **new `reader_profile`** while reusing 100% of the profile-independent code dissection stored under `<run_dir>/analysis/`.

## Procedure

1. **Locate `<run_dir>`**:
   - If the user did not specify a checkpoint directory, list `~/.gemini/antigravity/repo-anatomy/` with `run_command` and let the user pick one if multiple exist.
   - Read `<run_dir>/meta.json` and `<run_dir>/analysis/01_recon.json` to confirm `<repo_path>` and confirm `analysis/03_modules/` and `analysis/03_traces/` exist.
2. **Calibrate new `reader_profile`** (Phase 2):
   - Follow Phase 2 of [repo-anatomy SKILL.md](../repo-anatomy/SKILL.md) using `ask_question` to determine the new reader's goal, known prerequisites, and calibration quiz results.
   - Save `<run_dir>/profiles/<new_profile_id>/reader_profile.json` (pick a distinct `new_profile_id`, e.g., `"zero-base"`, `"backend-senior"`, or user-chosen name).
3. **Re-run prerequisite research ONLY** (Phase 3 partial):
   - Resolve `<PLUGIN_ROOT>` (two levels above this `SKILL.md`).
   - Call `run_workflow`:
     - `ScriptPath`: `"<PLUGIN_ROOT>/skills/repo-anatomy/scripts/workflow_deep_dive.py"`
     - `Description`: `"RepoAnatomy Re-Edit: Calibrated prerequisite research"`
     - `Args`: `{"run_dir": "<run_dir>", "repo_path": "<repo_path>", "profile_id": "<new_profile_id>", "prereqs_only": true, "cli_bin": "<PLUGIN_ROOT>/bin/repo-anatomy-cli (or repo-anatomy-cli.exe on Windows)"}`
4. **Re-synthesize, verify citations, and blind-audit** (Phase 4–5):
   - Call `run_workflow`:
     - `ScriptPath`: `"<PLUGIN_ROOT>/skills/repo-anatomy/scripts/workflow_synthesize.py"`
     - `Description`: `"RepoAnatomy Re-Edit: Synthesize and blind-audit guide for new profile"`
     - `Args`:
       ```json
       {
         "run_dir": "<run_dir>",
         "repo_path": "<repo_path>",
         "profile_id": "<new_profile_id>",
         "cli_bin": "<PLUGIN_ROOT>/bin/repo-anatomy-cli (or repo-anatomy-cli.exe on Windows)",
         "max_audit_rounds": 2
       }
       ```
5. **Deliver**: Return clickable `file://` links to the new `BOOK.html`, `GUIDE.md`, `chapters/`, `04_blueprint.json`, and `05_audit_log.json`, plus citation, `lint-guide`, fidelity audit, and blind audit results.
