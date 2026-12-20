package verify

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// LintIssue records a deterministic guide quality error or warning.
type LintIssue struct {
	Doc      string `json:"doc"`
	Line     int    `json:"line"`
	Severity string `json:"severity"` // "error" or "warning"
	Rule     string `json:"rule"`
	Snippet  string `json:"snippet"`
	Message  string `json:"message"`
}

// GuideLintReport summarizes deterministic guide lint checks across markdown files.
type GuideLintReport struct {
	CheckedDocs  int         `json:"checked_docs"`
	ErrorCount   int         `json:"error_count"`
	WarningCount int         `json:"warning_count"`
	Issues       []LintIssue `json:"issues"`
}

var (
	reATXHeading        = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*$`)
	reNumberedSection   = regexp.MustCompile(`^(?:(?:Section|제)\s*)?(\d+\.\d+(?:\.\d+)*)(?:$|[.\s:：—–-])`)
	reKoreanSectionRef  = regexp.MustCompile(`(?:^|[^\d.vV])(\d+\.\d+(?:\.\d+)*)\s*절`)
	reEnglishSectionRef = regexp.MustCompile(`(?i)\bSection\s+(\d+\.\d+(?:\.\d+)*)\b`)
	reKoreanPhantomRef  = regexp.MustCompile(`(?:^|[^\d.vV])(\d+\.\d+(?:\.\d+)*)\s*절의\s+` + "`" + `([^` + "`" + `\n]+)` + "`")
	reEnglishPhantomRef = regexp.MustCompile(`(?i)\bSection\s+(\d+\.\d+(?:\.\d+)*)['’]s\s+` + "`" + `([^` + "`" + `\n]+)` + "`")

	reLatexCmd       = regexp.MustCompile(`\\[A-Za-z{}\[\]|]`)
	reLatexBigO      = regexp.MustCompile(`^[OΘΩo]\([^)]+\)$`)
	reLatexMathExpr  = regexp.MustCompile(`[A-Za-z]\s*[=×+*/<>≤≥≠-]\s*[A-Za-z0-9]`)
	reShellEnvVar    = regexp.MustCompile(`^[A-Z][A-Z0-9_]*[,;:+/\s-]*$`)
	reMermaidBranchQ = regexp.MustCompile(`^\s*(?:loop|alt|else|opt)\s+"[^"]+"\s*$`)
	reMermaidGeneric = regexp.MustCompile(`<(\*?[A-Za-z_][A-Za-z0-9_.*\[\]]*(?:\s*,\s*\*?[A-Za-z_][A-Za-z0-9_.*\[\]]*)*)>`)
	reScaffoldTag    = regexp.MustCompile(`(?i)\[(?:Core|Pattern|Peripheral)\]|\(80/20\s+Compression\)`)
	reScaffoldSlug   = regexp.MustCompile(`\([a-z0-9]+(?:-[a-z0-9]+){2,}\)\s*$`)
	reHTMLBreakTag   = regexp.MustCompile(`(?i)<br\s*/?>`)
)

type loadedDoc struct {
	absPath string
	name    string
	lines   []string
}

