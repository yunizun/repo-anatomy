package scanner

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

func TestParseFileAST_MultiLanguage(t *testing.T) {
	parser := tree_sitter.NewParser()
	defer parser.Close()

	cases := []struct {
		name        string
		path        string
		lang        string
		src         string
		wantImports []string
		wantSymbols []string
	}{
		{
			name: "go",
			path: "pkg/app.go",
			lang: "go",
			src: `package pkg
import (
	"fmt"
	"github.com/example/foo/bar"
)
type Server struct{ Port int }
func (s *Server) Start() { fmt.Println(s.Port) }
func Helper() {}
`,
			wantImports: []string{"fmt", "github.com/example/foo/bar"},
			wantSymbols: []string{"Server", "Server.Start", "Helper"},
		},
		{
			name: "python",
			path: "src/service.py",
			lang: "python",
			src: `import os
from fastapi import FastAPI

class AuthService:
    def verify(self, token: str) -> bool:
        return bool(token)

def create_app():
    return FastAPI()
`,
			wantImports: []string{"os", "fastapi"},
			wantSymbols: []string{"AuthService", "AuthService.verify", "create_app"},
		},
		{
			name: "typescript",
			path: "src/client.ts",
			lang: "typescript",
			src: `import axios from "axios";
import { Helper } from "./helper";

export interface Config { url: string; }
export class ApiClient {
  fetch() { return axios.get(""); }
}
export function buildClient(): ApiClient { return new ApiClient(); }
`,
			wantImports: []string{"axios", "./helper"},
			wantSymbols: []string{"Config", "ApiClient", "ApiClient.fetch", "buildClient"},
		},
		{
			name: "rust",
			path: "src/engine.rs",
			lang: "rust",
			src: `use serde::Deserialize;
mod storage;

pub struct Engine;
impl Engine {
    pub fn run(&self) {}
}
pub fn boot() {}
`,
			wantImports: []string{"serde::Deserialize", "mod::storage"},
			wantSymbols: []string{"storage", "Engine", "Engine::run", "boot"},
		},
		{
			name: "csharp",
			path: "src/Mapper.cs",
			lang: "csharp",
			src: `using System.Text.Json;
namespace App.Input {
    public class KeyMapper {
        public void Map() {}
    }
}
`,
			wantImports: []string{"System.Text.Json"},
			wantSymbols: []string{"KeyMapper", "KeyMapper.Map"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fa, ok := ParseFileAST(parser, tc.path, tc.lang, 10, []byte(tc.src))
			if !ok {
				t.Fatalf("ParseFileAST returned ok=false for %s", tc.lang)
			}
			impSet := make(map[string]bool)
			for _, imp := range fa.Imports {
				impSet[imp] = true
			}
			for _, want := range tc.wantImports {
				if !impSet[want] {
					t.Errorf("missing import %q in %v", want, fa.Imports)
				}
			}
			symSet := make(map[string]bool)
			for _, s := range fa.Symbols {
				symSet[s.Name] = true
				if s.StartLine < 1 || s.EndLine < s.StartLine {
					t.Errorf("invalid line range for symbol %s: %d-%d", s.Name, s.StartLine, s.EndLine)
				}
			}
			for _, want := range tc.wantSymbols {
				if !symSet[want] {
					t.Errorf("missing symbol %q in %+v", want, fa.Symbols)
				}
			}
		})
	}
}

func TestRunScan_TempRepo(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "sample-repo")
	out := filepath.Join(tmp, "out")

	files := map[string]string{
		"go.mod": "module example.com/sample\n\ngo 1.24\n\nrequire github.com/acme/log v1.0.0\n",
		"cmd/app/main.go": `package main
import (
	"example.com/sample/internal/core"
	"github.com/acme/log"
)
func main() {
	log.Info("boot")
	core.Run()
}
`,
		"internal/core/core.go": `package core
type Engine struct{}
func Run() {}
`,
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

	summary, err := RunScan(ScanOptions{RepoPath: repo, OutputDir: out})
	if err != nil {
		t.Fatalf("RunScan failed: %v", err)
	}
	if summary.TotalFiles != 3 || summary.ParsedFiles != 2 || summary.ManifestCount != 1 || summary.InternalEdges != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	for _, rel := range []string{
		"meta.json",
		"analysis/00_static/tree_stats.json",
		"analysis/00_static/manifests.json",
		"analysis/00_static/symbols_deps.json",
		"analysis/00_static/lib_usage.json",
		"analysis/00_static/git_signals.json",
	} {
		if _, err := os.Stat(filepath.Join(out, rel)); err != nil {
			t.Errorf("expected output file %s: %v", rel, err)
		}
	}
}

