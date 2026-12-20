package verify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyCitations(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "src/app.go"), []byte("package src\n\nfunc Main() {\n\tprintln(1)\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	guide := filepath.Join(tmp, "GUIDE.md")
	md := `# Guide

Valid single: ` + "`src/app.go:3`" + `
Valid range: ` + "`src/app.go:3-5`" + `
Valid hash: [app.go](src/app.go#L1-L5)
Ignored URL: https://example.com:8080/api
Invalid file: ` + "`src/missing.go:1`" + `
Out of bounds: ` + "`src/app.go:99`" + `

` + "```go\n// src/ignored_in_fence.go:999\n```" + `
`
	if err := os.WriteFile(guide, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := VerifyCitations(repo, guide)
	if err != nil {
		t.Fatalf("VerifyCitations failed: %v", err)
	}
	if report.TotalCitations != 5 || report.ValidCitations != 3 || report.InvalidCitations != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestVerifyCitations_MultiRange(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for i := 1; i <= 150; i++ {
		sb.WriteString("// line\n")
	}
	if err := os.WriteFile(filepath.Join(repo, "pkg/service.go"), []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	guide := filepath.Join(tmp, "GUIDE.md")
	md := strings.Join([]string{
		"Backticked compact: `pkg/service.go:9-32,110-132`",
		"Backticked spaced: `pkg/service.go:1-10, 120-150`",
		"Second range out of bounds: `pkg/service.go:9-32, 110-200`",
		"Bare prose comma should not treat 10 items as line: pkg/service.go:5, 10 items",
	}, "\n")
	if err := os.WriteFile(guide, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := VerifyCitations(repo, guide)
	if err != nil {
		t.Fatalf("VerifyCitations failed: %v", err)
	}
	// 2 + 2 + 2 (1 valid, 1 out of bounds) + 1 = 7 total, 6 valid, 1 invalid.
	if report.TotalCitations != 7 || report.ValidCitations != 6 || report.InvalidCitations != 1 {
		t.Fatalf("unexpected multi-range report: %+v", report)
	}
	if report.Issues[0].StartLine != 110 || report.Issues[0].EndLine != 200 || report.Issues[0].Reason != "line_out_of_bounds" {
		t.Fatalf("unexpected issue: %+v", report.Issues[0])
	}
}

func TestVerifyCitations_ModernPathsAndExtensionless(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	files := map[string]string{
		"app/users/[id]/page.tsx":       "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n",
		"app/(group)/layout.tsx":        "1\n2\n3\n",
		"src/routes/+page.svelte":       "1\n2\n3\n4\n5\n",
		"packages/@scope/ui/index.ts":   "1\n2\n",
		"Dockerfile":                    "FROM scratch\nCOPY . .\n",
		"Makefile":                      "all:\n\techo ok\n",
		"infra/Containerfile":           "FROM alpine\nRUN true\n",
		"Justfile":                      "build:\n\tgo build\n",
		"Gemfile":                       "source 'https://rubygems.org'\n",
	}
	for rel, content := range files {
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	guide := filepath.Join(tmp, "GUIDE.md")
	md := strings.Join([]string{
		"Dynamic route: `app/users/[id]/page.tsx:12`",
		"Route group: `app/(group)/layout.tsx:1-3`",
		"SvelteKit: `src/routes/+page.svelte:5`",
		"Scoped pkg: `packages/@scope/ui/index.ts:2`",
		"Dockerfile: `Dockerfile:1-2`",
		"Makefile hash: [Makefile](Makefile#L1-L2)",
		"Subdir Containerfile: `infra/Containerfile:2`",
		"Justfile bare: Justfile:1",
		"Gemfile out of bounds: `Gemfile:9`",
	}, "\n")
	if err := os.WriteFile(guide, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := VerifyCitations(repo, guide)
	if err != nil {
		t.Fatalf("VerifyCitations failed: %v", err)
	}
	if report.TotalCitations != 9 || report.ValidCitations != 8 || report.InvalidCitations != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.Issues[0].Path != "Gemfile" || report.Issues[0].Reason != "line_out_of_bounds" {
		t.Fatalf("unexpected issue: %+v", report.Issues[0])
	}
}

func TestVerifyCitations_KoreanParticleBoundary(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "src/app.go"), []byte("1\n2\n3\n4\n5\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	guide := filepath.Join(tmp, "GUIDE.md")
	md := "초기화는 src/app.go:3에서 시작하고 src/app.go:99에서 실패합니다.\n"
	if err := os.WriteFile(guide, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := VerifyCitations(repo, guide)
	if err != nil {
		t.Fatalf("VerifyCitations failed: %v", err)
	}
	if report.TotalCitations != 2 || report.ValidCitations != 1 || report.InvalidCitations != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.Issues[0].StartLine != 99 || report.Issues[0].Reason != "line_out_of_bounds" {
		t.Fatalf("unexpected issue: %+v", report.Issues[0])
	}
}

func TestVerifyCitations_HostPortGuardAndRealIOFile(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	// A real file named foo.io exists in the repo and MUST still be verified.
	if err := os.WriteFile(filepath.Join(repo, "foo.io"), []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	guide := filepath.Join(tmp, "GUIDE.md")
	md := strings.Join([]string{
		"Endpoints: api.example.com:443, redis.internal:6379, db.local:5432, 0.0.0.0:8080, 127.0.0.1:3000",
		"More hosts: `service.svc:8080`, `k8s.cluster:6443`, `app.dev:3000`, `missing.io:12`",
		"Real file with .io extension: `foo.io:2` and out of bounds `foo.io:99`",
	}, "\n")
	if err := os.WriteFile(guide, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := VerifyCitations(repo, guide)
	if err != nil {
		t.Fatalf("VerifyCitations failed: %v", err)
	}
	if report.TotalCitations != 2 || report.ValidCitations != 1 || report.InvalidCitations != 1 {
		t.Fatalf("unexpected host:port report: %+v", report)
	}
	if report.Issues[0].Path != "foo.io" || report.Issues[0].StartLine != 99 {
		t.Fatalf("unexpected issue: %+v", report.Issues[0])
	}
}

func TestVerifyCitations_FenceTracker(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "src/app.go"), []byte("1\n2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	guide := filepath.Join(tmp, "GUIDE.md")
	md := strings.Join([]string{
		"````md",
		"```go",
		"src/missing_nested.go:99",
		"```",
		"src/still_inside_4ticks.go:99",
		"````",
		"~~~txt",
		"```",
		"~~~notclosing",
		"src/inside_tilde.go:99",
		"~~~",
		"> ```go",
		"> src/inside_blockquote_fence.go:99",
		"> ```",
		"Outside fence: `src/app.go:1`",
	}, "\n")
	if err := os.WriteFile(guide, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := VerifyCitations(repo, guide)
	if err != nil {
		t.Fatalf("VerifyCitations failed: %v", err)
	}
	if report.TotalCitations != 1 || report.ValidCitations != 1 || report.InvalidCitations != 0 {
		t.Fatalf("unexpected fence report: %+v", report)
	}
}
