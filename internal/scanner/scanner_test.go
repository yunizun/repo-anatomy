package scanner

import (
	"os"
	"path/filepath"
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
