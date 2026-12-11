package verify

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MarkdownLintIssue records a broken CommonMark bold span before a non-space word/Hangul char.
type MarkdownLintIssue struct {
	Doc     string `json:"doc"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

// MarkdownFixReport summarizes deterministic CommonMark bold normalization.
type MarkdownFixReport struct {
	CheckedDocs          int                 `json:"checked_docs"`
	ModifiedDocs         int                 `json:"modified_docs"`
	FixedSpans           int                 `json:"fixed_spans"`
	RemainingBrokenSpans int                 `json:"remaining_broken_spans"`
	Issues               []MarkdownLintIssue `json:"issues"`
}

type boldSpan struct {
	openPos  int // byte index of opening "**"
	closePos int // byte index of closing "**"
}

// findBoldSpans finds paired "**...**" spans on a line while ignoring "**" inside inline code
// unless the bold delimiter immediately wraps the code span (e.g. **\`foo\`**).
func findBoldSpans(line string) []boldSpan {
	var positions []int
	inCode := false
	for i := 0; i < len(line); {
		if line[i] == '\\' && i+1 < len(line) {
			i += 2
			continue
		}
		if line[i] == '`' {
			inCode = !inCode
			i++
			continue
		}
		if !inCode && i+1 < len(line) && line[i] == '*' && line[i+1] == '*' {
			// Skip runs of 3+ asterisks (***).
			if (i > 0 && line[i-1] == '*') || (i+2 < len(line) && line[i+2] == '*') {
				i++
				continue
			}
			positions = append(positions, i)
			i += 2
			continue
		}
		i++
	}
	var spans []boldSpan
	for i := 0; i+1 < len(positions); i += 2 {
		spans = append(spans, boldSpan{openPos: positions[i], closePos: positions[i+1]})
	}
	return spans
}

// isBrokenClosingBold checks CommonMark right-flanking failure for closing "**":
// preceded by punctuation/symbol AND immediately followed by a non-space, non-punctuation char.
func isBrokenClosingBold(line string, sp boldSpan) bool {
	inner := line[sp.openPos+2 : sp.closePos]
	if inner == "" {
		return false
	}
	afterIdx := sp.closePos + 2
	if afterIdx >= len(line) {
		return false
	}
	lastInner, _ := utf8.DecodeLastRuneInString(inner)
	nextChar, _ := utf8.DecodeRuneInString(line[afterIdx:])
	if unicode.IsSpace(nextChar) || isCommonMarkPunct(nextChar) {
		return false
	}
	return isCommonMarkPunct(lastInner)
}

func isCommonMarkPunct(r rune) bool {
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

// rewriteBrokenSpan turns one broken "**inner**" (followed immediately by a word/Hangul char)
// into valid CommonMark without altering meaning or losing emphasis.
func rewriteBrokenSpan(inner string) string {
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		return "**" + inner + "**"
	}

	// Case 1: entire inner is a single inline code span (`foo`) -> drop redundant bold.
	if strings.HasPrefix(trimmed, "`") && strings.HasSuffix(trimmed, "`") && strings.Count(trimmed, "`") == 2 {
		return trimmed
	}

	// Case 2: entire inner is wrapped in symmetric quotes ("..." or '...') -> move quotes outside **.
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' && strings.Count(trimmed, `"`) == 2 {
		body := trimmed[1 : len(trimmed)-1]
		if body != "" {
			return `"` + rewriteMaybeInner(body) + `"`
		}
	}
	if len(trimmed) >= 2 && trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'' && strings.Count(trimmed, `'`) == 2 {
		body := trimmed[1 : len(trimmed)-1]
		if body != "" {
			return `'` + rewriteMaybeInner(body) + `'`
		}
	}

	// Case 3: trailing balanced parenthetical `prefix(paren)` -> `**prefix**(paren)` when prefix ends with word char.
	if strings.HasSuffix(trimmed, ")") {
		if openParen := findMatchingOpenParen(trimmed); openParen > 0 {
			prefix := strings.TrimRightFunc(trimmed[:openParen], unicode.IsSpace)
			paren := trimmed[openParen:]
			if prefix != "" {
				lastPre, _ := utf8.DecodeLastRuneInString(prefix)
				if !isCommonMarkPunct(lastPre) {
					return "**" + prefix + "**" + paren
				}
				// e.g. `**`code` (desc)**가` -> `` `code` (desc)가 `` or `**prefix** (paren)`
				if strings.HasPrefix(prefix, "`") && strings.HasSuffix(prefix, "`") && strings.Count(prefix, "`") == 2 {
					return prefix + " " + paren
				}
			}
		}
	}

	// Case 4: trailing inline code span `prefix `code`` -> `**prefix** `code``.
	if strings.HasSuffix(trimmed, "`") {
		if openTick := strings.LastIndex(trimmed[:len(trimmed)-1], "`"); openTick > 0 {
			prefix := strings.TrimRightFunc(trimmed[:openTick], unicode.IsSpace)
			code := trimmed[openTick:]
			if prefix != "" {
				lastPre, _ := utf8.DecodeLastRuneInString(prefix)
				if !isCommonMarkPunct(lastPre) {
					return "**" + prefix + "** " + code
				}
			}
		}
	}

	// Case 5 (catch-all): insert a single space after closing `**` so right-flanking succeeds.
	return "**" + inner + "** "
}

