---
name: repo-anatomy
description: >-
  Dissect a complex or unfamiliar repository into a reader-calibrated,
  textbook-grade deep-dive guide using deterministic tree-sitter static analysis,
  interactive reader calibration, parallel multi-agent exploration, citation
  verification, and blind persona auditing. Use when the user asks to deeply
  understand, dissect, or create an anatomy/textbook guide for a codebase, or
  invokes /repo-anatomy.
---

# RepoAnatomy — Deep Codebase Dissection Orchestrator

Turn an unfamiliar, complex repository into a **reader-calibrated textbook guide** without ever modifying the target repository.

Read [schemas.md](./references/schemas.md) and [guide_spec.md](./references/guide_spec.md) if you need schema or formatting details.

## Locating Plugin Assets

Resolve `<PLUGIN_ROOT>` as the directory two levels above this `SKILL.md` (typically `~/.gemini/config/plugins/repo-anatomy`).
- CLI binary: `<PLUGIN_ROOT>/bin/repo-anatomy-cli` on Linux/macOS, or `<PLUGIN_ROOT>/bin/repo-anatomy-cli.exe` on Windows (refer to this resolved path as `<CLI_BIN>`).
- Workflow scripts: `<PLUGIN_ROOT>/skills/repo-anatomy/scripts/workflow_*.py`

If `<CLI_BIN>` does not exist, build it once with:
`cd <PLUGIN_ROOT> && go build -o bin/repo-anatomy-cli ./cmd/repo-anatomy-cli` (append `.exe` on Windows).

## Non-Negotiable Rules

1. **Strictly read-only on target repo**: Never create, modify, or delete any file inside `<repo_path>`. All checkpoints and guides live in `<run_dir>` (default: `~/.gemini/antigravity/repo-anatomy/<slug>-<sha>`).
2. **Respect checkpoints**: Re-running on the same repo + commit reuses completed checkpoints unless the user explicitly asks for a clean rebuild (`force: true`).
3. **Never skip Phase 2 silently**: Always calibrate the reader's background with `ask_question` unless the user explicitly requested `"zero base"` / `"전부 모름"` up front.

---

## Step-by-Step Procedure

### Phase 0: Deterministic Static Analysis (Go + `tree-sitter`)

1. Determine `<repo_path>` (user-specified path, or active workspace root if omitted).
2. Run the static analyzer via `run_command`:
   ```bash
   "<CLI_BIN>" scan "<repo_path>"
   ```
   *(Pass `--out "<custom_dir>"` only if the user requested a specific output directory.)*
3. Parse the JSON summary from stdout to obtain `<run_dir>` (`output_dir`), `repo_slug`, `commit_short`, and language/file stats.

### Phase 1: 지형도 분석 (Recon)

1. Run `workflow_recon.py` via `run_workflow`:
   - `ScriptPath`: `"<PLUGIN_ROOT>/skills/repo-anatomy/scripts/workflow_recon.py"`
   - `Description`: `"RepoAnatomy Phase 1: Recon system boundaries and 80/20 clusters"`
   - `Args`: `{"run_dir": "<run_dir>", "repo_path": "<repo_path>"}`
2. Stop calling tools until the workflow finishes, then read `<run_dir>/analysis/01_recon.json` with `read_file`.

### Phase 2: 독자 지식 진단 (Interactive Reader Calibration)

Do this interactively in the main conversation (`run_workflow` cannot prompt the user).

1. Briefly summarize Recon findings in 3–5 lines: what the repo does, how many `core`/`pattern`/`peripheral` clusters were found, and the extracted `prerequisites` list.
2. **Shortcut**: If the user already explicitly stated `"전부 모름"` / `"zero base"`, skip the questions, set `zero_base_skip: true`, mark every prerequisite `calibrated_level: "none"`, and ask only for reading goal if unspecified.
3. Otherwise, run **Step 2A (Fast Self-Check + Goal)** in ONE `ask_question` call:
   - **Q1 (Reading Goal, single select)**:
     - `(Recommended) 전체 심층 이해 — 처음부터 끝까지 교과서처럼 이해`
     - `특정 영역 수정·기능 추가 준비`
     - `큰 그림과 아키텍처·데이터 흐름 파악`
   - **Q2 (Known Prerequisites, `is_multi_select: true`)**:
     - First option: `전부 모름 (제로 베이스로 바로 진행)`
     - One option per extracted prerequisite from `01_recon.json`: `<name> (<category>) — 개념 이상 알고 있음`
   - **Q3 (Production-Level Prerequisites, `is_multi_select: true`, only if >= 2 prerequisites)**:
     - First option: `실무 수준으로 다루는 항목 없음`
     - Same prerequisite list, asking which ones the user uses at **production level** (so basics can be skipped in favor of repo-specific patterns).
