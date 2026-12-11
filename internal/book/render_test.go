package book

import (
	"os"
	"path/filepath"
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
