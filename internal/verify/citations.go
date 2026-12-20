package verify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CitationIssue records an invalid or unverifiable file:line reference in a guide.
type CitationIssue struct {
	SourceDoc  string `json:"source_doc"`
	SourceLine int    `json:"source_line"`
	Raw        string `json:"raw"`
	Path       string `json:"path"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
	FileLines  int    `json:"file_lines,omitempty"`
	Reason     string `json:"reason"`
}

// CitationReport summarizes deterministic file:line verification across markdown files.
type CitationReport struct {
	CheckedDocs      int             `json:"checked_docs"`
	TotalCitations   int             `json:"total_citations"`
	ValidCitations   int             `json:"valid_citations"`
	InvalidCitations int             `json:"invalid_citations"`
	Issues           []CitationIssue `json:"issues"`
}

type lineRange struct {
	start int
	end   int
}

type parsedCitation struct {
	raw    string
	path   string
	ranges []lineRange
}

var knownExtensionlessFiles = map[string]bool{
	"Dockerfile":    true,
	"Makefile":      true,
	"Justfile":      true,
	"Jenkinsfile":   true,
	"Vagrantfile":   true,
	"Containerfile": true,
	"Procfile":      true,
	"Rakefile":      true,
	"Gemfile":       true,
}

var hostPortTLDs = map[string]bool{
	".com":       true,
	".org":       true,
	".net":       true,
	".io":        true,
	".dev":       true,
	".app":       true,
	".local":     true,
	".internal":  true,
	".lan":       true,
	".corp":      true,
	".svc":       true,
	".cluster":   true,
	".localhost": true,
	".arpa":      true,
	".example":   true,
	".invalid":   true,
	".edu":       true,
	".gov":       true,
	".mil":       true,
	".cloud":     true,
	".home":      true,
}

// Match repo-relative file paths including modern framework segments ([id], (group), +page.svelte, @scope)
// and well-known extensionless files (Dockerfile, Makefile, etc.).
const (
	citationPathSeg       = `(?:[A-Za-z0-9_@+.-]|\[+[A-Za-z0-9_.+-]+\]+|\([A-Za-z0-9_.+-]+\))+`
	citationExtFile       = citationPathSeg + `\.[A-Za-z0-9_+-]+`
	citationExtlessFile   = `(?:Dockerfile|Makefile|Justfile|Jenkinsfile|Vagrantfile|Containerfile|Procfile|Rakefile|Gemfile)`
	citationRepoPathRegex = `(?:` + citationPathSeg + `/)*(?:` + citationExtFile + `|` + citationExtlessFile + `)`
)

var (
	reColonRef = regexp.MustCompile(`(` + citationRepoPathRegex + `):(\d+(?:-\d+)?(?:,\s*\d+(?:-\d+)?)*)`)
	reHashLRef = regexp.MustCompile(`(?:file://(/` + citationRepoPathRegex + `)|(` + citationRepoPathRegex + `))#L(\d+)(?:-L?(\d+))?`)
)

// VerifyCitations validates all file:line references in targetPath (a .md file or directory of .md files)
// against actual files and line counts inside repoRoot.
func VerifyCitations(repoRoot, targetPath string) (CitationReport, error) {
	absRepo, err := filepath.Abs(repoRoot)
	if err != nil {
		return CitationReport{}, fmt.Errorf("resolve repo root: %w", err)
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return CitationReport{}, fmt.Errorf("resolve target path: %w", err)
	}

	docs, err := collectMarkdownDocs(absTarget)
	if err != nil {
		return CitationReport{}, fmt.Errorf("collect docs: %w", err)
	}

	lineCache := make(map[string]int) // relPath -> lineCount (-1 if missing)
	getLines := func(rel string) int {
		if n, ok := lineCache[rel]; ok {
			return n
		}
		full := filepath.Join(absRepo, filepath.FromSlash(rel))
		// Guard against path traversal outside repo root.
		cleanFull := filepath.Clean(full)
		if !strings.HasPrefix(cleanFull, absRepo+string(filepath.Separator)) && cleanFull != absRepo {
			lineCache[rel] = -1
			return -1
		}
		data, err := os.ReadFile(cleanFull)
		if err != nil {
			lineCache[rel] = -1
			return -1
		}
		lines := bytes.Count(data, []byte{'\n'})
		if len(data) > 0 && data[len(data)-1] != '\n' {
			lines++
		}
		lineCache[rel] = lines
		return lines
	}

	report := CitationReport{CheckedDocs: len(docs), Issues: []CitationIssue{}}

	for _, doc := range docs {
		data, err := os.ReadFile(doc)
		if err != nil {
			return CitationReport{}, fmt.Errorf("read %s: %w", doc, err)
		}
		docName := filepath.Base(doc)
		if relDoc, err := filepath.Rel(absTarget, doc); err == nil && relDoc != "." {
			docName = filepath.ToSlash(relDoc)
		}

		var ft fenceTracker
		for idx, line := range strings.Split(string(data), "\n") {
			inFence, isFenceLine := ft.Step(line)
			if inFence || isFenceLine {
				continue
			}
			lineNo := idx + 1

			citations := extractLineCitations(line, absRepo)
			seenInLine := make(map[string]bool)

			for _, cit := range citations {
				for _, rg := range cit.ranges {
					key := fmt.Sprintf("%s:%d-%d", cit.path, rg.start, rg.end)
					if seenInLine[key] {
						continue
					}
					seenInLine[key] = true

					report.TotalCitations++
					totalLines := getLines(cit.path)
					switch {
					case totalLines < 0:
						report.InvalidCitations++
						report.Issues = append(report.Issues, CitationIssue{
							SourceDoc:  docName,
							SourceLine: lineNo,
							Raw:        cit.raw,
							Path:       cit.path,
							StartLine:  rg.start,
							EndLine:    rg.end,
							Reason:     "file_not_found",
						})
					case rg.start < 1 || rg.end < rg.start:
						report.InvalidCitations++
						report.Issues = append(report.Issues, CitationIssue{
							SourceDoc:  docName,
							SourceLine: lineNo,
							Raw:        cit.raw,
							Path:       cit.path,
							StartLine:  rg.start,
							EndLine:    rg.end,
							FileLines:  totalLines,
							Reason:     "invalid_line_range",
						})
					case rg.start > totalLines || rg.end > totalLines:
						report.InvalidCitations++
						report.Issues = append(report.Issues, CitationIssue{
							SourceDoc:  docName,
							SourceLine: lineNo,
							Raw:        cit.raw,
							Path:       cit.path,
							StartLine:  rg.start,
							EndLine:    rg.end,
							FileLines:  totalLines,
							Reason:     "line_out_of_bounds",
						})
					default:
						report.ValidCitations++
					}
				}
			}
		}
	}

	return report, nil
}

// extractLineCitations extracts all colon-style (including comma-separated multi-range)
// and #L-style citations from a single non-fenced markdown line.
func extractLineCitations(line, absRepo string) []parsedCitation {
	var out []parsedCitation

	for _, idx := range reColonRef.FindAllStringSubmatchIndex(line, -1) {
		start, end := idx[0], idx[1]
		if !hasValidLeadingCitationBoundary(line, start) {
			continue
		}
		rawPath := line[idx[2]:idx[3]]
		rangesStr := line[idx[4]:idx[5]]

		p := normalizeCitationPath(rawPath, absRepo)
		if p == "" || isIgnoredRef(p, line, line[start:end], absRepo) {
			continue
		}

		backticked := start > 0 && line[start-1] == '`' && end < len(line) && line[end] == '`'
		ranges, consumedLen := parseColonRanges(rangesStr, backticked)
		if len(ranges) == 0 {
			continue
		}
		actualEnd := idx[4] + consumedLen
		if !hasValidTrailingCitationBoundary(line, actualEnd) {
			continue
		}

		out = append(out, parsedCitation{
			raw:    strings.TrimSpace(line[start:actualEnd]),
			path:   p,
			ranges: ranges,
		})
	}

	for _, idx := range reHashLRef.FindAllStringSubmatchIndex(line, -1) {
		start, end := idx[0], idx[1]
		var rawPath string
		if idx[2] >= 0 && idx[3] >= 0 {
			rawPath = line[idx[2]:idx[3]]
		} else if idx[4] >= 0 && idx[5] >= 0 {
			rawPath = line[idx[4]:idx[5]]
			if !hasValidLeadingCitationBoundary(line, start) {
				continue
			}
		}
		p := normalizeCitationPath(rawPath, absRepo)
		if p == "" || isIgnoredRef(p, line, line[start:end], absRepo) {
			continue
		}
		s, err1 := strconv.Atoi(line[idx[6]:idx[7]])
		if err1 != nil {
			continue
		}
		e := s
		if idx[8] >= 0 && idx[9] >= 0 {
			if parsed, err2 := strconv.Atoi(line[idx[8]:idx[9]]); err2 == nil {
				e = parsed
			}
		}
		out = append(out, parsedCitation{
			raw:    strings.TrimSpace(line[start:end]),
			path:   p,
			ranges: []lineRange{{start: s, end: e}},
		})
	}

	return out
}

func hasValidLeadingCitationBoundary(line string, start int) bool {
	if start <= 0 {
		return true
	}
	prev, _ := utf8.DecodeLastRuneInString(line[:start])
	if unicode.IsSpace(prev) || prev > 0x7F {
		return true
	}
	if isCommonMarkPunct(prev) {
		switch prev {
		case '/', '\\', '.', '-', '_', '@', '+':
			return false
		default:
			return true
		}
	}
	return false
}

func hasValidTrailingCitationBoundary(line string, end int) bool {
	if end >= len(line) {
		return true
	}
	next, _ := utf8.DecodeRuneInString(line[end:])
	if next >= '0' && next <= '9' {
		return false
	}
	if (next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') {
		return false
	}
	if next == '-' && end+1 < len(line) && line[end+1] >= '0' && line[end+1] <= '9' {
		return false
	}
	return true
}

// parseColonRanges splits comma-separated line numbers/ranges (e.g. "9-32,110-132" or "9-32, 110-132").
// Outside backticks, a comma followed by whitespace and a lone number (no '-') stops parsing so
// prose like "src/app.go:3, 10 items" does not treat "10" as a line number.
func parseColonRanges(s string, backticked bool) ([]lineRange, int) {
	parts := strings.Split(s, ",")
	var ranges []lineRange
	consumed := 0
	for i, part := range parts {
		trimmed := strings.TrimSpace(part)
		hasLeadingSpace := len(part) > 0 && (part[0] == ' ' || part[0] == '\t')
		if i > 0 && !backticked && hasLeadingSpace && !strings.Contains(trimmed, "-") {
			break
		}
		rg, ok := parseSingleRange(trimmed)
		if !ok {
			break
		}
		ranges = append(ranges, rg)
		if i == 0 {
			consumed = len(part)
		} else {
			consumed += 1 + len(part)
		}
	}
	return ranges, consumed
}

func parseSingleRange(s string) (lineRange, bool) {
	if dash := strings.IndexByte(s, '-'); dash >= 0 {
		a, err1 := strconv.Atoi(s[:dash])
		b, err2 := strconv.Atoi(s[dash+1:])
		if err1 != nil || err2 != nil {
			return lineRange{}, false
		}
		return lineRange{start: a, end: b}, true
	}
	a, err := strconv.Atoi(s)
	if err != nil {
		return lineRange{}, false
	}
	return lineRange{start: a, end: a}, true
}

func normalizeCitationPath(raw, absRepo string) string {
	p := strings.TrimPrefix(raw, "./")
	// Convert absolute file:// path inside repo to repo-relative path.
	if filepath.IsAbs(p) {
		if absRepo == "" {
			return ""
		}
		if rel, err := filepath.Rel(absRepo, p); err == nil && !strings.HasPrefix(rel, "..") {
			p = filepath.ToSlash(rel)
		} else {
			return ""
		}
	}
	return filepath.ToSlash(p)
}

func isIgnoredRef(path, fullLine, rawMatch, absRepo string) bool {
	lower := strings.ToLower(path)
	// Ignore URLs like https://example.com:8080 or localhost:3000.
	if strings.Contains(fullLine, "://"+path) || strings.HasPrefix(lower, "http") {
		return true
	}
	if isLikelyHostPort(path, absRepo) {
		return true
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" {
		// Allow well-known extensionless repo files (Dockerfile, Makefile, etc.).
		return !knownExtensionlessFiles[filepath.Base(path)]
	}
	if len(ext) > 10 {
		return true
	}
	// Ignore bare version-like numbers such as v1.2.3:4.
	if _, err := strconv.Atoi(strings.TrimPrefix(ext, ".")); err == nil {
		return true
	}
	_ = rawMatch
	return false
}

// isLikelyHostPort ignores obvious host:port and IP:port literals (e.g. api.example.com:443,
// redis.internal:6379, db.local:5432, 0.0.0.0:8080, 127.0.0.1:3000) when the path has no
// directory separator and does not literally exist as a file in repoRoot.
func isLikelyHostPort(path, absRepo string) bool {
	if strings.Contains(path, "/") {
		return false
	}
	if repoFileExists(absRepo, path) {
		return false
	}
	if net.ParseIP(path) != nil {
		return true
	}
	ext := strings.ToLower(filepath.Ext(path))
	return hostPortTLDs[ext]
}

func repoFileExists(absRepo, rel string) bool {
	if absRepo == "" {
		return false
	}
	cleanFull := filepath.Clean(filepath.Join(absRepo, filepath.FromSlash(rel)))
	if !strings.HasPrefix(cleanFull, absRepo+string(filepath.Separator)) && cleanFull != absRepo {
		return false
	}
	st, err := os.Stat(cleanFull)
	return err == nil && !st.IsDir()
}

func WriteReport(path string, r CitationReport) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
