package book

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

//go:embed template.html
var bookTemplateHTML string

// RenderOptions configures interactive BOOK.html generation.
type RenderOptions struct {
	RepoPath    string
	GuideDir    string // Directory containing chapters/*.md (or GUIDE.md)
	OutputPath  string // Default: <GuideDir>/BOOK.html
	MetaPath    string // Optional meta.json
	ProfilePath string // Optional reader_profile.json
}

// RenderSummary is printed to stdout after building BOOK.html.
type RenderSummary struct {
	OutputPath    string `json:"output_path"`
	ChaptersCount int    `json:"chapters_count"`
	CitationPills int    `json:"citation_pills"`
	EmbeddedFiles int    `json:"embedded_files"`
	SizeBytes     int64  `json:"size_bytes"`
}

type embeddedFile struct {
	Path  string   `json:"path"`
	Lang  string   `json:"lang"`
	Lines []string `json:"lines"`
}

type bookMeta struct {
	RepoSlug    string `json:"repo_slug"`
	RepoPath    string `json:"repo_path"`
	CommitShort string `json:"commit_short"`
	Branch      string `json:"branch"`
}

type bookProfileTopic struct {
	Name            string `json:"name"`
	CalibratedLevel string `json:"calibrated_level"`
}

type bookProfile struct {
	ProfileID    string                      `json:"profile_id"`
	ReadingGoal  string                      `json:"reading_goal"`
	ZeroBaseSkip bool                        `json:"zero_base_skip"`
	Language     string                      `json:"language"`
	Topics       map[string]bookProfileTopic `json:"topics,omitempty"`
}

type bookStats struct {
	Chapters      int `json:"chapters"`
	Citations     int `json:"citations"`
	EmbeddedFiles int `json:"embedded_files"`
	ReadMinutes   int `json:"read_minutes"`
}

type lineRange struct {
	Start int
	End   int
}

var (
	// Matches rendered inline <code>path:12(-34)</code>, <code>path#L12(-L34)</code>, and
	// multi-range references like <code>internal/store/models.go:9-32,110-132</code>.
	// Supports bracketed/route paths ([id], (group), +page.svelte) and extensionless files (Dockerfile, Makefile, Justfile).
	reCodeCite = regexp.MustCompile(
		`<code>((?:[A-Za-z0-9_.+\[\]()@-]+/)+[A-Za-z0-9_.+\[\]()@-]+|[A-Za-z0-9_.+\[\]()@-]+\.[A-Za-z0-9_+-]+|Dockerfile|Makefile|Justfile|Containerfile|Procfile|Gemfile|Rakefile|Vagrantfile|Jenkinsfile|Earthfile|Tiltfile|Brewfile|BUILD|WORKSPACE)(?::|#L)(\d+(?:-(?:L)?\d+)?(?:,\s*(?:L)?\d+(?:-(?:L)?\d+)?)*)</code>`,
	)
	reHeading        = regexp.MustCompile(`<(h[1-3])\s+id="([^"]+)">(.*?)</h[1-3]>`)
	reStripTag       = regexp.MustCompile(`<[^>]+>`)
	reCalloutMarker  = regexp.MustCompile(`(?i)^\s*<p>\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\](?:[ \t]*(</p>)|[ \t]*<br\s*/?>\s*|[ \t]*\r?\n|[ \t]+)`)
	reEvidenceMarker = regexp.MustCompile(`(?i)^\s*<p>\s*<strong>(?:코드\s*근거|Code\s+Evidence)\s*:?\s*</strong>`)
)

type tocEntry struct {
	Level int    `json:"level"`
	ID    string `json:"id"`
	Text  string `json:"text"`
}

