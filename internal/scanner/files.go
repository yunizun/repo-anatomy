package scanner

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// FileInfo holds basic metadata for a discovered repository file.
type FileInfo struct {
	RelPath  string `json:"path"`
	Lang     string `json:"lang"`
	LOC      int    `json:"loc"`
	SizeByte int64  `json:"size_bytes"`
	IsTest   bool   `json:"is_test,omitempty"`
}

// LangStat aggregates file count and LOC for a language.
type LangStat struct {
	Files int `json:"files"`
	LOC   int `json:"loc"`
}

// DirStat aggregates file count and LOC for a directory.
type DirStat struct {
	Dir       string   `json:"dir"`
	Files     int      `json:"files"`
	LOC       int      `json:"loc"`
	TopLangs  []string `json:"top_langs"`
}

// EntrypointCandidate marks likely program or build entrypoints.
type EntrypointCandidate struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// TreeStats is written to analysis/00_static/tree_stats.json.
type TreeStats struct {
	TotalFiles           int                   `json:"total_files"`
	TotalLOC             int                   `json:"total_loc"`
	ProdFiles            int                   `json:"prod_files"`
	ProdLOC              int                   `json:"prod_loc"`
	TestFiles            int                   `json:"test_files"`
	TestLOC              int                   `json:"test_loc"`
	Truncated            bool                  `json:"truncated"`
	Languages            map[string]LangStat   `json:"languages"`
	TopDirectories       []DirStat             `json:"top_directories"`
	EntrypointCandidates []EntrypointCandidate `json:"entrypoint_candidates"`
	KeyDocs              []string              `json:"key_docs,omitempty"`
}

var skipDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true,
	"node_modules": true, "vendor": true, "target": true,
	"dist": true, "build": true, "out": true, "obj": true,
	".venv": true, "venv": true, "__pycache__": true, ".mypy_cache": true,
	".pytest_cache": true, ".next": true, ".nuxt": true, ".cache": true,
	".idea": true, ".vscode": true, "coverage": true,
}

var buildParentDirs = map[string]bool{
	"build": true, "dist": true, "out": true, "obj": true,
	"target": true, ".venv": true, "venv": true,
}

var extToLang = map[string]string{
	".go":    "go",
	".py":    "python",
	".pyi":   "python",
	".ts":    "typescript",
	".mts":   "typescript",
	".cts":   "typescript",
	".tsx":   "tsx",
	".js":    "javascript",
	".mjs":   "javascript",
	".cjs":   "javascript",
	".jsx":   "javascript",
	".rs":    "rust",
	".cs":    "csharp",
	".java":  "java",
	".c":     "c",
	".h":     "c",
	".cc":    "cpp",
	".cpp":   "cpp",
	".cxx":   "cpp",
	".hpp":   "cpp",
	".hh":    "cpp",
	".hxx":   "cpp",
	".kt":    "kotlin",
	".kts":   "kotlin",
	".rb":    "ruby",
	".php":   "php",
	".swift": "swift",
	".zig":   "zig",
	".sh":    "shell",
	".bash":  "shell",
	".zsh":   "shell",
	".sql":   "sql",
	".proto": "protobuf",
	".graphql": "graphql",
	".gql":   "graphql",
	".yaml":  "yaml",
	".yml":   "yaml",
	".toml":  "toml",
	".json":  "json",
	".xml":   "xml",
	".md":    "markdown",
	".html":  "html",
	".css":   "css",
	".scss":  "scss",
}

func DetectLang(relPath string) string {
	base := strings.ToLower(filepath.Base(relPath))
	switch base {
	case "dockerfile", "makefile", "justfile", "cmakelists.txt":
		return base
	}
	ext := strings.ToLower(filepath.Ext(relPath))
	if lang, ok := extToLang[ext]; ok {
		return lang
	}
	return "other"
}

