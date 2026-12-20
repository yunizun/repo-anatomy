# RepoAnatomy Textbook Guide Specification

Every generated guide must read like a **deep, cohesive, high-craft technical book** (in the spirit of *Crafting Interpreters*, *OSTEP*, or *Designing Data-Intensive Applications*) calibrated to `reader_profile.json` — **never** an alphabetical file catalog, a shallow README summary, a robotic AI template, or an unreadable wall of parenthetical bullet dumps.

## Core Principles: 100% Depth, Show-Don't-Just-Tell, Book-Grade Craft

1. **Never cut technical depth**: Preserve every important data structure, ownership rule, state transition, invariant, exact formula, edge case, failure branch, and design trade-off so the reader genuinely understands the codebase down to its line-level mechanics as if they wrote it themselves.
2. **Show the Code & Work the Numbers (No 30,000-Foot-Only Prose)**:
   - Never spend 5 paragraphs *describing* a subtle struct, concurrency guard, transaction trick, or wire format without showing it.
   - Embed **verbatim, surgical 6–18 line code excerpts** directly from the repository (with inline comments highlighting the key lines) whenever a mechanism turns on exact code structure — aim for **1–3 excerpts per core module** (without duplicating identical `file:start-end` spans across chapters) and **runnable skeletons/config snippets in every Chapter 5 playbook**.
   - Ground non-trivial protocols, algorithms, and timing/buffer/memory math with **concrete worked examples**: when the repo speaks HTTP/REST/gRPC/JWT/OAuth/CLI, include **real wire request/response transcripts or decoded JSON/JWT payloads** alongside byte-offset layouts or numeric step tables (e.g., `RenderFPS=240`, `VideoFPS=59.94`, `48,000 Hz -> 800, 801, 801...`).
   - Use compact **ASCII anatomy/memory/budget diagrams** when they reveal structure faster than prose (e.g., token grammar, memory budget bar, pointer/struct layout).
3. **Intellectual Tension First (Naive Approach -> Failure -> Actual Mechanism)**:
   - Before presenting a non-trivial design, briefly pose the **naive implementation** and show exactly *how* it breaks (race condition, OOM, rollback bug, drift, security bypass). Then reveal the codebase's real mechanism and code excerpt.
   - Surface genuine pitfalls, bugs, subtle invariants, and design trade-offs in GitHub-style callout boxes (`> [!WARNING]`, `> [!IMPORTANT]`, `> [!TIP]`, `> [!NOTE]`) so they stand out visually instead of disappearing inside flat numbered lists.
4. **Book Prose Rhythm (Zero Clutter, Zero AI Clichés)**:
   - Write in crisp, flowing paragraphs (2–4 sentences per paragraph, one idea per paragraph, at most 2 clauses per sentence). Turn 4+ branch conditionals into clean **decision tables** instead of 300-character run-on sentences.
   - **Kill robotic AI scaffolding & clichés**:
     - NEVER print internal pipeline tags (`[Core]`, `[Pattern]`, `[Peripheral]`, `80/20 Compression`, kebab-case cluster slugs) in headings or prose.
     - NEVER repeat mechanical chapter bookends (`"N장에서는 ~을 살펴보았다. 이제 ~할 차례다"`, `"기초 무기"`, formulaic `"X.Y N+1장으로 가는 다리"` ToC recaps). Open and close chapters with 1–2 natural, topic-specific bridging sentences.
     - NEVER echo the reader's calibration quiz verbatim (`"~원리는 이미 파악하고 계시므로..."`). Simply begin at the calibrated depth naturally.
     - Avoid literal translationese and cliché intensifiers (`단일 비행`, `고팬인`, `유계 다중 패스`, `원천 차단`, `정면 돌파`, `흥미로운 점은`).
5. **Single Source of Truth (Strict Cross-Chapter DRY)**:
   - Follow `04_blueprint.json`'s **Mechanism Ownership Matrix**: explain each core mechanism thoroughly **once** in its canonical section.
   - Whenever another chapter touches the same mechanism, back-reference it in one crisp phrase (e.g., `2.3절의 트랜잭셔널 아웃박스에 이벤트를 적재한다`) — and **verify** that the referenced section number (`2.3절`) and any named symbol (`2.3절의 Foo`) genuinely exist in that section.