// RenderBook compiles markdown chapters + real cited repository source files into a
// standalone interactive 3-pane BOOK.html file.
func RenderBook(opts RenderOptions) (RenderSummary, error) {
	absRepo, err := filepath.Abs(opts.RepoPath)
	if err != nil {
		return RenderSummary{}, fmt.Errorf("resolve repo path: %w", err)
	}
	absGuide, err := filepath.Abs(opts.GuideDir)
	if err != nil {
		return RenderSummary{}, fmt.Errorf("resolve guide dir: %w", err)
	}

	outPath := opts.OutputPath
	if outPath == "" {
		outPath = filepath.Join(absGuide, "BOOK.html")
	}

	// Discover chapter files (prefer chapters/*.md, fallback to GUIDE.md).
	chaptersDir := filepath.Join(absGuide, "chapters")
	var chapterFiles []string
	if entries, err := os.ReadDir(chaptersDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				chapterFiles = append(chapterFiles, filepath.Join(chaptersDir, e.Name()))
			}
		}
		sort.Strings(chapterFiles)
	}
	if len(chapterFiles) == 0 {
		guideMD := filepath.Join(absGuide, "GUIDE.md")
		if _, err := os.Stat(guideMD); err != nil {
			return RenderSummary{}, fmt.Errorf("no chapters/*.md or GUIDE.md found in %s", absGuide)
		}
		chapterFiles = []string{guideMD}
	}

	// Auto-discover meta.json and reader_profile.json from standard RepoAnatomy layout if omitted.
	meta := loadBookMeta(opts.MetaPath, absGuide, absRepo)
	prof := loadBookProfile(opts.ProfilePath, absGuide)
	htmlLang := strings.TrimSpace(prof.Language)
	if htmlLang == "" {
		htmlLang = "ko"
	}
	prof.Language = htmlLang

	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Typographer,
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			gmhtml.WithUnsafe(),
		),
	)

	// Cache repo file reads so each cited file is read at most once.
	fileCache := make(map[string]*embeddedFile) // nil value = missing/unreadable
	loadRepoFile := func(rel string) *embeddedFile {
		rel = filepath.ToSlash(strings.TrimPrefix(rel, "./"))
		if f, exists := fileCache[rel]; exists {
			return f
		}
		full := filepath.Clean(filepath.Join(absRepo, filepath.FromSlash(rel)))
		if !strings.HasPrefix(full, absRepo+string(filepath.Separator)) && full != absRepo {
			fileCache[rel] = nil
			return nil
		}
		st, err := os.Stat(full)
		if err != nil || st.IsDir() || st.Size() > 512*1024 {
			fileCache[rel] = nil
			return nil
		}
		data, err := os.ReadFile(full)
		if err != nil {
			fileCache[rel] = nil
			return nil
		}
		if bytes.IndexByte(data[:min(len(data), 4096)], 0) >= 0 {
			fileCache[rel] = nil
			return nil
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		ef := &embeddedFile{
			Path:  rel,
			Lang:  extLang(rel),
			Lines: lines,
		}
		fileCache[rel] = ef
		return ef
	}

	var chaptersHTML strings.Builder
	var toc []tocEntry
	totalPills := 0
	totalReadMin := 0

	for idx, cf := range chapterFiles {
		raw, err := os.ReadFile(cf)
		if err != nil {
			return RenderSummary{}, fmt.Errorf("read %s: %w", cf, err)
		}
		var buf bytes.Buffer
		if err := md.Convert(raw, &buf); err != nil {
			return RenderSummary{}, fmt.Errorf("render markdown %s: %w", cf, err)
		}

		// Prefix heading IDs with chapter index so duplicate headings across chapters never collide.
		prefix := fmt.Sprintf("ch%d-", idx+1)
		chapterTitle := ""
		rendered := reHeading.ReplaceAllStringFunc(buf.String(), func(m string) string {
			sub := reHeading.FindStringSubmatch(m)
			tag, id, inner := sub[1], prefix+sub[2], sub[3]
			level := int(tag[1] - '0')
			plain := strings.TrimSpace(html.UnescapeString(reStripTag.ReplaceAllString(inner, "")))
			if chapterTitle == "" && (level == 1 || level == 2) {
				chapterTitle = plain
			}
			toc = append(toc, tocEntry{Level: level, ID: id, Text: plain})
			return fmt.Sprintf(`<%s id="%s">%s</%s>`, tag, id, inner, tag)
		})
		if chapterTitle == "" {
			base := strings.TrimSuffix(filepath.Base(cf), filepath.Ext(cf))
			chapterTitle = fmt.Sprintf("Chapter %d — %s", idx+1, base)
		}

		// Upgrade every verified <code>path:line(-end)(,line(-end))*</code> span into an interactive cite pill.
		rendered = reCodeCite.ReplaceAllStringFunc(rendered, func(m string) string {
			sub := reCodeCite.FindStringSubmatch(m)
			relPath := filepath.ToSlash(strings.TrimPrefix(sub[1], "./"))
			ef := loadRepoFile(relPath)
			if ef == nil || len(ef.Lines) == 0 {
				return m
			}
			ranges := parseLineRanges(sub[2], len(ef.Lines))
			if len(ranges) == 0 {
				return m
			}
			totalPills++
			first := ranges[0]
			dataRanges := formatRangesCompact(ranges)
			labelRanges := formatRangesDisplay(ranges)
			label := compactCiteLabel(relPath, labelRanges)
			fullRef := fmt.Sprintf("%s:%s", relPath, labelRanges)
			return fmt.Sprintf(
				`<button type="button" class="cite-pill" data-file="%s" data-start="%d" data-end="%d" data-ranges="%s" title="%s">%s</button>`,
				html.EscapeString(relPath),
				first.Start,
				first.End,
				html.EscapeString(dataRanges),
				html.EscapeString(fullRef),
				html.EscapeString(label),
			)
		})

		// Transform GitHub-style callouts and code-evidence footer strips.
		rendered = transformBlockquotes(rendered)

		readMin := estimateReadMinutes(string(raw))
		totalReadMin += readMin

		chaptersHTML.WriteString(fmt.Sprintf(
			`<article class="chapter" data-chapter="%d" data-chapter-title="%s" data-read-min="%d" id="chapter-%d">`+"\n",
			idx+1,
			html.EscapeString(chapterTitle),
			readMin,
			idx+1,
		))
		chaptersHTML.WriteString(rendered)
		chaptersHTML.WriteString("\n</article>\n")
	}

	// Collect non-nil embedded files sorted by path.
	embeddedMap := make(map[string]embeddedFile)
	for rel, ef := range fileCache {
		if ef != nil {
			embeddedMap[rel] = *ef
		}
	}

	filesJSON, err := json.Marshal(embeddedMap)
	if err != nil {
		return RenderSummary{}, fmt.Errorf("marshal embedded files: %w", err)
	}
	tocJSON, err := json.Marshal(toc)
	if err != nil {
		return RenderSummary{}, fmt.Errorf("marshal toc: %w", err)
	}
	metaJSON, err := json.Marshal(struct {
		Meta    bookMeta    `json:"meta"`
		Profile bookProfile `json:"profile"`
		Stats   bookStats   `json:"stats"`
	}{
		Meta:    meta,
		Profile: prof,
		Stats: bookStats{
			Chapters:      len(chapterFiles),
			Citations:     totalPills,
			EmbeddedFiles: len(embeddedMap),
			ReadMinutes:   totalReadMin,
		},
	})
	if err != nil {
		return RenderSummary{}, fmt.Errorf("marshal meta: %w", err)
	}

	title := fmt.Sprintf("RepoAnatomy — %s", meta.RepoSlug)
	outHTML := bookTemplateHTML
	outHTML = strings.ReplaceAll(outHTML, "__HTML_LANG__", html.EscapeString(htmlLang))
	outHTML = strings.ReplaceAll(outHTML, "__BOOK_TITLE__", html.EscapeString(title))
	outHTML = strings.ReplaceAll(outHTML, "__REPO_SLUG__", html.EscapeString(meta.RepoSlug))
	outHTML = strings.ReplaceAll(outHTML, "__COMMIT_SHORT__", html.EscapeString(meta.CommitShort))
	outHTML = strings.ReplaceAll(outHTML, "__PROFILE_ID__", html.EscapeString(prof.ProfileID))
	outHTML = strings.ReplaceAll(outHTML, "__CHAPTERS_HTML__", chaptersHTML.String())
	outHTML = strings.ReplaceAll(outHTML, "__TOC_JSON__", escapeScriptJSON(tocJSON))
	outHTML = strings.ReplaceAll(outHTML, "__META_JSON__", escapeScriptJSON(metaJSON))
	outHTML = strings.ReplaceAll(outHTML, "__FILES_JSON__", escapeScriptJSON(filesJSON))

	if err := os.WriteFile(outPath, []byte(outHTML), 0o644); err != nil {
		return RenderSummary{}, fmt.Errorf("write %s: %w", outPath, err)
	}
	st, _ := os.Stat(outPath)
	var size int64
	if st != nil {
		size = st.Size()
	}

	return RenderSummary{
		OutputPath:    outPath,
		ChaptersCount: len(chapterFiles),
		CitationPills: totalPills,
		EmbeddedFiles: len(embeddedMap),
		SizeBytes:     size,
	}, nil
}

