package verify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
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

// Match backticked or bare repo-relative file:line(-end) and file#Lline(-Lend) references.
// Requires either a directory slash or a known source extension to avoid matching URLs or timestamps.
var (
	reColonRef = regexp.MustCompile(`(?m)(?:^|[\s(\[` + "`" + `"'<])((?:[A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+\.[A-Za-z0-9_+-]+):(\d+)(?:-(\d+))?(?:$|[\s)\]` + "`" + `"',.;:>])`)
	reHashLRef = regexp.MustCompile(`(?m)(?:file://)?((?:[A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+\.[A-Za-z0-9_+-]+)#L(\d+)(?:-L?(\d+))?`)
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

	var docs []string
	st, err := os.Stat(absTarget)
	if err != nil {
		return CitationReport{}, fmt.Errorf("stat target: %w", err)
	}
	if st.IsDir() {
		err = filepath.WalkDir(absTarget, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				docs = append(docs, p)
			}
			return nil
		})
		if err != nil {
			return CitationReport{}, err
		}
		sort.Strings(docs)
	} else {
		docs = []string{absTarget}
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

		inFence := false
		for idx, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "```") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			lineNo := idx + 1

			type matchRef struct {
				raw       string
				path      string
				startLine int
				endLine   int
			}
			var refs []matchRef
			seenInLine := make(map[string]bool)

			collect := func(re *regexp.Regexp) {
				for _, m := range re.FindAllStringSubmatch(line, -1) {
					p := normalizeCitationPath(m[1], absRepo)
					if p == "" || isIgnoredRef(p, line, m[0]) {
						continue
					}
					s, err1 := strconv.Atoi(m[2])
					if err1 != nil {
						continue
					}
					e := s
					if m[3] != "" {
						if parsed, err2 := strconv.Atoi(m[3]); err2 == nil {
							e = parsed
						}
					}
					key := fmt.Sprintf("%s:%d-%d", p, s, e)
					if seenInLine[key] {
						continue
					}
					seenInLine[key] = true
					refs = append(refs, matchRef{
						raw:       strings.TrimSpace(m[0]),
						path:      p,
						startLine: s,
						endLine:   e,
					})
				}
			}

			collect(reColonRef)
			collect(reHashLRef)

			for _, ref := range refs {
				report.TotalCitations++
				totalLines := getLines(ref.path)
				switch {
				case totalLines < 0:
					report.InvalidCitations++
					report.Issues = append(report.Issues, CitationIssue{
						SourceDoc:  docName,
						SourceLine: lineNo,
						Raw:        ref.raw,
						Path:       ref.path,
						StartLine:  ref.startLine,
						EndLine:    ref.endLine,
						Reason:     "file_not_found",
					})
				case ref.startLine < 1 || ref.endLine < ref.startLine:
					report.InvalidCitations++
					report.Issues = append(report.Issues, CitationIssue{
						SourceDoc:  docName,
						SourceLine: lineNo,
						Raw:        ref.raw,
						Path:       ref.path,
						StartLine:  ref.startLine,
						EndLine:    ref.endLine,
						FileLines:  totalLines,
						Reason:     "invalid_line_range",
					})
				case ref.startLine > totalLines || ref.endLine > totalLines:
					report.InvalidCitations++
					report.Issues = append(report.Issues, CitationIssue{
						SourceDoc:  docName,
						SourceLine: lineNo,
						Raw:        ref.raw,
						Path:       ref.path,
						StartLine:  ref.startLine,
						EndLine:    ref.endLine,
						FileLines:  totalLines,
						Reason:     "line_out_of_bounds",
					})
				default:
					report.ValidCitations++
				}
			}
		}
	}

	return report, nil
}

func normalizeCitationPath(raw, absRepo string) string {
	p := strings.TrimPrefix(raw, "./")
	// Convert absolute file:// path inside repo to repo-relative path.
	if filepath.IsAbs(p) {
		if rel, err := filepath.Rel(absRepo, p); err == nil && !strings.HasPrefix(rel, "..") {
			p = filepath.ToSlash(rel)
		} else {
			return ""
		}
	}
	return filepath.ToSlash(p)
}

func isIgnoredRef(path, fullLine, rawMatch string) bool {
	lower := strings.ToLower(path)
	// Ignore URLs like https://example.com:8080 or localhost:3000.
	if strings.Contains(fullLine, "://"+path) || strings.HasPrefix(lower, "http") {
		return true
	}
	// Ignore bare version-like numbers such as v1.2.3:4.
	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" || len(ext) > 10 {
		return true
	}
	if _, err := strconv.Atoi(strings.TrimPrefix(ext, ".")); err == nil {
		return true
	}
	_ = rawMatch
	return false
}

func WriteReport(path string, r CitationReport) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
