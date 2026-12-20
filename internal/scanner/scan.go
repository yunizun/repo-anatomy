package scanner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

const SchemaVersion = "0.1.0"

// ScanOptions configures Phase 0 static analysis.
type ScanOptions struct {
	RepoPath     string
	OutputDir    string
	MaxFiles     int
	MaxFileBytes int64
	GitCommits   int
}

// Meta records checkpoint metadata in meta.json.
type Meta struct {
	SchemaVersion      string   `json:"schema_version"`
	RepoPath           string   `json:"repo_path"`
	RepoSlug           string   `json:"repo_slug"`
	CommitSHA          string   `json:"commit_sha,omitempty"`
	CommitShort        string   `json:"commit_short"`
	Branch             string   `json:"branch,omitempty"`
	ScannedAt          string   `json:"scanned_at"`
	ScannerBackend     string   `json:"scanner_backend"`
	SupportedLanguages []string `json:"supported_languages"`
}

// ScanSummary is printed to stdout after a successful scan.
type ScanSummary struct {
	OutputDir     string              `json:"output_dir"`
	RepoSlug      string              `json:"repo_slug"`
	CommitShort   string              `json:"commit_short"`
	TotalFiles    int                 `json:"total_files"`
	TotalLOC      int                 `json:"total_loc"`
	ParsedFiles   int                 `json:"parsed_files"`
	ManifestCount int                 `json:"manifest_count"`
	InternalEdges int                 `json:"internal_edges"`
	Languages     map[string]LangStat `json:"languages"`
}