func rewriteMaybeInner(body string) string {
	lastR, _ := utf8.DecodeLastRuneInString(body)
	if isCommonMarkPunct(lastR) {
		return "**" + body + "**"
	}
	return "**" + body + "**"
}

func findMatchingOpenParen(s string) int {
	depth := 0
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// FixMarkdownLine normalizes all broken CommonMark bold spans on a single non-fenced markdown line.
func FixMarkdownLine(line string) (string, int) {
	spans := findBoldSpans(line)
	if len(spans) == 0 {
		return line, 0
	}

	var b strings.Builder
	b.Grow(len(line) + 16)
	cursor := 0
	fixes := 0

	for _, sp := range spans {
		if !isBrokenClosingBold(line, sp) {
			continue
		}
		b.WriteString(line[cursor:sp.openPos])
		inner := line[sp.openPos+2 : sp.closePos]
		b.WriteString(rewriteBrokenSpan(inner))
		cursor = sp.closePos + 2
		fixes++
	}
	if fixes == 0 {
		return line, 0
	}
	b.WriteString(line[cursor:])
	return b.String(), fixes
}

// DetectBrokenBoldSpans returns snippets of any broken CommonMark bold spans on a line.
func DetectBrokenBoldSpans(line string) []string {
	var out []string
	for _, sp := range findBoldSpans(line) {
		if isBrokenClosingBold(line, sp) {
			end := sp.closePos + 2
			if _, sz := utf8.DecodeRuneInString(line[end:]); sz > 0 {
				end += sz
			}
			out = append(out, line[sp.openPos:end])
		}
	}
	return out
}

// FixMarkdown normalizes (or checks, if checkOnly=true) broken CommonMark bold spans
// across a single markdown file or directory of markdown files.
func FixMarkdown(targetPath string, checkOnly bool) (MarkdownFixReport, error) {
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return MarkdownFixReport{}, fmt.Errorf("resolve target: %w", err)
	}
	st, err := os.Stat(absTarget)
	if err != nil {
		return MarkdownFixReport{}, fmt.Errorf("stat target: %w", err)
	}

	var docs []string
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
			return MarkdownFixReport{}, err
		}
		sort.Strings(docs)
	} else {
		docs = []string{absTarget}
	}

	report := MarkdownFixReport{CheckedDocs: len(docs), Issues: []MarkdownLintIssue{}}

	for _, doc := range docs {
		raw, err := os.ReadFile(doc)
		if err != nil {
			return MarkdownFixReport{}, fmt.Errorf("read %s: %w", doc, err)
		}
		docName := filepath.Base(doc)
		if rel, err := filepath.Rel(absTarget, doc); err == nil && rel != "." {
			docName = filepath.ToSlash(rel)
		}

		lines := strings.Split(string(raw), "\n")
		inFence := false
		docModified := false

		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "```") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}

			if !checkOnly {
				fixed, count := FixMarkdownLine(line)
				if count > 0 {
					lines[i] = fixed
					report.FixedSpans += count
					docModified = true
				}
			}

			for _, snippet := range DetectBrokenBoldSpans(lines[i]) {
				report.RemainingBrokenSpans++
				report.Issues = append(report.Issues, MarkdownLintIssue{
					Doc:     docName,
					Line:    i + 1,
					Snippet: snippet,
				})
			}
		}

		if docModified && !checkOnly {
			if err := os.WriteFile(doc, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				return MarkdownFixReport{}, fmt.Errorf("write %s: %w", doc, err)
			}
			report.ModifiedDocs++
		}
	}

	return report, nil
}

func WriteMarkdownReport(path string, r MarkdownFixReport) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