4. **Step 2B (Calibration Mini-Quiz, 2–4 questions)**:
   - If the user selected `"전부 모름"`, skip the quiz.
   - Otherwise, pick **2 to 4** prerequisites the user marked as known (`concept` or `production`) that the repo relies on most deeply.
   - Present their conceptual `quiz_question` + `quiz_options` from `01_recon.json` in ONE `ask_question` call (shuffle/vary option order if needed; add `"잘 모르겠음 (기초부터 설명 희망)"` as the last option).
   - For any missed or uncertain answer, downgrade that topic's `calibrated_level` by one step (`production -> concept`, `concept -> none`) and record a brief calibration note.
5. Choose `<profile_id>` (default `"default"`, or a descriptive kebab-case slug if the user named one) and write `<run_dir>/profiles/<profile_id>/reader_profile.json` using `write_file` following [schemas.md](./references/schemas.md). Set `language` to match the user's conversation language (`"ko"` for Korean, `"en"` for English).

### Phase 3: 병렬 심층 탐사 (Fan-out Deep Dive)

1. Run `workflow_deep_dive.py` via `run_workflow`:
   - `ScriptPath`: `"<PLUGIN_ROOT>/skills/repo-anatomy/scripts/workflow_deep_dive.py"`
   - `Description`: `"RepoAnatomy Phase 3: Parallel module dissection, E2E traces, and prerequisite research"`
   - `Args`: `{"run_dir": "<run_dir>", "repo_path": "<repo_path>", "profile_id": "<profile_id>", "cli_bin": "<CLI_BIN>"}`
2. Wait for completion. Inspect the printed JSON summary:
   - If `error_count > 0`, re-run `workflow_deep_dive.py` once (completed items are cached automatically and only failed items re-run). If errors still remain, report them clearly before continuing.
   - Check `citation_gate` to confirm Phase 3 notes have 0 invalid citations (automatic repair runs inside the workflow).

### Phase 4–5: 블루프린트 설계, 장별 집필, 근거·린트 검증 & 듀얼 감사 (Synthesis & Audit)

1. Run `workflow_synthesize.py` via `run_workflow`:
   - `ScriptPath`: `"<PLUGIN_ROOT>/skills/repo-anatomy/scripts/workflow_synthesize.py"`
   - `Description`: `"RepoAnatomy Phase 4-5: Blueprint, fresh-context authoring, deterministic lint, and dual-lens audit"`
   - `Args`:
     ```json
     {
       "run_dir": "<run_dir>",
       "repo_path": "<repo_path>",
       "profile_id": "<profile_id>",
       "cli_bin": "<CLI_BIN>",
       "max_audit_rounds": 2
     }
     ```
2. Wait for completion and parse the output JSON summary.

### Delivery

Report concisely to the user with clickable `file://` links:
- Interactive code-synced book: `<run_dir>/profiles/<profile_id>/04_guide/BOOK.html`
- Combined markdown guide: `<run_dir>/profiles/<profile_id>/04_guide/GUIDE.md`
- Chapters folder: `<run_dir>/profiles/<profile_id>/04_guide/chapters/`
- Book blueprint: `<run_dir>/profiles/<profile_id>/04_blueprint.json`
- Audit log: `<run_dir>/profiles/<profile_id>/05_audit_log.json`
- Verification metrics: valid/total `file:line` citations, broken markdown count, `lint-guide` errors/warnings, grounded fidelity & blind audit pass/fail status, rounds run, copy-edit polish pass, and any unresolved warnings.
- Mention that `/repo-anatomy-update` (or normal chat such as "한국어로 바꿔줘", "영어로 바꿔줘", "초보자 수준으로 다시 써줘", "3장 보완해줘") can update, translate, edit, or re-render the guide while reusing the existing code dissection.