func parseLineRanges(spec string, maxLines int) []lineRange {
	parts := strings.Split(spec, ",")
	var out []lineRange
	for _, rawPart := range parts {
		p := strings.TrimSpace(rawPart)
		p = strings.TrimPrefix(p, "L")
		if p == "" {
			continue
		}
		var start, end int
		if dash := strings.IndexByte(p, '-'); dash >= 0 {
			sStr := strings.TrimSpace(p[:dash])
			eStr := strings.TrimPrefix(strings.TrimSpace(p[dash+1:]), "L")
			s, err1 := strconv.Atoi(sStr)
			e, err2 := strconv.Atoi(eStr)
			if err1 != nil || err2 != nil || s < 1 || e < s {
				continue
			}
			start, end = s, e
		} else {
			s, err := strconv.Atoi(p)
			if err != nil || s < 1 {
				continue
			}
			start, end = s, s
		}
		if start > maxLines {
			continue
		}
		if end > maxLines {
			end = maxLines
		}
		out = append(out, lineRange{Start: start, End: end})
	}
	return out
}

func formatRangesCompact(ranges []lineRange) string {
	parts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		if r.End > r.Start {
			parts = append(parts, fmt.Sprintf("%d-%d", r.Start, r.End))
		} else {
			parts = append(parts, fmt.Sprintf("%d", r.Start))
		}
	}
	return strings.Join(parts, ",")
}