// LintGuide runs deterministic structural, formatting, diagram, and citation quality
// checks across targetPath (a .md file or directory of .md files).
func LintGuide(repoRoot, targetPath string) (GuideLintReport, error) {
	var absRepo string
	if repoRoot != "" {
		var err error
		absRepo, err = filepath.Abs(repoRoot)
		if err != nil {
			return GuideLintReport{}, fmt.Errorf("resolve repo root: %w", err)
		}
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return GuideLintReport{}, fmt.Errorf("resolve target path: %w", err)
	}

	docPaths, err := collectMarkdownDocs(absTarget)
	if err != nil {
		return GuideLintReport{}, fmt.Errorf("collect docs: %w", err)
	}

	docs := make([]loadedDoc, 0, len(docPaths))
	for _, p := range docPaths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return GuideLintReport{}, fmt.Errorf("read %s: %w", p, err)
		}
		name := filepath.Base(p)
		if rel, err := filepath.Rel(absTarget, p); err == nil && rel != "." {
			name = filepath.ToSlash(rel)
		}
		docs = append(docs, loadedDoc{
			absPath: p,
			name:    name,
			lines:   strings.Split(string(raw), "\n"),
		})
	}

	// Pass 1: Build global numbered-section registry and capture each section's text
	// (including subsections) for broken_section_ref and phantom_symbol_ref.
	sectionBodies := collectSectionBodies(docs)

	report := GuideLintReport{
		CheckedDocs: len(docs),
		Issues:      []LintIssue{},
	}
	addIssue := func(iss LintIssue) {
		if iss.Severity == "error" {
			report.ErrorCount++
		} else {
			report.WarningCount++
		}
		report.Issues = append(report.Issues, iss)
	}

	checkSectionRefs := len(sectionBodies) >= 3

	// Pass 2: Run all deterministic rules on each document.
	for _, doc := range docs {
		var ft fenceTracker
		inMermaid := false
		mermaidType := "" // "", "sequence", "state", "other"
		nonMermaidCodeBlocks := 0

		for idx, rawLine := range doc.lines {
			line := strings.TrimRight(rawLine, "\r")
			lineNo := idx + 1
			wasInFence := ft.InFence()
			inFence, isFenceLine := ft.Step(line)

			if isFenceLine {
				if !wasInFence && inFence {
					lang := ft.Lang()
					if lang == "mermaid" {
						inMermaid = true
						mermaidType = ""
					} else {
						inMermaid = false
						nonMermaidCodeBlocks++
					}
				} else if wasInFence && !inFence {
					inMermaid = false
					mermaidType = ""
				}
				continue
			}

			if inFence {
				if inMermaid {
					trimmed := strings.TrimSpace(stripBlockquotePrefix(line))
					if trimmed == "" || strings.HasPrefix(trimmed, "%%") {
						continue
					}
					if mermaidType == "" {
						mermaidType = detectMermaidDiagramType(trimmed)
					}
					// Rule 4: mermaid_quoted_label
					if (mermaidType == "sequence" || mermaidType == "state") && hasMermaidQuotedLabel(trimmed) {
						addIssue(LintIssue{
							Doc:      doc.name,
							Line:     lineNo,
							Severity: "error",
							Rule:     "mermaid_quoted_label",
							Snippet:  truncateSnippet(trimmed, 120),
							Message:  "Mermaid sequence/state diagram label is wrapped in literal quotes; remove surrounding \"...\" so quotes are not rendered verbatim",
						})
					}
					// Rule 5: mermaid_html_generic
					if gen, ok := findMermaidHTMLGeneric(trimmed); ok {
						addIssue(LintIssue{
							Doc:      doc.name,
							Line:     lineNo,
							Severity: "error",
							Rule:     "mermaid_html_generic",
							Snippet:  gen,
							Message:  fmt.Sprintf("raw angle-bracket generic %s inside Mermaid block breaks HTML/SVG rendering; escape or replace angle brackets", gen),
						})
					}
					// Rule 6: mermaid_literal_newline
					if hasMermaidLiteralNewline(trimmed) {
						addIssue(LintIssue{
							Doc:      doc.name,
							Line:     lineNo,
							Severity: "warning",
							Rule:     "mermaid_literal_newline",
							Snippet:  truncateSnippet(trimmed, 120),
							Message:  `literal "\n" inside quoted Mermaid label; use "<br/>" instead`,
						})
					}
				}
				continue
			}

			trimmed := strings.TrimSpace(line)

			// Rule 7: leaked_scaffolding (headings)
			if hm := reATXHeading.FindStringSubmatch(trimmed); hm != nil {
				headingText := hm[2]
				if leaked := findLeakedScaffolding(headingText); leaked != "" {
					addIssue(LintIssue{
						Doc:      doc.name,
						Line:     lineNo,
						Severity: "error",
						Rule:     "leaked_scaffolding",
						Snippet:  truncateSnippet(trimmed, 120),
						Message:  fmt.Sprintf("heading contains internal pipeline scaffolding %q; rewrite as clean reader-facing title", leaked),
					})
				}
			}

			proseNoCode := stripInlineCode(line)

			// Rule 1: broken_section_ref
			if checkSectionRefs {
				for _, secID := range findSectionRefs(proseNoCode) {
					if _, exists := sectionBodies[secID]; !exists {
						addIssue(LintIssue{
							Doc:      doc.name,
							Line:     lineNo,
							Severity: "error",
							Rule:     "broken_section_ref",
							Snippet:  secID,
							Message:  fmt.Sprintf("referenced section %s does not exist in guide headings", secID),
						})
					}
				}
			}

			// Rule 2: phantom_symbol_ref
			for _, ref := range findPhantomSymbolCandidates(line) {
				body, exists := sectionBodies[ref.sectionID]
				if !exists {
					continue
				}
				if !sectionContainsSymbol(body, ref.symbol) {
					addIssue(LintIssue{
						Doc:      doc.name,
						Line:     lineNo,
						Severity: "error",
						Rule:     "phantom_symbol_ref",
						Snippet:  fmt.Sprintf("%s -> `%s`", ref.sectionID, ref.symbol),
						Message:  fmt.Sprintf("symbol `%s` referenced in section %s does not appear anywhere in section %s", ref.symbol, ref.sectionID, ref.sectionID),
					})
				}
			}

			// Rule 3: raw_latex_math
			if mathSnip, ok := findRawLatexMath(proseNoCode); ok {
				addIssue(LintIssue{
					Doc:      doc.name,
					Line:     lineNo,
					Severity: "error",
					Rule:     "raw_latex_math",
					Snippet:  truncateSnippet(mathSnip, 120),
					Message:  "raw LaTeX math syntax in prose; replace with plain text/Unicode or inline code",
				})
			}

			// Rule 9: readability_wall (tables with >=3 <br> in one cell OR prose sentences with >=3 citations)
			if isMarkdownTableRow(trimmed) {
				if !isTableSeparatorRow(trimmed) {
					for _, cell := range splitTableCells(trimmed) {
						if len(reHTMLBreakTag.FindAllString(cell, -1)) >= 3 {
							addIssue(LintIssue{
								Doc:      doc.name,
								Line:     lineNo,
								Severity: "warning",
								Rule:     "readability_wall",
								Snippet:  truncateSnippet(strings.TrimSpace(cell), 120),
								Message:  "table cell contains 3 or more <br> tags; simplify or split into concise rows",
							})
							break
						}
					}
				}
			} else if trimmed != "" && !strings.HasPrefix(trimmed, ">") && !strings.HasPrefix(trimmed, "#") {
				for _, sent := range splitSentences(line) {
					if cits := extractLineCitations(sent, absRepo); len(cits) >= 3 {
						addIssue(LintIssue{
							Doc:      doc.name,
							Line:     lineNo,
							Severity: "warning",
							Rule:     "readability_wall",
							Snippet:  truncateSnippet(strings.TrimSpace(sent), 120),
							Message:  fmt.Sprintf("single sentence contains %d inline file:line citations (>=3); split sentence or move citations to code/table", len(cits)),
						})
					}
				}
			}

			// Rule 10: overbroad_citation_range
			for _, cit := range extractLineCitations(line, absRepo) {
				for _, rg := range cit.ranges {
					if rg.end-rg.start > 150 {
						addIssue(LintIssue{
							Doc:      doc.name,
							Line:     lineNo,
							Severity: "warning",
							Rule:     "overbroad_citation_range",
							Snippet:  cit.raw,
							Message:  fmt.Sprintf("citation range %s:%d-%d spans %d lines (>150); tighten to specific symbol", cit.path, rg.start, rg.end, rg.end-rg.start),
						})
					}
				}
			}
		}

		// Rule 8: missing_code_excerpts
		base := filepath.Base(doc.absPath)
		if isCodeChapterFile(base) && len(doc.lines) > 40 && nonMermaidCodeBlocks == 0 {
			addIssue(LintIssue{
				Doc:      doc.name,
				Line:     1,
				Severity: "warning",
				Rule:     "missing_code_excerpts",
				Snippet:  base,
				Message:  fmt.Sprintf("chapter %s (%d lines) has no non-mermaid fenced code blocks; add grounded source excerpts", base, len(doc.lines)),
			})
		}
	}

	return report, nil
}

