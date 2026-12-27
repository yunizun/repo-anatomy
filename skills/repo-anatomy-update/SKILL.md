---
name: repo-anatomy-update
description: >-
  Update, translate, edit, re-calibrate, or re-render an existing RepoAnatomy
  guide (GUIDE.md / BOOK.html) while reusing existing code dissection
  checkpoints (00_static, 01_recon, 03_modules, 03_traces). Use when the user
  invokes /repo-anatomy-update OR asks in normal chat to modify an existing
  RepoAnatomy guide — such as switching language ("한국어로 바꿔줘",
  "영어로 바꿔줘", "translate to Korean/English"), changing reader depth or
  background level ("초보자 수준으로 다시 써줘", "시니어 관점으로"), editing
  specific chapters, explanations, or Mermaid diagrams, re-rendering BOOK.html,
  or updating a guide for a newer commit.
---

# RepoAnatomy Update

Update an existing RepoAnatomy guide via `/repo-anatomy-update` **or natural-language chat** without needlessly re-dissecting the codebase.

Read [guide_spec.md](../repo-anatomy/references/guide_spec.md) and [schemas.md](../repo-anatomy/references/schemas.md) when modifying prose or `reader_profile.json`.

## Locating Assets & Target Guide

1. **Plugin root**: Resolve `<PLUGIN_ROOT>` two levels above this `SKILL.md`, and `<CLI_BIN>` as `<PLUGIN_ROOT>/bin/repo-anatomy-cli` (`repo-anatomy-cli.exe` on Windows).
2. **Locate `<run_dir>` and `<profile_id>`**:
   - Prefer the guide already referenced in the current conversation, or match the active workspace against `~/.gemini/antigravity/repo-anatomy/*`.
   - If ambiguous, list `~/.gemini/antigravity/repo-anatomy/` with `run_command` and let the user choose.
   - Read `<run_dir>/meta.json` to get `<repo_path>` and `<commit_short>`, and `<run_dir>/profiles/<profile_id>/reader_profile.json` to inspect current `language`, `reading_goal`, and `topics`.
3. **Read-only rule**: Never create, modify, or delete any file inside `<repo_path>`.

---

## Route by Request Type (Smallest Necessary Work)

Pick the lightest path that fully satisfies the user's request — never run a full multi-agent pipeline or re-quiz the user when a targeted update suffices.

### Path A: Re-render `BOOK.html` Only
*Triggers: "BOOK.html 다시 빌드해줘", "새 UI로 다시 렌더링해줘", "re-render the book".*

Run the CLI directly:
```bash
"<CLI_BIN>" render-book "<repo_path>" "<run_dir>/profiles/<profile_id>/04_guide"
```

### Path B: Language Switch (e.g., "한국어로 바꿔줘" / "영어로 바꿔줘")
*Triggers: any natural-chat request to switch or translate an existing guide's language (`ko` ↔ `en` or another language).*

1. **Skip Phase 2 calibration quiz.** Reuse the existing `reader_profile.json` calibration (`topics`, `reading_goal`, `focus_area`).
2. Update `language` in `reader_profile.json` (`"ko"` or `"en"`). Edit the current profile in-place unless the user asks to keep the original alongside (in which case copy to a new `<profile_id>-<lang>` directory).
3. **Fast translation path (default when `chapters/*.md` already exist)**:
   - Translate each file in `04_guide/chapters/*.md` (parallel subagents or direct edits) while preserving:
     - Every verified `file:line` citation, verbatim code excerpt, identifier, command, and error string.
     - Valid Mermaid syntax and localized evidence strip labels (`> **코드 근거**:` for Korean, `> **Code Evidence**:` for English).
     - CommonMark emphasis rules from [guide_spec.md](../repo-anatomy/references/guide_spec.md) (especially Korean particles after bold spans).
   - Run the **Deterministic Verification & Rebuild Gate** below.
4. *(Only if the user explicitly asks for a full from-scratch rewrite + dual-lens audit in the new language, run `workflow_synthesize.py` with `"force": true` instead of direct translation.)*

### Path C: Targeted Chapter, Section, or Diagram Edit
*Triggers: "3장 에러 흐름 더 자세히 써줘", "2장 쉽게 풀어줘", "다이어그램 수정해줘", "오타/설명 고쳐줘".*