func TestTSArrowFunctionsAndSignatures(t *testing.T) {
	parser := tree_sitter.NewParser()
	defer parser.Close()

	tsSrc := `export const handleAuth = async (req: Request, res: Response): Promise<void> => {
  const inner = () => 42;
  return inner();
};
const App = () => { return null; };
var legacy = function(x: number) { return x + 1; };
export function named(a: string): boolean { return a.length > 0; }
`
	fa, ok := ParseFileAST(parser, "src/auth.ts", "typescript", 10, []byte(tsSrc))
	if !ok {
		t.Fatal("ParseFileAST returned ok=false")
	}

	syms := make(map[string]Symbol)
	for _, s := range fa.Symbols {
		syms[s.Name] = s
	}
	for _, want := range []string{"handleAuth", "App", "legacy", "named"} {
		s, ok := syms[want]
		if !ok {
			t.Fatalf("missing symbol %q in %+v", want, fa.Symbols)
		}
		if s.Kind != "function" {
			t.Errorf("symbol %q kind = %q, want function", want, s.Kind)
		}
		if s.Signature == "" {
			t.Errorf("symbol %q has empty signature", want)
		}
	}
	if _, nested := syms["inner"]; nested {
		t.Errorf("nested arrow function 'inner' should not be extracted: %+v", syms["inner"])
	}
	if !strings.Contains(syms["handleAuth"].Signature, "async (req: Request, res: Response): Promise<void>") {
		t.Errorf("unexpected handleAuth signature: %q", syms["handleAuth"].Signature)
	}
	if strings.Contains(syms["handleAuth"].Signature, "=>") {
		t.Errorf("signature should trim trailing =>: %q", syms["handleAuth"].Signature)
	}

	// Verify Python type-annotated signature does not truncate at param colon.
	pySrc := `class AuthService:
    def verify(self, token: str) -> bool:
        return bool(token)
`
	pyFA, ok := ParseFileAST(parser, "src/auth.py", "python", 3, []byte(pySrc))
	if !ok {
		t.Fatal("ParseFileAST failed for python")
	}
	foundVerify := false
	for _, s := range pyFA.Symbols {
		if s.Name == "AuthService.verify" {
			foundVerify = true
			wantSig := "def verify(self, token: str) -> bool"
			if s.Signature != wantSig {
				t.Errorf("python signature = %q, want %q", s.Signature, wantSig)
			}
		}
	}
	if !foundVerify {
		t.Fatalf("missing AuthService.verify in %+v", pyFA.Symbols)
	}
}

func TestPythonRelativeParentImports(t *testing.T) {
	analyses := []FileAnalysis{
		{Path: "app/core/auth.py", Lang: "python", LOC: 20},
		{Path: "app/pkg/utils.py", Lang: "python", LOC: 15},
		{Path: "app/api/v1/routes.py", Lang: "python", LOC: 30, Imports: []string{"...core.auth", "..v1.helper"}},
		{Path: "app/api/v1/helper.py", Lang: "python", LOC: 10, Imports: []string{"..pkg.utils"}},
		{Path: "app/api/pkg/utils.py", Lang: "python", LOC: 12},
	}

	edges, _ := BuildDepGraph(analyses, ManifestReport{})
	edgeSet := make(map[string]bool)
	for _, e := range edges {
		edgeSet[e.From+"->"+e.To] = true
	}
	want := []string{
		"app/api/v1/routes.py->app/core/auth.py",
		"app/api/v1/routes.py->app/api/v1/helper.py",
		"app/api/v1/helper.py->app/api/pkg/utils.py",
	}
	for _, w := range want {
		if !edgeSet[w] {
			t.Errorf("missing expected edge %q in %v", w, edges)
		}
	}
}

