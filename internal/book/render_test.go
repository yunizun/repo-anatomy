package book

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRenderBook_EmbedsCitedCodeAndEscapesScriptTag(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	guideDir := filepath.Join(tmp, "guide")
	chaptersDir := filepath.Join(guideDir, "chapters")

	if err := os.MkdirAll(filepath.Join(repo, "internal/app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(chaptersDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Include a literal </script> string in source code to verify safe JSON embedding.
	src := "package app\n\nfunc Run() string {\n\treturn \"</script>ok\"\n}\n"
	if err := os.WriteFile(filepath.Join(repo, "internal/app/run.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	chap := `# 1장. 시작

실행 진입점은 ` + "`internal/app/run.go:3-5`" + `이며, 없는 파일 ` + "`internal/app/nope.go:1`" + `은 칩이 되지 않아야 합니다.

` + "```mermaid\nflowchart LR\n  A[\"Start\"] --> B[\"End\"]\n```" + `
`
	if err := os.WriteFile(filepath.Join(chaptersDir, "01_big_picture.md"), []byte(chap), 0o644); err != nil {
		t.Fatal(err)
	}

	summary, err := RenderBook(RenderOptions{
		RepoPath: repo,
		GuideDir: guideDir,
	})
	if err != nil {
		t.Fatalf("RenderBook failed: %v", err)
	}
	if summary.ChaptersCount != 1 || summary.CitationPills != 1 || summary.EmbeddedFiles != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	htmlBytes, err := os.ReadFile(summary.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	out := string(htmlBytes)
	if !strings.Contains(out, `class="cite-pill"`) || !strings.Contains(out, `data-file="internal/app/run.go"`) {
		t.Errorf("expected interactive cite-pill for internal/app/run.go")
	}
	if strings.Contains(out, `data-file="internal/app/nope.go"`) {
		t.Errorf("non-existent file should not become an interactive cite-pill")
	}
	if strings.Contains(out, `</script>ok`) || !strings.Contains(out, `\u003c/script\u003eok`) {
		t.Errorf("expected </script> inside embedded JSON to be HTML-escaped")
	}
	if !strings.Contains(out, `class="language-mermaid"`) {
		t.Errorf("expected mermaid code block preserved for client rendering")
	}
}

func TestRenderBook_MultiRangeAndSpecialPaths(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	guideDir := filepath.Join(tmp, "guide")
	chaptersDir := filepath.Join(guideDir, "chapters")

	routeDir := filepath.Join(repo, "src/routes/(admin)/[id]")
	if err := os.MkdirAll(filepath.Join(repo, "internal/app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(routeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(chaptersDir, 0o755); err != nil {
		t.Fatal(err)
	}

	runSrc := "package app\n\nfunc Init() {}\nfunc Run() {}\nfunc Stop() {}\n"
	if err := os.WriteFile(filepath.Join(repo, "internal/app/run.go"), []byte(runSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	svelteSrc := "<script>\nexport let data;\n</script>\n<h1>{data.id}</h1>\n"
	if err := os.WriteFile(filepath.Join(routeDir, "+page.svelte"), []byte(svelteSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "Dockerfile"), []byte("FROM golang:1.24\nWORKDIR /app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "Makefile"), []byte("build:\n\tgo build ./...\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "Justfile"), []byte("test:\n\tgo test ./...\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	chap := `# 1. Multi-range & Special Paths

See ` + "`internal/app/run.go:1-2,4-5`" + `, ` + "`src/routes/(admin)/[id]/+page.svelte#L1-L2`" + `, ` + "`Dockerfile:1-2`" + `, ` + "`Makefile:1`" + `, and ` + "`Justfile:2`" + `.
`
	if err := os.WriteFile(filepath.Join(chaptersDir, "01_ranges.md"), []byte(chap), 0o644); err != nil {
		t.Fatal(err)
	}

	summary, err := RenderBook(RenderOptions{
		RepoPath: repo,
		GuideDir: guideDir,
	})
	if err != nil {
		t.Fatalf("RenderBook failed: %v", err)
	}
	if summary.CitationPills != 5 || summary.EmbeddedFiles != 5 {
		t.Fatalf("expected 5 pills and 5 embedded files, got %+v", summary)
	}

	outBytes, err := os.ReadFile(summary.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	out := string(outBytes)

	wants := []string{
		`data-file="internal/app/run.go" data-start="1" data-end="2" data-ranges="1-2,4-5"`,
		`title="internal/app/run.go:1-2, 4-5"`,
		`app/run.go:1-2, 4-5</button>`,
		`data-file="src/routes/(admin)/[id]/+page.svelte" data-start="1" data-end="2" data-ranges="1-2"`,
		`data-file="Dockerfile" data-start="1" data-end="2" data-ranges="1-2"`,
		`data-file="Makefile" data-start="1" data-end="1" data-ranges="1"`,
		`data-file="Justfile" data-start="2" data-end="2" data-ranges="2"`,
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("expected output to contain %q", w)
		}
	}
}

func TestRenderBook_CalloutsAndEvidenceStrips(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	guideDir := filepath.Join(tmp, "guide")
	chaptersDir := filepath.Join(guideDir, "chapters")

	if err := os.MkdirAll(filepath.Join(repo, "internal/app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(chaptersDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "internal/app/run.go"), []byte("package app\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	chap := `# 1장. Callouts

> [!WARNING]
> Do not invoke outside the worker goroutine.

> [!NOTE]
>
> Separate paragraph note.

> **코드 근거**: ` + "`internal/app/run.go:1-2`" + `

> **Code Evidence**: ` + "`internal/app/run.go:2`" + `

> Plain narrative blockquote stays untouched.
`
	if err := os.WriteFile(filepath.Join(chaptersDir, "01_callouts.md"), []byte(chap), 0o644); err != nil {
		t.Fatal(err)
	}

	summary, err := RenderBook(RenderOptions{
		RepoPath: repo,
		GuideDir: guideDir,
	})
	if err != nil {
		t.Fatalf("RenderBook failed: %v", err)
	}
	outBytes, err := os.ReadFile(summary.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	out := string(outBytes)

	if !strings.Contains(out, `<div class="callout callout-warning">`) || !strings.Contains(out, `<svg width="14" height="14"`) {
		t.Errorf("expected callout-warning div with inline SVG icon")
	}
	if !strings.Contains(out, `<div class="callout callout-note">`) {
		t.Errorf("expected callout-note div")
	}
	if strings.Contains(out, `[!WARNING]`) || strings.Contains(out, `[!NOTE]`) {
		t.Errorf("expected [!TYPE] markers to be stripped from rendered callouts")
	}
	if strings.Count(out, `<blockquote class="evidence-strip">`) != 2 {
		t.Errorf("expected 2 evidence-strip blockquotes (Korean + English), got %d", strings.Count(out, `<blockquote class="evidence-strip">`))
	}
	if !strings.Contains(out, `<blockquote>`+"\n"+`<p>Plain narrative blockquote stays untouched.</p>`) {
		t.Errorf("expected plain blockquote to remain standard <blockquote>")
	}
}

func TestRenderBook_LanguageProfileAndTemplateSanity(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	guideDir := filepath.Join(tmp, "guide")
	chaptersDir := filepath.Join(guideDir, "chapters")

	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(chaptersDir, 0o755); err != nil {
		t.Fatal(err)
	}

	profilePath := filepath.Join(tmp, "reader_profile.json")
	profileJSON := `{
  "profile_id": "senior-en",
  "language": "en",
  "reading_goal": "architecture_overview",
  "topics": {
    "tree-sitter": { "name": "Tree-sitter CST", "calibrated_level": "concept" },
    "goldmark": { "name": "Goldmark AST", "calibrated_level": "production" }
  }
}`
	if err := os.WriteFile(profilePath, []byte(profileJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	chap1 := "# Chapter 1: Architecture\n\nOverview text.\n"
	chap2 := "# Chapter 2: Deep Dive\n\nSecond chapter.\n"
	if err := os.WriteFile(filepath.Join(chaptersDir, "01_arch.md"), []byte(chap1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chaptersDir, "02_deep.md"), []byte(chap2), 0o644); err != nil {
		t.Fatal(err)
	}

	summary, err := RenderBook(RenderOptions{
		RepoPath:    repo,
		GuideDir:    guideDir,
		ProfilePath: profilePath,
	})
	if err != nil {
		t.Fatalf("RenderBook failed: %v", err)
	}
	outBytes, err := os.ReadFile(summary.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	out := string(outBytes)

	if !strings.Contains(out, `<html lang="en" data-theme="light">`) {
		t.Errorf("expected <html lang=\"en\" data-theme=\"light\">")
	}
	if !strings.Contains(out, `"Tree-sitter CST"`) || !strings.Contains(out, `"calibrated_level":"concept"`) {
		t.Errorf("expected profile topics serialized into meta-data JSON")
	}
	if !strings.Contains(out, `data-chapter-title="Chapter 1: Architecture"`) || !strings.Contains(out, `data-chapter-title="Chapter 2: Deep Dive"`) {
		t.Errorf("expected data-chapter-title attributes on chapter articles")
	}

	// Verify no unreplaced __PLACEHOLDER__ tokens remain in rendered HTML.
	rePlaceholder := regexp.MustCompile(`__[A-Z0-9_]+__`)
	if leftovers := rePlaceholder.FindAllString(out, -1); len(leftovers) > 0 {
		t.Errorf("found unreplaced template placeholders: %v", leftovers)
	}

	// Sanity check: single-pass highlighter must not chain .replace() on HTML-tagged codePart.
	if strings.Contains(out, `codePart = codePart.replace(`) {
		t.Errorf("template.html still contains buggy chained codePart.replace() highlighter")
	}
	if !strings.Contains(out, `while ((m = re.exec(raw)) !== null)`) {
		t.Errorf("expected single-pass regex tokenizer loop in template.html")
	}
}

func TestRenderBook_LiteralPlaceholderTokensInContentNotExpanded(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	guideDir := filepath.Join(tmp, "guide")
	chaptersDir := filepath.Join(guideDir, "chapters")

	if err := os.MkdirAll(filepath.Join(repo, "book"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(chaptersDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tmplSrc := `<script id="toc-data">__TOC_JSON__</script>` + "\n" + `<script id="files-data">__FILES_JSON__</script>` + "\n"
	if err := os.WriteFile(filepath.Join(repo, "book/template.html"), []byte(tmplSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	chap := "# 1. Placeholders\n\nSee `book/template.html:1-2` for `__TOC_JSON__`, `__META_JSON__`, `__FILES_JSON__`, and `__CHAPTERS_HTML__`.\n"
	if err := os.WriteFile(filepath.Join(chaptersDir, "01_placeholders.md"), []byte(chap), 0o644); err != nil {
		t.Fatal(err)
	}

	summary, err := RenderBook(RenderOptions{
		RepoPath: repo,
		GuideDir: guideDir,
	})
	if err != nil {
		t.Fatalf("RenderBook failed: %v", err)
	}
	outBytes, err := os.ReadFile(summary.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	out := string(outBytes)

	for _, lit := range []string{`<code>__TOC_JSON__</code>`, `<code>__META_JSON__</code>`, `<code>__FILES_JSON__</code>`, `<code>__CHAPTERS_HTML__</code>`} {
		if !strings.Contains(out, lit) {
			t.Errorf("expected literal placeholder %s to remain unexpanded in chapter prose", lit)
		}
	}
	if strings.Contains(out, `<script id="toc-data" type="application/json">__TOC_JSON__</script>`) {
		t.Errorf("expected actual template __TOC_JSON__ slot to be replaced")
	}
	if !strings.Contains(out, `"book/template.html"`) {
		t.Errorf("expected book/template.html to be embedded in files JSON")
	}
}