func collectSectionBodies(docs []loadedDoc) map[string]string {
	builders := make(map[string]*strings.Builder)
	type activeSec struct {
		level int
		id    string
	}

	for _, doc := range docs {
		var ft fenceTracker
		var stack []activeSec

		for _, rawLine := range doc.lines {
			line := strings.TrimRight(rawLine, "\r")
			inFence, isFenceLine := ft.Step(line)
			if !inFence && !isFenceLine {
				if hm := reATXHeading.FindStringSubmatch(strings.TrimSpace(line)); hm != nil {
					level := len(hm[1])
					for len(stack) > 0 && stack[len(stack)-1].level >= level {
						stack = stack[:len(stack)-1]
					}
					if sm := reNumberedSection.FindStringSubmatch(strings.TrimSpace(hm[2])); sm != nil {
						secID := sm[1]
						if _, ok := builders[secID]; !ok {
							builders[secID] = &strings.Builder{}
						}
						stack = append(stack, activeSec{level: level, id: secID})
					}
				}
			}
			for _, sec := range stack {
				b := builders[sec.id]
				b.WriteString(line)
				b.WriteByte('\n')
			}
		}
	}

	out := make(map[string]string, len(builders))
	for k, b := range builders {
		out[k] = b.String()
	}
	return out
}