func TestGoDirHubLOC_MultiMod_AndTestExclusion(t *testing.T) {
	manifests := ManifestReport{
		Manifests: []ManifestInfo{
			{Path: "go.mod", Ecosystem: "go", PackageName: "example.com/repo"},
			{Path: "sdk/go.mod", Ecosystem: "go", PackageName: "example.com/repo/sdk"},
		},
	}
	analyses := []FileAnalysis{
		{Path: "cmd/app/main.go", Lang: "go", LOC: 25, Imports: []string{"example.com/repo/internal/core", "example.com/repo/sdk/client"}},
		{Path: "internal/core/a.go", Lang: "go", LOC: 40},
		{Path: "internal/core/b.go", Lang: "go", LOC: 60},
		{Path: "internal/core/a_test.go", Lang: "go", LOC: 200, IsTest: true, Imports: []string{"example.com/repo/sdk/client"}},
		{Path: "sdk/client/client.go", Lang: "go", LOC: 35},
	}

	edges, hubs := BuildDepGraph(analyses, manifests)
	if len(edges) != 2 {
		t.Fatalf("expected 2 prod edges (excluding test), got %d: %+v", len(edges), edges)
	}

	hubMap := make(map[string]HubFile)
	for _, h := range hubs {
		hubMap[h.Path] = h
	}
	coreHub, ok := hubMap["internal/core/"]
	if !ok {
		t.Fatalf("missing hub internal/core/ in %+v", hubs)
	}
	if coreHub.LOC != 100 {
		t.Errorf("internal/core/ hub LOC = %d, want 100 (non-test only)", coreHub.LOC)
	}
	sdkHub, ok := hubMap["sdk/client/"]
	if !ok {
		t.Fatalf("missing hub sdk/client/ in %+v", hubs)
	}
	if sdkHub.LOC != 35 || sdkHub.FanIn != 1 {
		t.Errorf("sdk/client/ hub = %+v, want LOC=35 FanIn=1", sdkHub)
	}
}

func TestIsTestFile_KeyDocs_AndRustSrcBin(t *testing.T) {
	testCases := map[string]bool{
		"pkg/foo_test.go":            true,
		"pkg/foo.go":                 false,
		"web/App.test.tsx":           true,
		"web/App.spec.ts":            true,
		"web/__tests__/auth.ts":      true,
		"py/test_auth.py":            true,
		"py/auth_test.py":            true,
		"py/tests/helpers.py":        true,
		"crates/core/tests/it.rs":    true,
		"src/bin/tool.rs":            false,
		"src/FooTest.java":           true,
		"src/FooTests.cs":            true,
		"src/test/Bar.java":          true,
		"native/hash_test.c":         true,
		"native/hash_test.cpp":       true,
		"docs/openapi.yaml":          false,
	}
	for p, want := range testCases {
		if got := IsTestFile(p); got != want {
			t.Errorf("IsTestFile(%q) = %v, want %v", p, got, want)
		}
	}

	if shouldSkipRelPath("src/bin/tool.rs") {
		t.Error("shouldSkipRelPath must NOT skip src/bin/tool.rs")
	}
	if shouldSkipRelPath("crates/cli/src/bin/worker.rs") {
		t.Error("shouldSkipRelPath must NOT skip crates/cli/src/bin/worker.rs")
	}
	if !shouldSkipRelPath("bin/tool") {
		t.Error("shouldSkipRelPath must skip top-level bin/tool")
	}
	if !shouldSkipRelPath("obj/bin/app.dll") {
		t.Error("shouldSkipRelPath must skip obj/bin/app.dll")
	}
	if !shouldSkipRelPath("target/debug/tool") {
		t.Error("shouldSkipRelPath must skip target/debug/tool")
	}
	if reason := detectEntrypointReason("src/bin/tool.rs"); reason == "" {
		t.Error("expected detectEntrypointReason to recognize src/bin/tool.rs")
	}

	stats := BuildTreeStats([]FileInfo{
		{RelPath: "README.md", Lang: "markdown", LOC: 20},
		{RelPath: "ARCHITECTURE.md", Lang: "markdown", LOC: 50},
		{RelPath: "docs/adr/001-auth.md", Lang: "markdown", LOC: 30},
		{RelPath: "api/service.proto", Lang: "protobuf", LOC: 40},
		{RelPath: "api/openapi.yaml", Lang: "yaml", LOC: 60},
		{RelPath: "db/migrations/001_init.sql", Lang: "sql", LOC: 25},
		{RelPath: "prisma/schema.prisma", Lang: "other", LOC: 15},
		{RelPath: "src/bin/tool.rs", Lang: "rust", LOC: 100},
		{RelPath: "tests/integration.rs", Lang: "rust", LOC: 80, IsTest: true},
	}, false)

	if stats.ProdFiles != 8 || stats.TestFiles != 1 || stats.ProdLOC != 340 || stats.TestLOC != 80 {
		t.Errorf("unexpected prod/test stats: %+v", stats)
	}
	wantDocs := []string{
		"ARCHITECTURE.md",
		"README.md",
		"api/openapi.yaml",
		"api/service.proto",
		"db/migrations/001_init.sql",
		"docs/adr/001-auth.md",
		"prisma/schema.prisma",
	}
	if !reflect.DeepEqual(stats.KeyDocs, wantDocs) {
		t.Errorf("KeyDocs = %v, want %v", stats.KeyDocs, wantDocs)
	}
}

