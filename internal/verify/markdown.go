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

// MarkdownLintIssue records a broken CommonMark emphasis span (opening or closing flanking failure).
type MarkdownLintIssue struct {
	Doc     string `json:"doc"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

// MarkdownFixReport summarizes deterministic CommonMark emphasis normalization.
type MarkdownFixReport struct {
	CheckedDocs          int                 `json:"checked_docs"`
	ModifiedDocs         int                 `json:"modified_docs"`
	FixedSpans           int                 `json:"fixed_spans"`
	RemainingBrokenSpans int                 `json:"remaining_broken_spans"`
	Issues               []MarkdownLintIssue `json:"issues"`
}

type emphasisSpan struct {
	delim    string // "**", "*", or "__"
	openPos  int    // byte index of opening delimiter
	closePos int    // byte index of closing delimiter
}

type delimPair struct {
	open  rune
	close rune
}

var outerDelimiterPairs = []delimPair{
	{'"', '"'},
	{'\'', '\''},
	{'“', '”'},
	{'‘', '’'},
	{'「', '」'},
	{'『', '』'},
	{'《', '》'},
	{'〈', '〉'},
	{'【', '】'},
	{'[', ']'},
	{'（', '）'},
}

type openDelim struct {
	delim string
	pos   int
}

// findEmphasisSpans finds paired "**...**", "*...*", and "__...__" spans on a line
// while properly skipping multi-backtick inline code spans, glob patterns like src/**/*.go,
// list bullets (* item), multiplication (a * b), and snake_case identifiers (foo_bar_baz).
func findEmphasisSpans(line string) []emphasisSpan {
	var stack []openDelim
	var spans []emphasisSpan

	for i := 0; i < len(line); {
		if line[i] == '\\' && i+1 < len(line) {
			i += 2
			continue
		}
		if line[i] == '`' {
			j := i
			for j < len(line) && line[j] == '`' {
				j++
			}
			tickLen := j - i
			if end := findClosingBackticks(line, j, tickLen); end > 0 {
				i = end
			} else {
				i = j
			}
			continue
		}

		if line[i] == '*' {
			j := i
			for j < len(line) && line[j] == '*' {
				j++
			}
			runLen := j - i
			// Never treat '*' adjacent to '/' (globs such as src/**/*.go or *.go after /) as emphasis.
			if (i > 0 && line[i-1] == '/') || (j < len(line) && line[j] == '/') {
				i = j
				continue
			}
			if runLen != 1 && runLen != 2 {
				i = j
				continue
			}
			delim := line[i:j]
			canClose := hasOpenDelim(stack, delim) && i > 0 && !isPrevSpace(line, i)
			if canClose {
				k := lastOpenDelimIndex(stack, delim)
				spans = append(spans, emphasisSpan{delim: delim, openPos: stack[k].pos, closePos: i})
				stack = stack[:k]
				i = j
				continue
			}
			canOpen := j < len(line) && !isNextSpace(line, j)
			if canOpen {
				stack = append(stack, openDelim{delim: delim, pos: i})
			}
			i = j
			continue
		}

		if line[i] == '_' {
			j := i
			for j < len(line) && line[j] == '_' {
				j++
			}
			runLen := j - i
			// Only handle "__" bold spans; ignore single "_" (snake_case) and "___" (rules).
			if runLen != 2 {
				i = j
				continue
			}
			// Ignore intraword ASCII double underscores (e.g., foo__bar__baz).
			if i > 0 && j < len(line) && isASCIIAlnum(line[i-1]) && isASCIIAlnum(line[j]) {
				i = j
				continue
			}
			delim := "__"
			canClose := hasOpenDelim(stack, delim) && i > 0 && !isPrevSpace(line, i)
			if canClose {
				k := lastOpenDelimIndex(stack, delim)
				spans = append(spans, emphasisSpan{delim: delim, openPos: stack[k].pos, closePos: i})
				stack = stack[:k]
				i = j
				continue
			}
			canOpen := j < len(line) && !isNextSpace(line, j)
			if canOpen {
				stack = append(stack, openDelim{delim: delim, pos: i})
			}
			i = j
			continue
		}

		i++
	}

	sort.Slice(spans, func(a, b int) bool {
		if spans[a].openPos != spans[b].openPos {
			return spans[a].openPos < spans[b].openPos
		}
		return spans[a].closePos > spans[b].closePos
	})
	return spans
}