func formatRangesDisplay(ranges []lineRange) string {
	parts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		if r.End > r.Start {
			parts = append(parts, fmt.Sprintf("%d-%d", r.Start, r.End))
		} else {
			parts = append(parts, fmt.Sprintf("%d", r.Start))
		}
	}
	return strings.Join(parts, ", ")
}

func compactCiteLabel(rel, rangeText string) string {
	parts := strings.Split(rel, "/")
	shortPath := rel
	if len(parts) > 2 {
		shortPath = parts[len(parts)-2] + "/" + parts[len(parts)-1]
	}
	return fmt.Sprintf("%s:%s", shortPath, rangeText)
}

func calloutMeta(kind string) (iconSVG, label string) {
	const attrs = `width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`
	switch kind {
	case "note":
		return `<svg ` + attrs + `><circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/></svg>`, "Note"
	case "tip":
		return `<svg ` + attrs + `><path d="M15 14c.2-1 .7-1.7 1.5-2.5 1-.9 1.5-2.2 1.5-3.5A6 6 0 0 0 6 8c0 1 .2 2.2 1.5 3.5.7.7 1.3 1.5 1.5 2.5"/><path d="M9 18h6"/><path d="M10 22h4"/></svg>`, "Tip"
	case "important":
		return `<svg ` + attrs + `><path d="M12 2L2 7l10 5 10-5-10-5z"/><path d="M2 17l10 5 10-5"/><path d="M2 12l10 5 10-5"/></svg>`, "Important"
	case "warning":
		return `<svg ` + attrs + `><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>`, "Warning"
	case "caution":
		return `<svg ` + attrs + `><polygon points="7.86 2 16.14 2 22 7.86 22 16.14 16.14 22 7.86 22 2 16.14 2 7.86 7.86 2"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>`, "Caution"
	default:
		return `<svg ` + attrs + `><circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/></svg>`, strings.ToUpper(kind)
	}
}

func transformBlockquotes(src string) string {
	const openTag = "<blockquote>"
	const closeTag = "</blockquote>"
	var out strings.Builder
	pos := 0
	for {
		idx := strings.Index(src[pos:], openTag)
		if idx < 0 {
			out.WriteString(src[pos:])
			break
		}
		start := pos + idx
		out.WriteString(src[pos:start])

		// Find matching </blockquote> accounting for nested blockquotes.
		depth := 1
		scan := start + len(openTag)
		end := -1
		for scan < len(src) {
			nextOpen := strings.Index(src[scan:], openTag)
			nextClose := strings.Index(src[scan:], closeTag)
			if nextClose < 0 {
				break
			}
			if nextOpen >= 0 && nextOpen < nextClose {
				depth++
				scan += nextOpen + len(openTag)
			} else {
				depth--
				if depth == 0 {
					end = scan + nextClose
					break
				}
				scan += nextClose + len(closeTag)
			}
		}
		if end < 0 {
			out.WriteString(src[start:])
			break
		}

		inner := src[start+len(openTag) : end]
		if m := reCalloutMarker.FindStringSubmatchIndex(inner); m != nil {
			kind := strings.ToLower(inner[m[2]:m[3]])
			var body string
			if m[4] >= 0 {
				// Matched closing </p>, drop the empty marker paragraph entirely.
				body = strings.TrimSpace(inner[m[1]:])
			} else {
				body = "<p>" + inner[m[1]:]
			}
			body = transformBlockquotes(body)
			icon, label := calloutMeta(kind)
			out.WriteString(fmt.Sprintf(
				`<div class="callout callout-%s"><div class="callout-title"><span class="callout-icon" aria-hidden="true">%s</span><span class="callout-label">%s</span></div><div class="callout-body">%s</div></div>`,
				kind,
				icon,
				label,
				body,
			))
		} else if reEvidenceMarker.MatchString(inner) {
			out.WriteString(`<blockquote class="evidence-strip">`)
			out.WriteString(inner)
			out.WriteString(closeTag)
		} else {
			out.WriteString(openTag)
			out.WriteString(transformBlockquotes(inner))
			out.WriteString(closeTag)
		}
		pos = end + len(closeTag)
	}
	return out.String()
}