// DiscoverFiles lists repository files respecting .gitignore via rg --files when available.
func DiscoverFiles(repoRoot string, maxFiles int) ([]string, bool, error) {
	var paths []string
	if rgPath, err := exec.LookPath("rg"); err == nil {
		cmd := exec.Command(rgPath, "--files", "--hidden", "--glob", "!.git/**")
		cmd.Dir = repoRoot
		out, err := cmd.Output()
		if err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				norm := filepath.ToSlash(line)
				if shouldSkipRelPath(norm) {
					continue
				}
				paths = append(paths, norm)
			}
		}
	}

	if len(paths) == 0 {
		err := filepath.WalkDir(repoRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path == repoRoot {
					return nil
				}
				rel, err := filepath.Rel(repoRoot, path)
				if err == nil && shouldSkipRelPath(filepath.ToSlash(rel)+"/x") {
					return filepath.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(repoRoot, path)
			if err != nil {
				return nil
			}
			paths = append(paths, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return nil, false, err
		}
	}

	sort.Strings(paths)
	truncated := false
	if maxFiles > 0 && len(paths) > maxFiles {
		paths = paths[:maxFiles]
		truncated = true
	}
	return paths, truncated, nil
}

func shouldSkipRelPath(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, p := range parts[:len(parts)-1] {
		if skipDirs[p] {
			return true
		}
		if p == "bin" && (i == 0 || buildParentDirs[parts[i-1]]) {
			return true
		}
	}
	return false
}

// IsTestFile reports whether relPath matches common test file or test directory conventions.
func IsTestFile(relPath string) bool {
	norm := filepath.ToSlash(relPath)
	base := filepath.Base(norm)
	lowerBase := strings.ToLower(base)

	parts := strings.Split(norm, "/")
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(p) {
		case "__tests__", "tests", "test":
			return true
		}
	}

	if strings.HasSuffix(lowerBase, "_test.go") {
		return true
	}
	if strings.Contains(lowerBase, ".test.") || strings.Contains(lowerBase, ".spec.") {
		return true
	}
	if strings.HasSuffix(lowerBase, ".py") && (strings.HasPrefix(lowerBase, "test_") || strings.HasSuffix(lowerBase, "_test.py")) {
		return true
	}
	if strings.HasSuffix(base, "Test.java") || strings.HasSuffix(base, "Tests.java") ||
		strings.HasSuffix(base, "Test.cs") || strings.HasSuffix(base, "Tests.cs") {
		return true
	}
	for _, suf := range []string{"_test.c", "_test.cc", "_test.cpp", "_test.cxx"} {
		if strings.HasSuffix(lowerBase, suf) {
			return true
		}
	}
	return false
}

func isKeyDoc(relPath string) bool {
	norm := filepath.ToSlash(relPath)
	lower := strings.ToLower(norm)
	base := strings.ToLower(filepath.Base(norm))

	if strings.HasPrefix(base, "readme") || strings.HasPrefix(base, "architecture") || strings.HasPrefix(base, "design") {
		ext := filepath.Ext(base)
		if ext == "" || ext == ".md" || ext == ".markdown" || ext == ".txt" || ext == ".rst" || ext == ".adoc" {
			return true
		}
	}
	if strings.HasPrefix(lower, "docs/adr/") || strings.Contains(lower, "/docs/adr/") {
		return true
	}
	if strings.HasSuffix(base, ".proto") || strings.HasSuffix(base, ".graphql") ||
		strings.HasSuffix(base, ".gql") || base == "schema.prisma" {
		return true
	}
	if (strings.HasPrefix(base, "openapi") || strings.HasPrefix(base, "swagger")) &&
		(strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".json")) {
		return true
	}
	if (strings.HasPrefix(lower, "migrations/") || strings.Contains(lower, "/migrations/")) &&
		strings.HasSuffix(base, ".sql") {
		return true
	}
	return false
}

// CountLinesAndSize returns line count and file size, returning 0 LOC for binary/huge files.
func CountLinesAndSize(fullPath string, maxSizeBytes int64) (int, int64, []byte) {
	st, err := os.Stat(fullPath)
	if err != nil || st.IsDir() {
		return 0, 0, nil
	}
	size := st.Size()
	if size == 0 || (maxSizeBytes > 0 && size > maxSizeBytes) {
		return 0, size, nil
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return 0, size, nil
	}
	// Skip binary files by checking NUL byte in prefix.
	checkLen := len(data)
	if checkLen > 8192 {
		checkLen = 8192
	}
	if bytes.IndexByte(data[:checkLen], 0) >= 0 {
		return 0, size, nil
	}
	lines := bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	return lines, size, data
}