func findSectionRefs(prose string) []string {
	var refs []string
	seen := make(map[string]bool)
	for _, m := range reKoreanSectionRef.FindAllStringSubmatch(prose, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			refs = append(refs, m[1])
		}
	}
	for _, m := range reEnglishSectionRef.FindAllStringSubmatch(prose, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			refs = append(refs, m[1])
		}
	}
	return refs
}

type symbolSectionRef struct {
	sectionID string
	symbol    string
}

func findPhantomSymbolCandidates(line string) []symbolSectionRef {
	var out []symbolSectionRef
	for _, m := range reKoreanPhantomRef.FindAllStringSubmatch(line, -1) {
		sym := strings.TrimSpace(m[2])
		if sym != "" {
			out = append(out, symbolSectionRef{sectionID: m[1], symbol: sym})
		}
	}
	for _, m := range reEnglishPhantomRef.FindAllStringSubmatch(line, -1) {
		sym := strings.TrimSpace(m[2])
		if sym != "" {
			out = append(out, symbolSectionRef{sectionID: m[1], symbol: sym})
		}
	}
	return out
}

func sectionContainsSymbol(body, symbol string) bool {
	if strings.Contains(body, symbol) {
		return true
	}
	if strings.HasSuffix(symbol, "()") {
		trimmed := strings.TrimSuffix(symbol, "()")
		if trimmed != "" && strings.Contains(body, trimmed) {
			return true
		}
	}
	return false
}

// findRawLatexMath detects raw LaTeX display math ($$...$$) or inline math ($...$)
// on a prose line (already stripped of inline code) without flagging currency ($100)
// or shell variables ($HOME, $FOO_BAR).
func findRawLatexMath(prose string) (string, bool) {
	if !strings.ContainsRune(prose, '$') {
		return "", false
	}
	trimmed := strings.TrimSpace(prose)
	if trimmed == "$$" {
		return "$$", true
	}

	// Scan unescaped "$$...$$" first.
	for i := 0; i < len(prose)-1; i++ {
		if prose[i] == '\\' {
			i++
			continue
		}
		if prose[i] == '$' && prose[i+1] == '$' {
			// Find closing "$$" on same line.
			for j := i + 2; j < len(prose)-1; j++ {
				if prose[j] == '\\' {
					j++
					continue
				}
				if prose[j] == '$' && prose[j+1] == '$' {
					if strings.TrimSpace(prose[i+2:j]) != "" {
						return prose[i : j+2], true
					}
					i = j + 1
					break
				}
			}
		}
	}

	// Scan unescaped single "$...$" pairs.
	var positions []int
	for i := 0; i < len(prose); i++ {
		if prose[i] == '\\' {
			i++
			continue
		}
		if prose[i] == '$' {
			if i+1 < len(prose) && prose[i+1] == '$' {
				i++ // skip "$$"
				continue
			}
			positions = append(positions, i)
		}
	}

	for k := 0; k+1 < len(positions); k++ {
		start, end := positions[k], positions[k+1]
		expr := prose[start+1 : end]
		if isLikelyLatexExpr(expr) {
			return prose[start : end+1], true
		}
	}
	return "", false
}