func estimateReadMinutes(markdown string) int {
	cjk := 0
	latinWords := 0
	inWord := false
	for _, r := range markdown {
		if unicode.Is(unicode.Hangul, r) || unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) {
			cjk++
			inWord = false
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if !inWord {
				latinWords++
				inWord = true
			}
		} else {
			inWord = false
		}
	}
	mins := float64(cjk)/500.0 + float64(latinWords)/220.0
	if mins < 1 {
		return 1
	}
	return int(math.Ceil(mins))
}

func escapeScriptJSON(b []byte) string {
	return strings.ReplaceAll(string(b), "</", `<\/`)
}

func loadBookMeta(explicit, absGuide, absRepo string) bookMeta {
	candidates := []string{
		explicit,
		filepath.Join(absGuide, "..", "..", "..", "meta.json"),
		filepath.Join(absGuide, "..", "meta.json"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if data, err := os.ReadFile(p); err == nil {
			var m bookMeta
			if json.Unmarshal(data, &m) == nil && m.RepoSlug != "" {
				return m
			}
		}
	}
	return bookMeta{
		RepoSlug:    filepath.Base(absRepo),
		RepoPath:    absRepo,
		CommitShort: "local",
	}
}

func loadBookProfile(explicit, absGuide string) bookProfile {
	candidates := []string{
		explicit,
		filepath.Join(absGuide, "..", "reader_profile.json"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if data, err := os.ReadFile(p); err == nil {
			var pr bookProfile
			if json.Unmarshal(data, &pr) == nil && (pr.ProfileID != "" || pr.Language != "" || pr.ReadingGoal != "" || len(pr.Topics) > 0) {
				if pr.ProfileID == "" {
					pr.ProfileID = "default"
				}
				if pr.Language == "" {
					pr.Language = "ko"
				}
				return pr
			}
		}
	}
	return bookProfile{ProfileID: "default", Language: "ko"}
}

func extLang(rel string) string {
	base := strings.ToLower(filepath.Base(rel))
	switch base {
	case "dockerfile", "containerfile":
		return "dockerfile"
	case "makefile", "justfile":
		return "makefile"
	case "gemfile", "rakefile", "vagrantfile", "brewfile":
		return "ruby"
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".go":
		return "go"
	case ".py", ".pyi":
		return "python"
	case ".ts", ".mts", ".cts", ".tsx":
		return "typescript"
	case ".js", ".mjs", ".cjs", ".jsx":
		return "javascript"
	case ".rs":
		return "rust"
	case ".cs":
		return "csharp"
	case ".java":
		return "java"
	case ".kt", ".kts":
		return "kotlin"
	case ".swift":
		return "swift"
	case ".c", ".h":
		return "c"
	case ".cc", ".cpp", ".cxx", ".hpp":
		return "cpp"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".lua":
		return "lua"
	case ".svelte", ".html", ".htm", ".xml", ".vue":
		return "html"
	case ".css", ".scss", ".less":
		return "css"
	case ".yml", ".yaml":
		return "yaml"
	case ".json":
		return "json"
	case ".toml":
		return "toml"
	case ".sql":
		return "sql"
	case ".sh", ".bash", ".zsh":
		return "bash"
	case ".md", ".markdown":
		return "markdown"
	default:
		return "text"
	}
}
