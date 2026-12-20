package verify

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func countIssuesByRule(issues []LintIssue, rule string) []LintIssue {
	var out []LintIssue
	for _, iss := range issues {
		if iss.Rule == rule {
			out = append(out, iss)
		}
	}
	return out
}

func TestLintGuide_SectionAndPhantomSymbolRefs(t *testing.T) {
	tmp := t.TempDir()
	guideDir := filepath.Join(tmp, "guide")
	if err := os.MkdirAll(guideDir, 0o755); err != nil {
		t.Fatal(err)
	}

	doc1 := `# Chapter 1
## 1.1 Overview
Introduces ` + "`InitEngine`" + `.

## 1.2 Pipeline
Calls ` + "`RunStage()`" + `.
`
	doc2 := `# Chapter 2
## 2.1 Auth Layer
### 2.1.1 Token Check
Defines ` + "`VerifyToken`" + ` in subsection.

## 2.2 References
Valid refs: 1.1절과 Section 2.1, 그리고 ` + "`Section 9.9`" + ` (inline code ignored).
Broken Korean ref: 2.9절을 참고하세요.
Broken English ref: See Section 4.7 for details.
Valid symbol ref in section: 1.1절의 ` + "`InitEngine`" + `과 1.2절의 ` + "`RunStage()`" + `.
Valid symbol ref in subsection: 2.1절의 ` + "`VerifyToken`" + `과 Section 2.1's ` + "`VerifyToken`" + `.
Phantom Korean symbol: 1.1절의 ` + "`GhostHandler`" + `를 호출합니다.
Phantom English symbol: Section 1.2's ` + "`MissingFunc`" + ` is invoked.
`
	if err := os.WriteFile(filepath.Join(guideDir, "01_intro.md"), []byte(doc1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(guideDir, "02_arch.md"), []byte(doc2), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := LintGuide(tmp, guideDir)
	if err != nil {
		t.Fatalf("LintGuide failed: %v", err)
	}

	broken := countIssuesByRule(rep.Issues, "broken_section_ref")
	if len(broken) != 2 {
		t.Fatalf("expected 2 broken_section_ref issues, got %d: %+v", len(broken), broken)
	}
	for _, iss := range broken {
		if iss.Severity != "error" {
			t.Errorf("expected error severity for broken_section_ref, got %s", iss.Severity)
		}
	}

	phantom := countIssuesByRule(rep.Issues, "phantom_symbol_ref")
	if len(phantom) != 2 {
		t.Fatalf("expected 2 phantom_symbol_ref issues, got %d: %+v", len(phantom), phantom)
	}
	for _, iss := range phantom {
		if iss.Severity != "error" {
			t.Errorf("expected error severity for phantom_symbol_ref, got %s", iss.Severity)
		}
	}
}

func TestLintGuide_SingleSnippetSkipsBrokenSectionRef(t *testing.T) {
	tmp := t.TempDir()
	doc := filepath.Join(tmp, "snippet.md")
	// Fewer than 3 numbered headings -> broken_section_ref must not fire.
	content := "## 1.1 Intro\nSee Section 2.3 and 3.1절.\n"
	if err := os.WriteFile(doc, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := LintGuide(tmp, doc)
	if err != nil {
		t.Fatalf("LintGuide failed: %v", err)
	}
	if got := countIssuesByRule(rep.Issues, "broken_section_ref"); len(got) != 0 {
		t.Fatalf("expected 0 broken_section_ref on snippet with <3 headings, got %+v", got)
	}
}

func TestLintGuide_RawLatexMath(t *testing.T) {
	tmp := t.TempDir()
	doc := filepath.Join(tmp, "math.md")
	content := strings.Join([]string{
		"Currency OK: Costs $100 or $100 to $200 per month.",
		"Shell vars OK: Export $HOME and $USER and $FOO_BAR,$BAZ_QUX.",
		"Inline code OK: `$O(N^2)$` and `$$E = mc^2$$`.",
		"Escaped OK: \\$O(N^2)\\$.",
		"Bad latex cmd: $\\text{latency} = 5\\text{ms}$.",
		"Bad big-O power: complexity is $O(N^2)$ here.",
		"Bad big-O plain: complexity is $O(N)$ here.",
		"Bad display math: $$E = mc^2$$",
		"Bad simple math expr: where $k = 3$ holds.",
		"```tex",
		"$$E = mc^2$$",
		"```",
	}, "\n")
	if err := os.WriteFile(doc, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := LintGuide(tmp, doc)
	if err != nil {
		t.Fatalf("LintGuide failed: %v", err)
	}
	got := countIssuesByRule(rep.Issues, "raw_latex_math")
	if len(got) != 5 {
		t.Fatalf("expected 5 raw_latex_math issues, got %d: %+v", len(got), got)
	}
}

func TestLintGuide_MermaidRules(t *testing.T) {
	tmp := t.TempDir()
	doc := filepath.Join(tmp, "diagrams.md")
	content := strings.Join([]string{
		"```mermaid",
		"flowchart TD",
		`    A["Valid quoted node<br/>Second line<br>Third<br />Fourth"] --> B["Bad\nNewline"]`,
		`    C["Arc<RenderManager>"] --> D["Vec<T>"]`,
		"```",
		"",
		"```mermaid",
		"classDiagram",
		"    class Service {",
		"        <<interface>>",
		"    }",
		"```",
		"",
		"```mermaid",
		"sequenceDiagram",
		`    participant A as "API"`,
		`    A->>B: "Send request"`,
		`    A->>B: Send "OK" status`,
		`    Note right of A: "Check token"`,
		`    loop "Every 5s"`,
		`        alt "Valid"`,
		`            B-->>A: Return <string>`,
		`        else "Expired"`,
		`            B-->>A: 401`,
		`        end`,
		`    end`,
		"```",
		"",
		"```mermaid",
		"stateDiagram-v2",
		`    state "Long State" as S1`,
		`    Idle --> S1: "start()"`,
		`    S1 : "Running"`,
		"```",
	}, "\n")
	if err := os.WriteFile(doc, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := LintGuide(tmp, doc)
	if err != nil {
		t.Fatalf("LintGuide failed: %v", err)
	}

	quoted := countIssuesByRule(rep.Issues, "mermaid_quoted_label")
	// sequence: A->>B: "Send request", Note: "Check token", loop, alt, else (5)
	// state: Idle --> S1: "start()", S1 : "Running" (2) -> total 7
	if len(quoted) != 7 {
		t.Fatalf("expected 7 mermaid_quoted_label issues, got %d: %+v", len(quoted), quoted)
	}

	generics := countIssuesByRule(rep.Issues, "mermaid_html_generic")
	// C["Arc<RenderManager>"] -> line 4 has <RenderManager> (1 issue on line 4), B-->>A: Return <string> (1 issue) -> 2
	if len(generics) != 2 {
		t.Fatalf("expected 2 mermaid_html_generic issues, got %d: %+v", len(generics), generics)
	}

	newlines := countIssuesByRule(rep.Issues, "mermaid_literal_newline")
	if len(newlines) != 1 || newlines[0].Severity != "warning" {
		t.Fatalf("expected 1 mermaid_literal_newline warning, got %+v", newlines)
	}
}

func TestLintGuide_LeakedScaffolding(t *testing.T) {
	tmp := t.TempDir()
	doc := filepath.Join(tmp, "headings.md")
	content := strings.Join([]string{
		"## 3.1 [Core] Request Engine",
		"### 3.2 [Pattern] Retry Adapter",
		"### 3.3 [Peripheral] Helper Utils",
		"## 4.1 Summary (80/20 Compression)",
		"## 3.4 Bootstrap (server-bootstrap-and-http-pipeline)",
		"## 2.1 Cache Layer (read-only)",
		"## 2.2 Messaging (pub-sub)",
		"## 2.3 Protocol (HTTP/2)",
	}, "\n")
	if err := os.WriteFile(doc, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := LintGuide(tmp, doc)
	if err != nil {
		t.Fatalf("LintGuide failed: %v", err)
	}
	got := countIssuesByRule(rep.Issues, "leaked_scaffolding")
	if len(got) != 5 {
		t.Fatalf("expected 5 leaked_scaffolding issues, got %d: %+v", len(got), got)
	}
}

func TestLintGuide_MissingCodeExcerpts(t *testing.T) {
	tmp := t.TempDir()
	guideDir := filepath.Join(tmp, "guide")
	if err := os.MkdirAll(guideDir, 0o755); err != nil {
		t.Fatal(err)
	}

	var longProse strings.Builder
	longProse.WriteString("# Chapter 3\n```mermaid\nflowchart TD\nA-->B\n```\n")
	for i := 0; i < 45; i++ {
		longProse.WriteString(fmt.Sprintf("Line %d of prose explanation.\n", i))
	}
	// 03_modules.md (>40 lines, only mermaid) -> should warn.
	if err := os.WriteFile(filepath.Join(guideDir, "03_modules.md"), []byte(longProse.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	// 04_traces.md (>40 lines, has a go code block) -> should NOT warn.
	if err := os.WriteFile(filepath.Join(guideDir, "04_traces.md"), []byte(longProse.String()+"```go\nfunc main() {}\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 05_short.md (<=40 lines) -> should NOT warn.
	if err := os.WriteFile(filepath.Join(guideDir, "05_short.md"), []byte("# Short\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 02_arch.md (>40 lines, not 03/04/05) -> should NOT warn.
	if err := os.WriteFile(filepath.Join(guideDir, "02_arch.md"), []byte(longProse.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := LintGuide(tmp, guideDir)
	if err != nil {
		t.Fatalf("LintGuide failed: %v", err)
	}
	got := countIssuesByRule(rep.Issues, "missing_code_excerpts")
	if len(got) != 1 || got[0].Doc != "03_modules.md" || got[0].Severity != "warning" {
		t.Fatalf("expected 1 missing_code_excerpts warning on 03_modules.md, got %+v", got)
	}
}

func TestLintGuide_ReadabilityWallAndOverbroadRange(t *testing.T) {
	tmp := t.TempDir()
	doc := filepath.Join(tmp, "style.md")
	content := strings.Join([]string{
		"Dense sentence: 요청은 `src/a.go:1`, `src/b.go:2`, `src/c.go:3`에서 처리된다.",
		"Split sentences OK: 앞 단계는 `src/a.go:1`과 `src/b.go:2`를 본다. 뒷 단계는 `src/c.go:3`과 `src/d.go:4`를 본다.",
		"> Blockquote ignored: `src/a.go:1`, `src/b.go:2`, `src/c.go:3`.",
		"| Name | Notes |",
		"| --- | --- |",
		"| Bad | line1<br>line2<br/>line3<br />line4 |",
		"| OK | line1<br>line2<br/>line3 |",
		"Overbroad range: `src/big.go:1-152`",
		"Exact boundary OK: `src/big.go:1-151`",
		"Multi-range with overbroad second range: `src/big.go:1-10, 20-200`",
	}, "\n")
	if err := os.WriteFile(doc, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := LintGuide(tmp, doc)
	if err != nil {
		t.Fatalf("LintGuide failed: %v", err)
	}

	walls := countIssuesByRule(rep.Issues, "readability_wall")
	if len(walls) != 2 {
		t.Fatalf("expected 2 readability_wall warnings (1 prose, 1 table), got %d: %+v", len(walls), walls)
	}

	broad := countIssuesByRule(rep.Issues, "overbroad_citation_range")
	if len(broad) != 2 {
		t.Fatalf("expected 2 overbroad_citation_range warnings, got %d: %+v", len(broad), broad)
	}

	outPath := filepath.Join(tmp, "lint.json")
	if err := WriteLintReport(outPath, rep); err != nil {
		t.Fatalf("WriteLintReport failed: %v", err)
	}
	if data, err := os.ReadFile(outPath); err != nil || len(data) == 0 {
		t.Fatalf("expected non-empty lint report JSON, err=%v", err)
	}
}
