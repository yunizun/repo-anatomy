package scanner

import (
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// LibUsageSample records a representative code location using an external dependency.
type LibUsageSample struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

// LibUsageEntry maps one external dependency to its importing files and sample call sites.
type LibUsageEntry struct {
	Dependency     string           `json:"dependency"`
	ImportingFiles []string         `json:"importing_files"`
	FileCount      int              `json:"file_count"`
	Samples        []LibUsageSample `json:"samples,omitempty"`
}

// LibUsageReport is written to analysis/00_static/lib_usage.json.
type LibUsageReport struct {
	Entries []LibUsageEntry `json:"entries"`
}

// MapLibraryUsage correlates manifest dependencies with AST imports and representative rg snippets.
func MapLibraryUsage(repoRoot string, manifests ManifestReport, analyses []FileAnalysis) LibUsageReport {
	var report LibUsageReport
	if len(manifests.UniqueDeps) == 0 {
		return report
	}

	// Build match tokens for each dependency (e.g. "github.com/gin-gonic/gin" -> ["github.com/gin-gonic/gin", "gin"]).
	depFiles := make(map[string]map[string]bool)
	for _, dep := range manifests.UniqueDeps {
		depFiles[dep] = make(map[string]bool)
	}

	for _, fa := range analyses {
		for _, imp := range fa.Imports {
			impLower := strings.ToLower(imp)
			for _, dep := range manifests.UniqueDeps {
				if matchesImport(dep, impLower) {
					depFiles[dep][fa.Path] = true
				}
			}
		}
	}

	rgPath, err := exec.LookPath("rg")
	hasRg := err == nil

	entries := make([]LibUsageEntry, 0, len(manifests.UniqueDeps))
	for _, dep := range manifests.UniqueDeps {
		fileSet := depFiles[dep]
		files := make([]string, 0, len(fileSet))
		for f := range fileSet {
			files = append(files, f)
		}
		sort.Slice(files, func(i, j int) bool {
			ti, tj := IsTestFile(files[i]), IsTestFile(files[j])
			if ti != tj {
				return !ti
			}
			return files[i] < files[j]
		})

		entry := LibUsageEntry{
			Dependency:     dep,
			ImportingFiles: capStrings(files, 15),
			FileCount:      len(files),
		}
		entries = append(entries, entry)
	}

	// Sort by usage count descending so the most central external libraries come first.
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].FileCount != entries[j].FileCount {
			return entries[i].FileCount > entries[j].FileCount
		}
		return entries[i].Dependency < entries[j].Dependency
	})

	if len(entries) > 40 {
		entries = entries[:40]
	}

	// Fetch compact usage snippets via rg for top 20 external dependencies.
	if hasRg {
		limit := len(entries)
		if limit > 20 {
			limit = 20
		}
		for i := 0; i < limit; i++ {
			token := depSearchToken(entries[i].Dependency)
			if len(token) < 3 {
				continue
			}
			samples := findRgSamples(rgPath, repoRoot, token, 4)
			entries[i].Samples = samples
			if entries[i].FileCount == 0 && len(samples) > 0 {
				seen := make(map[string]bool)
				for _, s := range samples {
					if !seen[s.Path] {
						seen[s.Path] = true
						entries[i].ImportingFiles = append(entries[i].ImportingFiles, s.Path)
					}
				}
				entries[i].FileCount = len(entries[i].ImportingFiles)
			}
		}
	}

	report.Entries = entries
	return report
}

func matchesImport(dep, impLower string) bool {
	d := strings.ToLower(dep)
	if impLower == d || strings.HasPrefix(impLower, d+"/") || strings.HasPrefix(impLower, d+".") || strings.HasPrefix(impLower, d+"::") {
		return true
	}
	// Python/Rust crates often convert '-' in manifest to '_' in imports.
	underscored := strings.ReplaceAll(d, "-", "_")
	if underscored != d {
		if impLower == underscored || strings.HasPrefix(impLower, underscored+".") || strings.HasPrefix(impLower, underscored+"::") {
			return true
		}
	}
	// Maven group:artifact -> check artifact segment.
	if idx := strings.IndexByte(d, ':'); idx >= 0 && idx+1 < len(d) {
		art := d[idx+1:]
		if len(art) >= 4 && strings.Contains(impLower, art) {
			return true
		}
	}
	return false
}

func isGoMajorVersionSeg(s string) bool {
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func depSearchToken(dep string) string {
	// Use the full dep if scoped/dotted, or last non-version path segment for Go module paths.
	if strings.Contains(dep, "/") && !strings.HasPrefix(dep, "@") {
		parts := strings.Split(dep, "/")
		last := parts[len(parts)-1]
		if len(parts) >= 2 && isGoMajorVersionSeg(last) {
			return parts[len(parts)-2]
		}
		return last
	}
	if idx := strings.IndexByte(dep, ':'); idx >= 0 && idx+1 < len(dep) {
		return dep[idx+1:]
	}
	return dep
}

func findRgSamples(rgPath, repoRoot, token string, maxSamples int) []LibUsageSample {
	cmd := exec.Command(rgPath, "--no-heading", "--line-number", "--fixed-strings",
		"--max-count", "2",
		"--glob", "!*.lock",
		"--glob", "!package-lock.json",
		"--glob", "!go.sum",
		"--glob", "!*.md",
		"--glob", "!.git/**",
		"--glob", "!*_test.*",
		"--glob", "!*.test.*",
		"--glob", "!*.spec.*",
		token, ".")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	collectCap := maxSamples * 4
	var samples []LibUsageSample
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if len(samples) >= collectCap {
			break
		}
		if line == "" {
			continue
		}
		// format: path:line:text
		first := strings.IndexByte(line, ':')
		if first <= 0 {
			continue
		}
		rest := line[first+1:]
		second := strings.IndexByte(rest, ':')
		if second <= 0 {
			continue
		}
		ln, err := strconv.Atoi(rest[:second])
		if err != nil {
			continue
		}
		snippet := strings.TrimSpace(rest[second+1:])
		if len(snippet) > 120 {
			snippet = snippet[:120] + "..."
		}
		p := strings.TrimPrefix(filepath.ToSlash(line[:first]), "./")
		samples = append(samples, LibUsageSample{
			Path:    p,
			Line:    ln,
			Snippet: snippet,
		})
	}
	sort.SliceStable(samples, func(i, j int) bool {
		ti, tj := IsTestFile(samples[i].Path), IsTestFile(samples[j].Path)
		if ti != tj {
			return !ti
		}
		return false
	})
	if len(samples) > maxSamples {
		samples = samples[:maxSamples]
	}
	return samples
}

func capStrings(in []string, max int) []string {
	if len(in) <= max {
		return in
	}
	return in[:max]
}