func isLikelyLatexExpr(expr string) bool {
	if expr == "" {
		return false
	}
	firstR, _ := utf8.DecodeRuneInString(expr)
	lastR, _ := utf8.DecodeLastRuneInString(expr)
	if unicode.IsSpace(firstR) || unicode.IsSpace(lastR) {
		return false
	}
	if reShellEnvVar.MatchString(expr) {
		return false
	}
	if reLatexCmd.MatchString(expr) {
		return true
	}
	if strings.ContainsAny(expr, "^_") {
		return true
	}
	if reLatexBigO.MatchString(expr) {
		return true
	}
	if reLatexMathExpr.MatchString(expr) {
		return true
	}
	return false
}

func detectMermaidDiagramType(firstLine string) string {
	fields := strings.Fields(firstLine)
	if len(fields) == 0 {
		return "other"
	}
	head := fields[0]
	switch {
	case head == "sequenceDiagram":
		return "sequence"
	case head == "stateDiagram" || head == "stateDiagram-v2":
		return "state"
	default:
		return "other"
	}
}

func hasMermaidQuotedLabel(line string) bool {
	if reMermaidBranchQ.MatchString(line) {
		return true
	}
	colon := strings.IndexByte(line, ':')
	if colon < 0 {
		return false
	}
	after := strings.TrimSpace(line[colon+1:])
	return len(after) >= 2 && after[0] == '"' && after[len(after)-1] == '"' && strings.Count(after, `"`) == 2
}

func findMermaidHTMLGeneric(line string) (string, bool) {
	for _, idx := range reMermaidGeneric.FindAllStringSubmatchIndex(line, -1) {
		start, end := idx[0], idx[1]
		// Skip Mermaid stereotypes like <<interface>> or <<abstract>>.
		if (start > 0 && line[start-1] == '<') || (end < len(line) && line[end] == '>') {
			continue
		}
		inner := strings.TrimSpace(line[idx[2]:idx[3]])
		if strings.EqualFold(inner, "br") {
			continue
		}
		return line[start:end], true
	}
	return "", false
}

func hasMermaidLiteralNewline(line string) bool {
	inQuote := false
	for i := 0; i < len(line); i++ {
		if line[i] == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote && line[i] == '\\' && i+1 < len(line) {
			if line[i+1] == 'n' {
				return true
			}
			i++ // skip escaped char (including \\)
		}
	}
	return false
}

func findLeakedScaffolding(headingText string) string {
	if m := reScaffoldTag.FindString(headingText); m != "" {
		return m
	}
	if m := reScaffoldSlug.FindString(headingText); m != "" {
		return strings.TrimSpace(m)
	}
	return ""
}

func isCodeChapterFile(base string) bool {
	lower := strings.ToLower(base)
	if !strings.HasSuffix(lower, ".md") {
		return false
	}
	return strings.HasPrefix(lower, "03_") || strings.HasPrefix(lower, "04_") || strings.HasPrefix(lower, "05_")
}

func isMarkdownTableRow(trimmed string) bool {
	return strings.HasPrefix(trimmed, "|") && strings.Count(trimmed, "|") >= 2
}

func isTableSeparatorRow(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "|") {
		return false
	}
	for _, r := range trimmed {
		switch r {
		case '|', '-', ':', ' ', '\t':
		default:
			return false
		}
	}
	return strings.Contains(trimmed, "-")
}

func splitTableCells(trimmed string) []string {
	s := strings.TrimPrefix(trimmed, "|")
	s = strings.TrimSuffix(s, "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '|' {
			cur.WriteString(`\|`)
			i++
			continue
		}
		if s[i] == '|' {
			cells = append(cells, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	cells = append(cells, cur.String())
	return cells
}

func splitSentences(line string) []string {
	var out []string
	start := 0
	for i := 0; i < len(line)-1; i++ {
		if (line[i] == '.' || line[i] == '?' || line[i] == '!') && line[i+1] == ' ' {
			out = append(out, line[start:i+1])
			start = i + 2
		}
	}
	if start < len(line) {
		out = append(out, line[start:])
	}
	return out
}

func truncateSnippet(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "..."
}

func WriteLintReport(path string, r GuideLintReport) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