1. Read only the affected `04_guide/chapters/*.md` and any `<repo_path>` source files needed to verify exact behavior and line numbers.
2. Edit the target chapter(s) directly, following [guide_spec.md](../repo-anatomy/references/guide_spec.md).
3. Run the **Deterministic Verification & Rebuild Gate** below.

### Path D: Reader Profile / Depth / Reading-Goal Recalibration
*Triggers: `/repo-anatomy-update` without a narrow edit, "초보자/제로베이스 수준으로 다시 써줘", "시니어 관점으로 재편집", "특정 영역 수정 목표로 바꿔줘".*

Confirm `<run_dir>/analysis/03_modules/` and `analysis/03_traces/` exist (100% reused).

1. **Calibrate updated `reader_profile.json`**:
   - Ask only what changed via `ask_question` (follow Phase 2 of [repo-anatomy SKILL.md](../repo-anatomy/SKILL.md)). Skip the quiz if the user requested `"전부 모름"` / `"zero base"` or changed only `reading_goal` / `focus_area`.
   - Save `<run_dir>/profiles/<new_profile_id>/reader_profile.json` (use a distinct `<new_profile_id>` like `"zero-base"` or `"backend-senior"`, or update in-place if requested).
2. **Re-run prerequisite research only** (`workflow_deep_dive.py`):
   - Call `run_workflow`:
     - `ScriptPath`: `"<PLUGIN_ROOT>/skills/repo-anatomy/scripts/workflow_deep_dive.py"`
     - `Description`: `"RepoAnatomy Update: Calibrated prerequisite research"`
     - `Args`: `{"run_dir": "<run_dir>", "repo_path": "<repo_path>", "profile_id": "<new_profile_id>", "prereqs_only": true, "cli_bin": "<CLI_BIN>"}`
3. **Re-synthesize, verify, and dual-audit** (`workflow_synthesize.py`):
   - Call `run_workflow`:
     - `ScriptPath`: `"<PLUGIN_ROOT>/skills/repo-anatomy/scripts/workflow_synthesize.py"`
     - `Description`: `"RepoAnatomy Update: Synthesize and dual-audit guide"`
     - `Args`:
       ```json
       {
         "run_dir": "<run_dir>",
         "repo_path": "<repo_path>",
         "profile_id": "<new_profile_id>",
         "cli_bin": "<CLI_BIN>",
         "max_audit_rounds": 2
       }
       ```
       *(Add `"force": true` if overwriting an existing `<profile_id>` that already has chapters.)*

### Path E: Repository Commit Updated
*Triggers: "최신 커밋 반영해서 업데이트해줘", "코드 바뀐 거 반영해줘".*

Check `git -C "<repo_path>" rev-parse --short HEAD` against `<run_dir>/meta.json`'s `commit_short`. If the commit changed, follow [repo-anatomy SKILL.md](../repo-anatomy/SKILL.md) starting from Phase 0 (`scan`), optionally copying the user's previous `reader_profile.json` instead of re-quizzing if their background has not changed.

---

## Deterministic Verification & Rebuild Gate (Paths B & C)

After editing or translating `04_guide/chapters/*.md`, always run these steps before delivering:

1. Run deterministic fixers and validators:
   ```bash
   "<CLI_BIN>" fix-markdown "<guide_dir>/chapters"
   "<CLI_BIN>" verify-citations "<repo_path>" "<guide_dir>/chapters"
   "<CLI_BIN>" lint-guide "<repo_path>" "<guide_dir>/chapters"
   ```
   Fix any reported invalid citations, broken markdown spans, or lint errors and re-run until clean.
2. Rebuild combined `<guide_dir>/GUIDE.md` by concatenating sorted `<guide_dir>/chapters/*.md` under a clean cover header and chapter TOC matching the guide's language.
3. Re-render interactive `<guide_dir>/BOOK.html`:
   ```bash
   "<CLI_BIN>" render-book "<repo_path>" "<guide_dir>"
   ```

## Delivery

Return clickable `file://` links to updated `BOOK.html`, `GUIDE.md`, and `chapters/` (plus `04_blueprint.json` / `05_audit_log.json` when Path D ran), along with citation and `lint-guide` verification counts.