func RunScan(opts ScanOptions) (ScanSummary, error) {
	absRepo, err := filepath.Abs(opts.RepoPath)
	if err != nil {
		return ScanSummary{}, fmt.Errorf("resolve repo path: %w", err)
	}
	st, err := os.Stat(absRepo)
	if err != nil || !st.IsDir() {
		return ScanSummary{}, fmt.Errorf("repo path is not a directory: %s", absRepo)
	}

	if opts.MaxFiles <= 0 {
		opts.MaxFiles = 15000
	}
	if opts.MaxFileBytes <= 0 {
		opts.MaxFileBytes = 512 * 1024 // 512KB per source file cap
	}
	if opts.GitCommits <= 0 {
		opts.GitCommits = 500
	}

	// Run git signals concurrently with file discovery + AST parsing.
	var gitSig GitSignals
	var gitWg sync.WaitGroup
	gitWg.Add(1)
	go func() {
		defer gitWg.Done()
		gitSig = ExtractGitSignals(absRepo, opts.GitCommits)
	}()

	relPaths, truncated, err := DiscoverFiles(absRepo, opts.MaxFiles)
	if err != nil {
		return ScanSummary{}, fmt.Errorf("discover files: %w", err)
	}

	// Parallel file read + LOC count + go-tree-sitter AST parsing (1 Parser per worker).
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan string, len(relPaths))
	for _, p := range relPaths {
		jobs <- p
	}
	close(jobs)

	var mu sync.Mutex
	files := make([]FileInfo, 0, len(relPaths))
	analyses := make([]FileAnalysis, 0, len(relPaths)/2)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			parser := tree_sitter.NewParser()
			defer parser.Close()

			var localFiles []FileInfo
			var localAnalyses []FileAnalysis
			for rel := range jobs {
				full := filepath.Join(absRepo, filepath.FromSlash(rel))
				lang := DetectLang(rel)
				isTest := IsTestFile(rel)
				loc, size, data := CountLinesAndSize(full, opts.MaxFileBytes)
				localFiles = append(localFiles, FileInfo{
					RelPath:  rel,
					Lang:     lang,
					LOC:      loc,
					SizeByte: size,
					IsTest:   isTest,
				})
				if len(data) > 0 {
					if fa, ok := ParseFileAST(parser, rel, lang, loc, data); ok {
						fa.IsTest = isTest
						localAnalyses = append(localAnalyses, fa)
					}
				}
			}

			mu.Lock()
			files = append(files, localFiles...)
			analyses = append(analyses, localAnalyses...)
			mu.Unlock()
		}()
	}
	wg.Wait()
	gitWg.Wait()

	sort.Slice(files, func(i, j int) bool { return files[i].RelPath < files[j].RelPath })
	sort.Slice(analyses, func(i, j int) bool { return analyses[i].Path < analyses[j].Path })

	treeStats := BuildTreeStats(files, truncated)
	manifests := ParseManifests(absRepo, relPaths)
	edges, hubs := BuildDepGraph(analyses, manifests)
	libUsage := MapLibraryUsage(absRepo, manifests, analyses)

	// Cap serialized per-file symbol entries on giant repos while keeping prod files, hubs, and largest files.
	serializedFiles := analyses
	if len(serializedFiles) > 800 {
		serializedFiles = make([]FileAnalysis, len(analyses))
		copy(serializedFiles, analyses)
		hubSet := make(map[string]bool, len(hubs))
		for _, h := range hubs {
			hubSet[h.Path] = true
		}
		sort.Slice(serializedFiles, func(i, j int) bool {
			if serializedFiles[i].IsTest != serializedFiles[j].IsTest {
				return !serializedFiles[i].IsTest
			}
			hi, hj := hubSet[serializedFiles[i].Path], hubSet[serializedFiles[j].Path]
			if hi != hj {
				return hi
			}
			if serializedFiles[i].LOC != serializedFiles[j].LOC {
				return serializedFiles[i].LOC > serializedFiles[j].LOC
			}
			return serializedFiles[i].Path < serializedFiles[j].Path
		})
		serializedFiles = serializedFiles[:800]
		sort.Slice(serializedFiles, func(i, j int) bool { return serializedFiles[i].Path < serializedFiles[j].Path })
	}

	symbolsReport := SymbolsDepsReport{
		SupportedLanguages: SupportedASTLanguages,
		ParsedFiles:        len(analyses),
		Files:              serializedFiles,
		InternalEdges:      edges,
		TopHubs:            hubs,
	}

	slug := sanitizeSlug(filepath.Base(absRepo))
	commitShort := gitSig.CommitShort
	if commitShort == "" {
		commitShort = "nogit"
	}

	outDir := opts.OutputDir
	if outDir == "" {
		home, _ := os.UserHomeDir()
		outDir = filepath.Join(home, ".gemini", "antigravity", "repo-anatomy", fmt.Sprintf("%s-%s", slug, commitShort))
	}

	staticDir := filepath.Join(outDir, "analysis", "00_static")
	if err := os.MkdirAll(staticDir, 0o755); err != nil {
		return ScanSummary{}, fmt.Errorf("create output dir: %w", err)
	}

	meta := Meta{
		SchemaVersion:      SchemaVersion,
		RepoPath:           absRepo,
		RepoSlug:           slug,
		CommitSHA:          gitSig.CommitSHA,
		CommitShort:        commitShort,
		Branch:             gitSig.Branch,
		ScannedAt:          time.Now().UTC().Format(time.RFC3339),
		ScannerBackend:     "go-tree-sitter",
		SupportedLanguages: SupportedASTLanguages,
	}

	writes := []struct {
		path string
		val  any
	}{
		{filepath.Join(outDir, "meta.json"), meta},
		{filepath.Join(staticDir, "tree_stats.json"), treeStats},
		{filepath.Join(staticDir, "manifests.json"), manifests},
		{filepath.Join(staticDir, "symbols_deps.json"), symbolsReport},
		{filepath.Join(staticDir, "lib_usage.json"), libUsage},
		{filepath.Join(staticDir, "git_signals.json"), gitSig},
	}
	for _, w := range writes {
		if err := writeJSON(w.path, w.val); err != nil {
			return ScanSummary{}, err
		}
	}

	return ScanSummary{
		OutputDir:     outDir,
		RepoSlug:      slug,
		CommitShort:   commitShort,
		TotalFiles:    treeStats.TotalFiles,
		TotalLOC:      treeStats.TotalLOC,
		ParsedFiles:   len(analyses),
		ManifestCount: len(manifests.Manifests),
		InternalEdges: len(edges),
		Languages:     treeStats.Languages,
	}, nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

var reNonSlug = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func sanitizeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = reNonSlug.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "repo"
	}
	return s
}
