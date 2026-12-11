package book

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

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

type bookProfile struct {
	ProfileID    string `json:"profile_id"`
	ReadingGoal  string `json:"reading_goal"`
	ZeroBaseSkip bool   `json:"zero_base_skip"`
	Language     string `json:"language"`
}

var (
	// Matches rendered inline <code>path/to/file.ext:12(-34)</code> or <code>path/to/file.ext#L12(-L34)</code>
	// as well as multi-range references inside one code span like `internal/store/models.go:9-32,110-132`.
	reCodeCite = regexp.MustCompile(`<code>((?:[A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+\.[A-Za-z0-9_+-]+)(?::|#L)(\d+)(?:-(?:L)?(\d+))?(?:,\s*\d+(?:-\d+)?)*</code>`)
	reHeading  = regexp.MustCompile(`<(h[1-3])\s+id="([^"]+)">(.*?)</h[1-3]>`)
	reStripTag = regexp.MustCompile(`<[^>]+>`)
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
		rendered := reHeading.ReplaceAllStringFunc(buf.String(), func(m string) string {
			sub := reHeading.FindStringSubmatch(m)
			tag, id, inner := sub[1], prefix+sub[2], sub[3]
			level := int(tag[1] - '0')
			plain := strings.TrimSpace(html.UnescapeString(reStripTag.ReplaceAllString(inner, "")))
			toc = append(toc, tocEntry{Level: level, ID: id, Text: plain})
			return fmt.Sprintf(`<%s id="%s">%s</%s>`, tag, id, inner, tag)
		})

		// Upgrade every verified <code>path:line(-end)</code> span into an interactive cite pill.
		rendered = reCodeCite.ReplaceAllStringFunc(rendered, func(m string) string {
			sub := reCodeCite.FindStringSubmatch(m)
			relPath := filepath.ToSlash(strings.TrimPrefix(sub[1], "./"))
			startLine, err1 := strconv.Atoi(sub[2])
			if err1 != nil || startLine < 1 {
				return m
			}
			endLine := startLine
			if sub[3] != "" {
				if parsed, err2 := strconv.Atoi(sub[3]); err2 == nil && parsed >= startLine {
					endLine = parsed
				}
			}
			ef := loadRepoFile(relPath)
			if ef == nil || startLine > len(ef.Lines) {
				return m
			}
			if endLine > len(ef.Lines) {
				endLine = len(ef.Lines)
			}
			totalPills++
			label := compactCiteLabel(relPath, startLine, endLine)
			fullRef := fmt.Sprintf("%s:%d", relPath, startLine)
			if endLine > startLine {
				fullRef = fmt.Sprintf("%s:%d-%d", relPath, startLine, endLine)
			}
			return fmt.Sprintf(
				`<button type="button" class="cite-pill" data-file="%s" data-start="%d" data-end="%d" title="%s"><span class="cite-dot"></span>%s</button>`,
				html.EscapeString(relPath),
				startLine,
				endLine,
				html.EscapeString(fullRef),
				html.EscapeString(label),
			)
		})

		chaptersHTML.WriteString(fmt.Sprintf(`<article class="chapter" data-chapter="%d" id="chapter-%d">`+"\n", idx+1, idx+1))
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
	}{Meta: meta, Profile: prof})
	if err != nil {
		return RenderSummary{}, fmt.Errorf("marshal meta: %w", err)
	}

	title := fmt.Sprintf("RepoAnatomy — %s", meta.RepoSlug)
	outHTML := bookTemplateHTML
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

func compactCiteLabel(rel string, start, end int) string {
	parts := strings.Split(rel, "/")
	shortPath := rel
	if len(parts) > 2 {
		shortPath = parts[len(parts)-2] + "/" + parts[len(parts)-1]
	}
	if end > start {
		return fmt.Sprintf("%s:%d-%d", shortPath, start, end)
	}
	return fmt.Sprintf("%s:%d", shortPath, start)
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
			if json.Unmarshal(data, &pr) == nil && pr.ProfileID != "" {
				return pr
			}
		}
	}
	return bookProfile{ProfileID: "default", Language: "ko"}
}

func extLang(rel string) string {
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
	case ".c", ".h":
		return "c"
	case ".cc", ".cpp", ".cxx", ".hpp":
		return "cpp"
	case ".yml", ".yaml":
		return "yaml"
	case ".json":
		return "json"
	case ".toml":
		return "toml"
	case ".sql":
		return "sql"
	case ".sh", ".bash":
		return "bash"
	default:
		return "text"
	}
}