## 5-Chapter Book Structure

Tailor depth emphasis and section ordering to `reader_profile.reading_goal` and `focus_area` (locked in `04_blueprint.json`), while preserving all five book pillars:

1. **`01_big_picture.md` — 1장. 프롤로그와 시스템 조감도 (Prologue & Big Picture)**
   - Opens with `# 1장. ...` (`# Chapter 1. ...` in English), the problem this system solves, and the 2–4 physical, security, domain, or operational constraints that explain *why* the codebase looks the way it does — explained in **plain language accessible to the reader's calibrated baseline** (briefly gloss any infra/systems terms like `distroless`, `gRPC`, `세마포어`, `O(1) LRU`, `DAG`, `Graceful Shutdown` on first mention; do NOT bombard a `none`-level reader with undefined acronyms before Chapter 2).
   - Maps system boundaries (inputs, outputs, external systems) and presents a clean, uncluttered Mermaid architecture diagram (<= 12 focused nodes) plus ASCII budget/scale visuals where helpful.
   - Presents the 80/20 reading map in natural book prose (where core complexity lives vs. repeatable patterns vs. supporting utilities — without leaking `[Core]`/`[Pattern]`/`[Peripheral]` tags).

2. **`02_prerequisites.md` — 2장. 코드를 읽기 위한 개념과 도구 (Prerequisite Bridge)**
   - Connects every domain concept and external library directly to the real constraints introduced in Chapter 1, ideally threaded through a consistent running example.
   - Calibrated strictly to `reader_profile.json`:
     - `none`: first-principles mental model + concrete worked example/numeric table/decoded payload scoped to what this repo actually uses + 1 short repo usage excerpt.
     - `concept`: skip definitions; explain the exact runtime model, lifecycle, gotchas, and how this repo wires it up (with a real excerpt).
     - `production`: skip fundamentals completely; focus ONLY on this repo's distinctive conventions, wrappers, or version-specific pitfalls.
   - Focuses on mental models and integration seams — does NOT preemptively duplicate full request traces or module dissections belonging in Chapters 3–4.

3. **`03_execution_traces.md` — 3장. 요청이 코드를 통과하는 여정 (Living Execution Traces)**
   - Walks 3–5 representative end-to-end scenarios from entrypoint to final output/storage like a connected story.
   - Each trace includes:
     - A concrete sample input / HTTP request / CLI command / numeric state that travels through the hops.
     - A clean Mermaid `sequenceDiagram` or `flowchart LR` (never merging distinct trust boundaries like `Browser` and `RP`; split mega-flows rather than stacking unrelated endpoints).
     - Decision tables for complex multi-branch guards, 1–2 pivotal verbatim code excerpts, exact failure/abort exits, and tight `file:line` anchors.
   - Back-references Chapter 2 concepts cleanly in one phrase instead of re-explaining them.

4. **`04_module_dissection.md` — 4장. 핵심 모듈 심층 해부와 설계 의도 (Deep Module Dissection & Why)**
   - **Core modules**: thorough dissection with **1–3 verbatim 6–18 line annotated code excerpts per module**, Naive-vs-Actual rationale, key data structures & ownership/lifecycle, `stateDiagram-v2` or ASCII memory/data layouts for stateful or binary subsystems, invariants, subtle edge cases/pitfalls in callout boxes (`> [!WARNING]` / `> [!IMPORTANT]`), and real Git/design history **Why**.
   - **Pattern modules**: deep dissection of **one** representative implementation (with a verbatim excerpt), followed by a clean, scannable comparison table indexing sibling variants (no bloated `<br>•` table cells!).
   - **Peripheral modules**: compact index table only.
   - Back-references Chapters 2–3 cleanly instead of repeating already-explained mechanisms.

