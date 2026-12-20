package verify

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// fenceTracker tracks CommonMark fenced code blocks across lines, supporting
// 3+ backticks or 3+ tildes (even inside blockquotes) and requiring closing
// fences to use the same fence character, at least the same length, and no info string.
type fenceTracker struct {
	inFence   bool
	fenceChar byte
	fenceLen  int
	info      string
}

// Step processes a single line and reports whether the line is inside a fenced
// code block (including opening/closing fence lines) and whether the line itself
// is an opening or closing fence delimiter.
func (f *fenceTracker) Step(line string) (inFence bool, isFenceLine bool) {
	s := stripBlockquotePrefix(strings.TrimRight(line, "\r"))
	if !f.inFence {
		if ch, n, info, ok := parseOpeningFence(s); ok {
			f.inFence = true
			f.fenceChar = ch
			f.fenceLen = n
			f.info = info
			return true, true
		}
		return false, false
	}

	if isClosingFence(s, f.fenceChar, f.fenceLen) {
		f.inFence = false
		f.fenceChar = 0
		f.fenceLen = 0
		f.info = ""
		return false, true
	}
	return true, false
}

func (f *fenceTracker) InFence() bool {
	return f.inFence
}

func (f *fenceTracker) Info() string {
	return f.info
}

// Lang returns the lowercased first word of the current fence's info string.
func (f *fenceTracker) Lang() string {
	fields := strings.Fields(f.info)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

func stripBlockquotePrefix(line string) string {
	s := line
	for {
		s = strings.TrimLeft(s, " \t")
		if strings.HasPrefix(s, ">") {
			s = s[1:]
			continue
		}
		break
	}
	return s
}

func parseOpeningFence(s string) (ch byte, n int, info string, ok bool) {
	if len(s) < 3 {
		return 0, 0, "", false
	}
	ch = s[0]
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	n = 0
	for n < len(s) && s[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	info = strings.TrimSpace(s[n:])
	// CommonMark §4.5: backtick code fence info strings cannot contain backticks.
	if ch == '`' && strings.ContainsRune(info, '`') {
		return 0, 0, "", false
	}
	return ch, n, info, true
}

func isClosingFence(s string, fenceChar byte, minLen int) bool {
	if len(s) < minLen || s[0] != fenceChar {
		return false
	}
	n := 0
	for n < len(s) && s[n] == fenceChar {
		n++
	}
	if n < minLen {
		return false
	}
	return strings.TrimSpace(s[n:]) == ""
}

// findClosingBackticks finds the matching closing run of exact length tickLen
// starting from pos (after an opening run of backticks). Returns the byte index
// right after the closing run, or -1 if unmatched on this line.
func findClosingBackticks(s string, pos int, tickLen int) int {
	for i := pos; i < len(s); {
		if s[i] == '`' {
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			if j-i == tickLen {
				return j
			}
			i = j
			continue
		}
		i++
	}
	return -1
}

// stripInlineCode replaces all CommonMark inline code spans (single or multi-backtick)
// on a single line with spaces so prose linters do not inspect code spans.
func stripInlineCode(line string) string {
	if !strings.ContainsRune(line, '`') {
		return line
	}
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); {
		if line[i] == '\\' && i+1 < len(line) {
			b.WriteByte(line[i])
			b.WriteByte(line[i+1])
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
				for k := i; k < end; k++ {
					b.WriteByte(' ')
				}
				i = end
				continue
			}
			b.WriteString(line[i:j])
			i = j
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

func collectMarkdownDocs(absTarget string) ([]string, error) {
	st, err := os.Stat(absTarget)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return []string{absTarget}, nil
	}
	var docs []string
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
		return nil, err
	}
	sort.Strings(docs)
	return docs, nil
}