func hasOpenDelim(stack []openDelim, delim string) bool {
	return lastOpenDelimIndex(stack, delim) >= 0
}

func lastOpenDelimIndex(stack []openDelim, delim string) int {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i].delim == delim {
			return i
		}
	}
	return -1
}

func isPrevSpace(s string, pos int) bool {
	if pos <= 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:pos])
	return unicode.IsSpace(r)
}

func isNextSpace(s string, pos int) bool {
	if pos >= len(s) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[pos:])
	return unicode.IsSpace(r)
}

func isASCIIAlnum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// isBrokenOpeningBold checks CommonMark left-flanking failure for an opening delimiter:
// preceded immediately by a word/Hangul char AND followed immediately inside by punctuation
// (or for "__", preceded immediately by any word/Hangul char). Single "*" is skipped here
// to avoid false positives on math expressions like x*(a + b) + y*(c + d).
func isBrokenOpeningBold(line string, sp emphasisSpan) bool {
	if sp.delim == "*" {
		return false
	}
	inner := line[sp.openPos+len(sp.delim) : sp.closePos]
	if inner == "" || sp.openPos == 0 {
		return false
	}
	prevChar, _ := utf8.DecodeLastRuneInString(line[:sp.openPos])
	if unicode.IsSpace(prevChar) || isCommonMarkPunct(prevChar) {
		return false
	}
	if sp.delim == "__" {
		return true
	}
	firstInner, _ := utf8.DecodeRuneInString(inner)
	return isCommonMarkPunct(firstInner)
}

// isBrokenClosingBold checks CommonMark right-flanking failure for a closing delimiter:
// preceded by punctuation/symbol AND immediately followed by a non-space, non-punctuation char
// (or for "__", followed immediately by any non-space, non-punctuation char).
func isBrokenClosingBold(line string, sp emphasisSpan) bool {
	inner := line[sp.openPos+len(sp.delim) : sp.closePos]
	if inner == "" {
		return false
	}
	afterIdx := sp.closePos + len(sp.delim)
	if afterIdx >= len(line) {
		return false
	}
	nextChar, _ := utf8.DecodeRuneInString(line[afterIdx:])
	if unicode.IsSpace(nextChar) || isCommonMarkPunct(nextChar) {
		return false
	}
	if sp.delim == "__" {
		return true
	}
	if sp.delim == "*" && sp.openPos > 0 && isASCIIAlnum(line[sp.openPos-1]) {
		firstInner, _ := utf8.DecodeRuneInString(inner)
		if isCommonMarkPunct(firstInner) {
			return false
		}
	}
	lastInner, _ := utf8.DecodeLastRuneInString(inner)
	return isCommonMarkPunct(lastInner)
}