func TestDepSearchToken_GoMajorVersion(t *testing.T) {
	cases := map[string]string{
		"github.com/zitadel/oidc/v3":   "oidc",
		"github.com/golang-jwt/jwt/v5": "jwt",
		"github.com/foo/bar/v12":       "bar",
		"github.com/gin-gonic/gin":     "gin",
		"@tanstack/react-query":        "@tanstack/react-query",
		"org.acme:widget-core":         "widget-core",
	}
	for dep, want := range cases {
		if got := depSearchToken(dep); got != want {
			t.Errorf("depSearchToken(%q) = %q, want %q", dep, got, want)
		}
	}
}

func TestParseGradle_TestDevFlag(t *testing.T) {
	tmp := t.TempDir()
	gradlePath := filepath.Join(tmp, "build.gradle.kts")
	content := `dependencies {
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    api("org.slf4j:slf4j-api:2.0.9")
    testImplementation("junit:junit:4.13.2")
    androidTestImplementation("androidx.test.ext:junit:1.1.5")
}
`
	if err := os.WriteFile(gradlePath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	m := parseGradle(gradlePath, "build.gradle.kts")
	if m == nil || len(m.Dependencies) != 4 {
		t.Fatalf("unexpected gradle manifest: %+v", m)
	}
	devByName := make(map[string]bool)
	for _, d := range m.Dependencies {
		devByName[d.Name] = d.Dev
	}
	if devByName["com.squareup.okhttp3:okhttp:4.12.0"] {
		t.Error("implementation dep should have Dev=false")
	}
	if devByName["org.slf4j:slf4j-api:2.0.9"] {
		t.Error("api dep should have Dev=false")
	}
	if !devByName["junit:junit:4.13.2"] {
		t.Error("testImplementation dep should have Dev=true")
	}
	if !devByName["androidx.test.ext:junit:1.1.5"] {
		t.Error("androidTestImplementation dep should have Dev=true")
	}
}

func TestExtractGitSignals_TopPathsAndBulkRanking(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gitPath, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGit("init")

	// Commit 1: normal feature commit touching 2 prod files and 1 test file.
	for rel, body := range map[string]string{
		"pkg/b.go":      "package pkg\nfunc B() {}\n",
		"pkg/a.go":      "package pkg\nfunc A() {}\n",
		"pkg/a_test.go": "package pkg\nfunc TestA() {}\n",
	} {
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit("add", ".")
	runGit("-c", "commit.gpgsign=false", "commit", "-m", "feat: core engine")

	// Commit 2: bulk commit touching 45 files (>40).
	for i := 0; i < 45; i++ {
		rel := filepath.Join("bulk", "f"+string(rune('a'+(i/26)))+string(rune('a'+(i%26)))+".go")
		full := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("package bulk\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit("add", ".")
	runGit("-c", "commit.gpgsign=false", "commit", "-m", "chore: bulk format")

	sig := ExtractGitSignals(repo, 20)
	if !sig.IsGitRepo || len(sig.ArchCommits) != 2 {
		t.Fatalf("unexpected git signals: %+v", sig)
	}
	// Normal commit (<=40 files) must rank ahead of bulk commit (>40 files).
	if sig.ArchCommits[0].Subject != "feat: core engine" {
		t.Errorf("first ArchCommit = %q, want 'feat: core engine'", sig.ArchCommits[0].Subject)
	}
	wantTop := []string{"pkg/a.go", "pkg/b.go"}
	if !reflect.DeepEqual(sig.ArchCommits[0].TopPaths, wantTop) {
		t.Errorf("TopPaths = %v, want %v", sig.ArchCommits[0].TopPaths, wantTop)
	}
	if len(sig.ArchCommits[1].TopPaths) != 6 {
		t.Errorf("bulk commit TopPaths len = %d, want capped at 6", len(sig.ArchCommits[1].TopPaths))
	}
}
