package verify

import (
	"os"
	"path/filepath"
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