func isCommonMarkPunct(r rune) bool {
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

// rewriteBrokenSpan turns one broken emphasis span into valid CommonMark without altering
// meaning or losing emphasis.
func rewriteBrokenSpan(delim, inner string, openBroken, closeBroken bool) string {
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		return delim + inner + delim
	}

	// Case 1: entire inner is a single inline code span (`foo` or ``a ` b``) -> drop redundant emphasis.
	if isSingleInlineCodeSpan(trimmed) {
		return trimmed
	}

	// Case 2: entire inner is wrapped in paired quotes or brackets -> move outer delimiters outside.
	if openR, closeR, body, ok := unwrapOuterPair(trimmed); ok {
		return string(openR) + delim + body + delim + string(closeR)
	}

	// Opening-only flanking failure (e.g. 한글**(영문)**): insert a single space before opening delim.
	if openBroken && !closeBroken {
		return " " + delim + inner + delim
	}

	maybeFixOpen := func(res string) string {
		if !openBroken {
			return res
		}
		if strings.HasPrefix(res, delim) {
			rest := res[len(delim):]
			firstR, _ := utf8.DecodeRuneInString(rest)
			if delim == "__" || isCommonMarkPunct(firstR) {
				return " " + res
			}
		}
		return res
	}

	// Case 3: iteratively peel trailing balanced parentheticals ((...) and （...）).
	if prefix, tail, peeled := peelTrailingParens(trimmed); peeled && prefix != "" {
		if isSingleInlineCodeSpan(prefix) {
			return prefix + " " + tail
		}
		lastPre, _ := utf8.DecodeLastRuneInString(prefix)
		if !isCommonMarkPunct(lastPre) {
			return maybeFixOpen(delim + prefix + delim + tail)
		}
		if openR, closeR, body, ok := unwrapOuterPair(prefix); ok {
			return string(openR) + delim + body + delim + string(closeR) + tail
		}
	}

	// Case 4: trailing inline code span `prefix `code`` -> `**prefix** `code``.
	if prefix, code, ok := peelTrailingInlineCodeSpan(trimmed); ok && prefix != "" {
		lastPre, _ := utf8.DecodeLastRuneInString(prefix)
		if !isCommonMarkPunct(lastPre) {
			return maybeFixOpen(delim + prefix + delim + " " + code)
		}
	}

	// Case 4.5: "__word__particle" (underscore bold cannot close before a word/Hangul char)
	// -> convert to "**word**" so particle attaches cleanly without extra whitespace.
	if delim == "__" {
		lastInner, _ := utf8.DecodeLastRuneInString(trimmed)
		firstInner, _ := utf8.DecodeRuneInString(trimmed)
		if !isCommonMarkPunct(lastInner) {
			if openBroken && isCommonMarkPunct(firstInner) {
				return " **" + trimmed + "**"
			}
			return "**" + trimmed + "**"
		}
	}

	// Case 5 (catch-all): insert a single space after closing delimiter so right-flanking succeeds.
	return maybeFixOpen(delim + inner + delim + " ")
}

func isSingleInlineCodeSpan(s string) bool {
	if len(s) < 2 || s[0] != '`' {
		return false
	}
	n := 0
	for n < len(s) && s[n] == '`' {
		n++
	}
	if n >= len(s) {
		return false
	}
	return findClosingBackticks(s, n, n) == len(s)
}

func peelTrailingInlineCodeSpan(s string) (prefix, code string, ok bool) {
	if !strings.HasSuffix(s, "`") {
		return "", "", false
	}
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] == '`' {
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			tickLen := j - i
			if end := findClosingBackticks(s, j, tickLen); end > 0 {
				if end == len(s) && i > 0 {
					pre := strings.TrimRightFunc(s[:i], unicode.IsSpace)
					return pre, s[i:end], true
				}
				i = end
				continue
			}
			i = j
			continue
		}
		i++
	}
	return "", "", false
}

func unwrapOuterPair(s string) (openR, closeR rune, body string, ok bool) {
	firstR, firstSz := utf8.DecodeRuneInString(s)
	lastR, lastSz := utf8.DecodeLastRuneInString(s)
	if firstSz+lastSz >= len(s) {
		return 0, 0, "", false
	}
	for _, p := range outerDelimiterPairs {
		if firstR != p.open || lastR != p.close {
			continue
		}
		if p.open == p.close {
			if strings.Count(s, string(p.open)) != 2 {
				continue
			}
		} else {
			// Verify the opening delimiter at index 0 matches the closing delimiter at the end.
			depth := 0
			balanced := true
			for idx, r := range s {
				if r == p.open {
					depth++
				} else if r == p.close {
					depth--
					if depth == 0 && idx+utf8.RuneLen(r) < len(s) {
						balanced = false
						break
					}
				}
			}
			if !balanced || depth != 0 {
				continue
			}
		}
		inner := strings.TrimSpace(s[firstSz : len(s)-lastSz])
		if inner == "" {
			return 0, 0, "", false
		}
		return p.open, p.close, inner, true
	}
	return 0, 0, "", false
}