5. **`05_modification_walkthrough.md` — 5장. 직접 수정하고 확장하기 (Practical Extension & Debugging Guide)**
   - **Ordered Extension Playbooks**: concrete step-by-step recipes ("To add X, edit these files in this exact order, preserving these invariants") WITH **copy-pasteable starter skeletons / config diffs** and exact **build/test verification commands**.
   - **Symptom-Driven Debugging Runbooks**: exact **log strings, error codes, or exception prefixes** to grep for, first inspection checkpoints (`file:line` + symbol), and root-cause verification steps.
   - **Quick-Reference Lookup Table ("Where to Look First")**: always **symbol-anchored** (`SymbolName` + tight `path/to/file.ext:start-end`), never bare 400-line whole-file spans. Close the chapter with a brief 2-sentence wrap-up rather than ending abruptly on a `> **코드 근거**:` strip.

## Formatting, Citation, Math, Mermaid & CommonMark Rules

- **Language**: Write all prose in `reader_profile.language` (`ko` for Korean, `en` for English), keeping code identifiers, paths, commands, and error strings verbatim.
- **Citation Precision & Placement (100% Grounded, Zero Clutter)**:
  - Ground every core claim, invariant, and trace hop in verified repo-relative ``path/to/file.ext:line`` or ``path/to/file.ext:start-end`` citations. Never invent line numbers and never abbreviate paths to bare filenames (`models.go:10` is invalid; use `internal/store/models.go:10`).
  - Pair citations with the **symbol name** and keep ranges tight (ideally `<= 60–100` lines; avoid `> 150`-line whole-file ranges).
  - Never puncture a single sentence with `>= 3` inline citations. Collect multi-file references in a compact blockquote strip at the end of each step or subsection:
    ```markdown
    > **코드 근거**: `internal/crypto/cipher.go:48-73` (`Encrypt`/`Decrypt`), `internal/auth/service.go:310-328` (`buildAAD`)
    ```
    (For English guides, use `> **Code Evidence**: ...`.) Every label mentioned in a `코드 근거` strip MUST actually be explained in the preceding subsection body (zero ghost citations!).
- **No Raw LaTeX Math (`$...$`)**:
  - `BOOK.html` is standalone and offline-first (no MathJax/KaTeX). Never write `$O(N^2)$` or `$\text{PTS} \times \text{time\_base}$`.
  - Write formulas cleanly with inline code and Unicode symbols: `` `O(N²)` ``, `` `PTS × time_base` ``, `` `≈ 2³²` ``, `` `ceil(W / 32) × ceil(H / 16)` ``.
- **CommonMark Emphasis Safety (Korean & Unicode)**:
  - CommonMark breaks closing `**`/`*`/`__` when preceded by punctuation (`)`, `"`, `'`, `` ` ``, `.`, `,`, `]`, `”`, `」`) and immediately followed by a non-space character (e.g., Korean particles), and breaks opening `**` when preceded by a word/Hangul char and followed by punctuation.
  - **NEVER** write `**저장 시 암호화(Encryption at Rest)**가`, `**"인용"**을`, `이**"값"**은`, or ``**`VerifyJWT`**가``.
  - **ALWAYS** write `**저장 시 암호화**(Encryption at Rest)가`, `"**인용**"을`, `이 "**값**"은`, and `` `VerifyJWT`가 `` (never wrap inline code spans in `**`).
- **Mermaid Safety (Strict Rules by Diagram Type)**:
  - Allowed types only: `flowchart TD/LR`, `sequenceDiagram`, `stateDiagram-v2`, `classDiagram`, `erDiagram`.
  - **`flowchart`**: Quote node labels containing parentheses, brackets, or colons (`A["Label (Info)"]`). Use `<br/>` (NEVER `\n`) for multi-line labels.
  - **`sequenceDiagram` & `stateDiagram-v2`**: **NEVER** wrap messages, `Note over`, `loop`/`alt`/`else`/`opt` headers, or transition labels in `"..."` — Mermaid prints those quotes literally! Write `Client->>Server: POST /v1/login (email, password)` and `Idle --> Running: Start()`, NOT `Client->>Server: "POST /v1/login"`.
  - **No raw HTML/generics `<T>`**: Never write raw `<RenderManager>` or `<T>` inside Mermaid blocks (parsers treat them as HTML tags and strip them). Write `AddComponent(RenderManager)` or `List of T` instead.
- **Combined Guide**: `GUIDE.md` concatenates all 5 chapters under a clean book cover header and clickable chapter TOC.
