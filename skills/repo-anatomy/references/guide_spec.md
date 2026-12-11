# RepoAnatomy Textbook Guide Specification

Every generated guide must read like a **deep, cohesive technical book** (in the spirit of *Crafting Interpreters*, *OSTEP*, or *Designing Data-Intensive Applications*) calibrated to `reader_profile.json` — **never** an alphabetical file catalog, a shallow README summary, or an unreadable wall of parenthetical bullet dumps.

## Core Principle: 100% Depth, Book-Grade Flow

- **Never cut technical depth**: Preserve every important data structure, state transition, invariant, edge case, failure branch, and design trade-off so the reader genuinely understands the codebase down to its line-level mechanics as if they wrote it themselves.
- **Depth is NOT clutter**: Express deep mechanics through **clear, short narrative paragraphs** (2–4 sentences per paragraph, one idea per paragraph) using a **Problem → Intuition → Mechanism → Code Anchor** rhythm, instead of stuffing 5 function names and 5 parenthetical citations into a single 300-character sentence.
- **Single Source of Truth (DRY across chapters)**: Explain each core mechanism thoroughly **once** in its canonical home chapter. Whenever another chapter touches the same mechanism, back-reference it in one crisp line (e.g., *"2.3절에서 본 트랜잭셔널 아웃박스에 이벤트를 적재한다"*) instead of re-explaining it 3 times.
- **Narrative transitions**: Open every chapter and major section by bridging from what the reader just learned to the question this section answers.

## 5-Chapter Book Structure

1. **`01_big_picture.md` — 1장. 프롤로그와 시스템 조감도 (Prologue & Big Picture)**
   - Opens with the problem this system solves and the 2–4 physical, security, domain, or operational constraints that explain *why* the codebase looks the way it does.
   - Maps system boundaries (inputs, outputs, external systems) and presents a clean Mermaid architecture/dependency diagram.
   - Presents the 80/20 map (`core` / `pattern` / `peripheral`) so the reader knows where complexity actually lives before diving into details.

2. **`02_prerequisites.md` — 2장. 코드를 읽기 위한 개념과 도구 (Prerequisite Bridge)**
   - Connects every domain concept and external library directly to the real problems introduced in Chapter 1.
   - Calibrated strictly to `reader_profile.json`:
     - `none`: first-principles mental model + concrete analogy/mini-example scoped to what this repo actually uses.
     - `concept`: skip definitions; explain the exact runtime model, lifecycle, gotchas, and how this repo wires it up.
     - `production`: skip fundamentals completely; focus ONLY on this repo's distinctive conventions or pitfalls.
   - Focuses on mental models and integration seams — does NOT preemptively duplicate full module implementation walkthroughs that belong in Chapters 3–4.

3. **`03_execution_traces.md` — 3장. 요청이 코드를 통과하는 여정 (Living Execution Traces)**
   - Walks 3–5 representative end-to-end scenarios from entrypoint to final output/storage like a connected story.
   - Each trace includes a Mermaid `sequenceDiagram` or `flowchart LR` and walks every hop thoroughly: input data, validation/branches, state transformations, error exits, and exact `file:line` anchors.

4. **`04_module_dissection.md` — 4장. 핵심 모듈 구석구석 해부와 설계 의도 (Deep Module Dissection & Why)**
   - **`core` clusters (~20%)**: thorough dissection of key data structures, ownership/lifecycle, state transitions, invariants, implicit assumptions, subtle edge cases, and **Why** the authors chose this design over simpler alternatives.
   - **`pattern` clusters**: deep dissection of **one** representative implementation, followed by a concise comparison table indexing sibling variants.
   - **`peripheral` clusters**: compact index table only.
   - Back-references Chapters 2–3 cleanly instead of repeating already-explained mechanisms.

5. **`05_modification_walkthrough.md` — 5장. 직접 수정하고 확장하기 (Practical Extension & Debugging Guide)**
   - Concrete, ordered playbooks answering:
     - "To add a new feature of type X, which files do you open and edit, in what exact order, and what invariants must you preserve?"
     - "To debug failure mode Y, where do you inspect first?"
   - Includes a quick-reference "Where to Look First" decision table grounded in `file:line`.

## Formatting, Citation & CommonMark Rules

- **Language**: Write all prose in `reader_profile.language` (`ko` for Korean, `en` for English), keeping code identifiers, paths, commands, and error strings verbatim.
- **Citation Placement (Zero Clutter, 100% Grounding)**:
  - Keep every core claim, invariant, and trace hop grounded in verified repo-relative ``path/to/file.ext:line`` or ``path/to/file.ext:start-end`` citations. Never invent line numbers.
  - Do NOT puncture the middle of a single sentence with 3+ parenthetical file citations. Place dense multi-file references in a clean blockquote strip at the end of a step or subsection:
    ```markdown
    > **코드 근거**: `internal/crypto/cipher.go:48-73` (`Encrypt`/`Decrypt`), `internal/auth/service.go:310-328` (AAD 빌더)
    ```
    Or use at most 1 clean citation at the end of a sentence.
- **CommonMark Bold Safety (Korean & Unicode)**:
  - CommonMark breaks closing `**` when preceded by punctuation (`)`, `"`, `'`, `` ` ``, `.`, `,`, `]`) and immediately followed by a non-space character (e.g., Korean particles).
  - **NEVER** write `**저장 시 암호화(Encryption at Rest)**가`, `**"인용"**을`, or ``**`VerifyJWT`**가``.
  - **ALWAYS** write `**저장 시 암호화**(Encryption at Rest)가`, `"**인용**"을`, and `` `VerifyJWT`가 `` (never wrap inline code spans in `**`).
- **Mermaid Safety**: Only use `flowchart TD/LR`, `sequenceDiagram`, `stateDiagram-v2`, `classDiagram`, or `erDiagram`. Always quote node labels containing parentheses, brackets, or colons (`A["Label (Info)"]`).
- **Combined Guide**: `GUIDE.md` concatenates all 5 chapters under a clean book cover header and clickable chapter TOC.