func peelTrailingParens(s string) (prefix, tail string, peeled bool) {
	cur := s
	var prevWS string
	for {
		lastR, _ := utf8.DecodeLastRuneInString(cur)
		var openR, closeR rune
		switch lastR {
		case ')':
			openR, closeR = '(', ')'
		case '）':
			openR, closeR = '（', '）'
		default:
			return cur, tail, peeled
		}

		openIdx := findMatchingOpenRune(cur, openR, closeR)
		if openIdx <= 0 {
			return cur, tail, peeled
		}
		// Do not break markdown links like **[text](url)**가.
		if openR == '(' && cur[openIdx-1] == ']' {
			return cur, tail, peeled
		}

		paren := cur[openIdx:]
		beforeParen := cur[:openIdx]
		nextCur := strings.TrimRightFunc(beforeParen, unicode.IsSpace)
		if nextCur == "" {
			return cur, tail, peeled
		}
		ws := beforeParen[len(nextCur):]

		if !peeled {
			tail = paren
		} else {
			tail = paren + prevWS + tail
		}
		prevWS = ws
		cur = nextCur
		peeled = true
	}
}

func findMatchingOpenRune(s string, openR, closeR rune) int {
	depth := 0
	for i := len(s); i > 0; {
		r, sz := utf8.DecodeLastRuneInString(s[:i])
		i -= sz
		switch r {
		case closeR:
			depth++
		case openR:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// FixMarkdownLine normalizes all broken CommonMark emphasis spans on a single non-fenced markdown line.
func FixMarkdownLine(line string) (string, int) {
	spans := findEmphasisSpans(line)
	if len(spans) == 0 {
		return line, 0
	}

	var b strings.Builder
	b.Grow(len(line) + 16)
	cursor := 0
	fixes := 0

	for _, sp := range spans {
		if sp.openPos < cursor {
			continue
		}
		openBroken := isBrokenOpeningBold(line, sp)
		closeBroken := isBrokenClosingBold(line, sp)
		if !openBroken && !closeBroken {
			continue
		}
		b.WriteString(line[cursor:sp.openPos])
		inner := line[sp.openPos+len(sp.delim) : sp.closePos]
		b.WriteString(rewriteBrokenSpan(sp.delim, inner, openBroken, closeBroken))
		cursor = sp.closePos + len(sp.delim)
		fixes++
	}
	if fixes == 0 {
		return line, 0
	}
	b.WriteString(line[cursor:])
	return b.String(), fixes
}

// DetectBrokenBoldSpans returns snippets of any broken CommonMark emphasis spans on a line.
func DetectBrokenBoldSpans(line string) []string {
	var out []string
	for _, sp := range findEmphasisSpans(line) {
		openBroken := isBrokenOpeningBold(line, sp)
		closeBroken := isBrokenClosingBold(line, sp)
		if !openBroken && !closeBroken {
			continue
		}
		start := sp.openPos
		if openBroken && start > 0 {
			_, sz := utf8.DecodeLastRuneInString(line[:start])
			start -= sz
		}
		end := sp.closePos + len(sp.delim)
		if closeBroken && end < len(line) {
			if _, sz := utf8.DecodeRuneInString(line[end:]); sz > 0 {
				end += sz
			}
		}
		out = append(out, line[start:end])
	}
	return out
}

// FixMarkdown normalizes (or checks, if checkOnly=true) broken CommonMark emphasis spans
// across a single markdown file or directory of markdown files.
func FixMarkdown(targetPath string, checkOnly bool) (MarkdownFixReport, error) {
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return MarkdownFixReport{}, fmt.Errorf("resolve target: %w", err)
	}
	docs, err := collectMarkdownDocs(absTarget)
	if err != nil {
		return MarkdownFixReport{}, fmt.Errorf("collect docs: %w", err)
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
		var ft fenceTracker
		docModified := false

		for i, line := range lines {
			inFence, isFenceLine := ft.Step(line)
			if inFence || isFenceLine {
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