func BuildTreeStats(files []FileInfo, truncated bool) TreeStats {
	stats := TreeStats{
		TotalFiles: len(files),
		Truncated:  truncated,
		Languages:  make(map[string]LangStat),
	}

	type dirAcc struct {
		files int
		loc   int
		langs map[string]int
	}
	dirs := make(map[string]*dirAcc)

	for _, f := range files {
		stats.TotalLOC += f.LOC
		if f.IsTest || IsTestFile(f.RelPath) {
			stats.TestFiles++
			stats.TestLOC += f.LOC
		} else {
			stats.ProdFiles++
			stats.ProdLOC += f.LOC
		}
		ls := stats.Languages[f.Lang]
		ls.Files++
		ls.LOC += f.LOC
		stats.Languages[f.Lang] = ls

		// Aggregate at depth 1 and depth 2 directories so big repos show meaningful clusters.
		dir := filepath.ToSlash(filepath.Dir(f.RelPath))
		parts := strings.Split(dir, "/")
		key := dir
		if len(parts) > 2 {
			key = parts[0] + "/" + parts[1]
		}
		acc, ok := dirs[key]
		if !ok {
			acc = &dirAcc{langs: make(map[string]int)}
			dirs[key] = acc
		}
		acc.files++
		acc.loc += f.LOC
		if f.Lang != "other" {
			acc.langs[f.Lang] += f.LOC
		}

		if reason := detectEntrypointReason(f.RelPath); reason != "" {
			stats.EntrypointCandidates = append(stats.EntrypointCandidates, EntrypointCandidate{
				Path:   f.RelPath,
				Reason: reason,
			})
		}
		if isKeyDoc(f.RelPath) {
			stats.KeyDocs = append(stats.KeyDocs, f.RelPath)
		}
	}

	dirList := make([]DirStat, 0, len(dirs))
	for d, acc := range dirs {
		type lc struct {
			lang string
			loc  int
		}
		var lcs []lc
		for k, v := range acc.langs {
			lcs = append(lcs, lc{k, v})
		}
		sort.Slice(lcs, func(i, j int) bool {
			if lcs[i].loc != lcs[j].loc {
				return lcs[i].loc > lcs[j].loc
			}
			return lcs[i].lang < lcs[j].lang
		})
		var top []string
		for i := 0; i < len(lcs) && i < 3; i++ {
			top = append(top, lcs[i].lang)
		}
		dirList = append(dirList, DirStat{
			Dir:      d,
			Files:    acc.files,
			LOC:      acc.loc,
			TopLangs: top,
		})
	}
	sort.Slice(dirList, func(i, j int) bool {
		if dirList[i].LOC != dirList[j].LOC {
			return dirList[i].LOC > dirList[j].LOC
		}
		return dirList[i].Dir < dirList[j].Dir
	})
	if len(dirList) > 60 {
		dirList = dirList[:60]
	}
	stats.TopDirectories = dirList

	if len(stats.EntrypointCandidates) > 40 {
		stats.EntrypointCandidates = stats.EntrypointCandidates[:40]
	}
	if len(stats.KeyDocs) > 0 {
		sort.Strings(stats.KeyDocs)
		if len(stats.KeyDocs) > 30 {
			stats.KeyDocs = stats.KeyDocs[:30]
		}
	}
	return stats
}

func detectEntrypointReason(rel string) string {
	base := strings.ToLower(filepath.Base(rel))
	lower := strings.ToLower(rel)

	// Skip obvious test files.
	if strings.Contains(lower, "test") || strings.Contains(lower, "spec") || strings.Contains(lower, "fixture") {
		return ""
	}

	switch base {
	case "main.go", "main.py", "__main__.py", "main.rs", "lib.rs", "program.cs",
		"main.ts", "index.ts", "index.js", "app.ts", "app.js", "server.ts", "server.js",
		"main.c", "main.cpp", "main.java", "application.java", "cli.py", "cli.ts", "cli.go":
		return "conventional_entrypoint"
	case "dockerfile", "docker-compose.yml", "docker-compose.yaml", "makefile", "justfile":
		return "build_or_runtime_manifest"
	}
	if strings.HasPrefix(lower, "cmd/") && strings.HasSuffix(base, ".go") {
		return "go_cmd_entrypoint"
	}
	if (strings.HasPrefix(lower, "src/bin/") || strings.Contains(lower, "/src/bin/")) && strings.HasSuffix(base, ".rs") {
		return "rust_bin_entrypoint"
	}
	return ""
}
