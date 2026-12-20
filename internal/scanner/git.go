package scanner

import (
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

// FileChurn captures change frequency and line churn for a hotspot file.
type FileChurn struct {
	Path        string `json:"path"`
	Commits     int    `json:"commits"`
	LinesAdded  int    `json:"lines_added"`
	LinesDelete int    `json:"lines_deleted"`
}

// CoChangePair tracks two files frequently modified in the same commits.
type CoChangePair struct {
	FileA         string `json:"file_a"`
	FileB         string `json:"file_b"`
	SharedCommits int    `json:"shared_commits"`
}

// ArchCommit summarizes a high-impact commit for design-history clues.
type ArchCommit struct {
	SHA          string   `json:"sha"`
	Date         string   `json:"date"`
	Subject      string   `json:"subject"`
	FilesChanged int      `json:"files_changed"`
	LinesChanged int      `json:"lines_changed"`
	TopPaths     []string `json:"top_paths,omitempty"`
}

// GitSignals is written to analysis/00_static/git_signals.json.
type GitSignals struct {
	IsGitRepo        bool           `json:"is_git_repo"`
	CommitSHA        string         `json:"commit_sha,omitempty"`
	CommitShort      string         `json:"commit_short,omitempty"`
	Branch           string         `json:"branch,omitempty"`
	AnalyzedCommits  int            `json:"analyzed_commits"`
	Hotspots         []FileChurn    `json:"hotspots,omitempty"`
	CoChangePairs    []CoChangePair `json:"co_change_pairs,omitempty"`
	ArchCommits      []ArchCommit   `json:"architectural_commits,omitempty"`
}

func ExtractGitSignals(repoRoot string, maxCommits int) GitSignals {
	sig := GitSignals{}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return sig
	}

	sha, err := gitOut(gitPath, repoRoot, "rev-parse", "HEAD")
	if err != nil || sha == "" {
		return sig
	}
	sig.IsGitRepo = true
	sig.CommitSHA = sha
	if short, err := gitOut(gitPath, repoRoot, "rev-parse", "--short", "HEAD"); err == nil {
		sig.CommitShort = short
	}
	if branch, err := gitOut(gitPath, repoRoot, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		sig.Branch = branch
	}

	if maxCommits <= 0 {
		maxCommits = 500
	}

	out, err := gitOut(gitPath, repoRoot,
		"log",
		fmt.Sprintf("-n%d", maxCommits),
		"--no-merges",
		"--numstat",
		"--format=COMMIT|%h|%cs|%s",
	)
	if err != nil || out == "" {
		return sig
	}

	churnMap := make(map[string]*FileChurn)
	pairCount := make(map[string]int)
	var commits []ArchCommit

	type commitAcc struct {
		sha     string
		date    string
		subject string
		files   []string
		lines   int
	}
	var cur *commitAcc

	flushCommit := func() {
		if cur == nil {
			return
		}
		sig.AnalyzedCommits++
		var topPaths []string
		for _, f := range cur.files {
			if !IsTestFile(f) {
				topPaths = append(topPaths, f)
			}
		}
		sort.Strings(topPaths)
		if len(topPaths) > 6 {
			topPaths = topPaths[:6]
		}
		commits = append(commits, ArchCommit{
			SHA:          cur.sha,
			Date:         cur.date,
			Subject:      cur.subject,
			FilesChanged: len(cur.files),
			LinesChanged: cur.lines,
			TopPaths:     topPaths,
		})
		// Skip giant bulk-formatting commits (>25 files) so co-change signal stays meaningful.
		if len(cur.files) >= 2 && len(cur.files) <= 25 {
			sort.Strings(cur.files)
			for i := 0; i < len(cur.files); i++ {
				for j := i + 1; j < len(cur.files); j++ {
					key := cur.files[i] + "\x00" + cur.files[j]
					pairCount[key]++
				}
			}
		}
	}

	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "COMMIT|") {
			flushCommit()
			parts := strings.SplitN(line, "|", 4)
			if len(parts) == 4 {
				cur = &commitAcc{sha: parts[1], date: parts[2], subject: parts[3]}
			} else {
				cur = nil
			}
			continue
		}
		if cur == nil || strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			continue
		}
		added, _ := strconv.Atoi(fields[0])
		deleted, _ := strconv.Atoi(fields[1])
		path := fields[2]
		if strings.Contains(path, "=>") || shouldSkipRelPath(path) {
			continue
		}
		cur.files = append(cur.files, path)
		cur.lines += added + deleted

		fc, ok := churnMap[path]
		if !ok {
			fc = &FileChurn{Path: path}
			churnMap[path] = fc
		}
		fc.Commits++
		fc.LinesAdded += added
		fc.LinesDelete += deleted
	}
	flushCommit()

	hotspots := make([]FileChurn, 0, len(churnMap))
	for _, fc := range churnMap {
		hotspots = append(hotspots, *fc)
	}
	sort.Slice(hotspots, func(i, j int) bool {
		if hotspots[i].Commits != hotspots[j].Commits {
			return hotspots[i].Commits > hotspots[j].Commits
		}
		return (hotspots[i].LinesAdded + hotspots[i].LinesDelete) > (hotspots[j].LinesAdded + hotspots[j].LinesDelete)
	})
	if len(hotspots) > 30 {
		hotspots = hotspots[:30]
	}
	sig.Hotspots = hotspots

	var pairs []CoChangePair
	for k, c := range pairCount {
		if c < 2 {
			continue
		}
		ab := strings.SplitN(k, "\x00", 2)
		pairs = append(pairs, CoChangePair{FileA: ab[0], FileB: ab[1], SharedCommits: c})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].SharedCommits != pairs[j].SharedCommits {
			return pairs[i].SharedCommits > pairs[j].SharedCommits
		}
		return pairs[i].FileA < pairs[j].FileA
	})
	if len(pairs) > 25 {
		pairs = pairs[:25]
	}
	sig.CoChangePairs = pairs

	sort.Slice(commits, func(i, j int) bool {
		bulkI := commits[i].FilesChanged > 40
		bulkJ := commits[j].FilesChanged > 40
		if bulkI != bulkJ {
			return !bulkI
		}
		if commits[i].FilesChanged != commits[j].FilesChanged {
			return commits[i].FilesChanged > commits[j].FilesChanged
		}
		if commits[i].LinesChanged != commits[j].LinesChanged {
			return commits[i].LinesChanged > commits[j].LinesChanged
		}
		return commits[i].SHA < commits[j].SHA
	})
	if len(commits) > 20 {
		commits = commits[:20]
	}
	sig.ArchCommits = commits

	return sig
}

func gitOut(gitPath, dir string, args ...string) (string, error) {
	cmd := exec.Command(gitPath, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
