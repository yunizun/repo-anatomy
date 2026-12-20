package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"git.yunizun.org/yunizun/repo-anatomy/internal/book"
	"git.yunizun.org/yunizun/repo-anatomy/internal/scanner"
	"git.yunizun.org/yunizun/repo-anatomy/internal/verify"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "scan":
		runScanCmd(os.Args[2:])
	case "verify-citations":
		runVerifyCmd(os.Args[2:])
	case "fix-markdown":
		runFixMarkdownCmd(os.Args[2:])
	case "lint-guide":
		runLintGuideCmd(os.Args[2:])
	case "render-book":
		runRenderBookCmd(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `repo-anatomy-cli — deterministic static analysis and citation verifier for RepoAnatomy

Usage:
  repo-anatomy-cli scan <repo-path> [--out <dir>] [--max-files N] [--git-commits N]
  repo-anatomy-cli verify-citations <repo-path> <markdown-file-or-dir> [--out <json>] [--no-fail]
  repo-anatomy-cli fix-markdown <markdown-file-or-dir> [--check] [--out <json>]
  repo-anatomy-cli lint-guide <repo-path> <markdown-file-or-dir> [--out <json>] [--no-fail]
  repo-anatomy-cli render-book <repo-path> <guide-dir> [--out <BOOK.html>] [--meta <meta.json>] [--profile <reader_profile.json>]
`)
}

func runScanCmd(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	outDir := fs.String("out", "", "output checkpoint directory (default: ~/.gemini/antigravity/repo-anatomy/<slug>-<sha>)")
	maxFiles := fs.Int("max-files", 15000, "maximum files to scan")
	gitCommits := fs.Int("git-commits", 500, "maximum git commits to analyze")

	// Allow positional <repo-path> before or after flags.
	repoPath, flagArgs := splitFirstPositional(args)
	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(1)
	}
	if repoPath == "" && fs.NArg() > 0 {
		repoPath = fs.Arg(0)
	}
	if repoPath == "" {
		fmt.Fprintln(os.Stderr, "error: <repo-path> is required")
		os.Exit(1)
	}

	summary, err := scanner.RunScan(scanner.ScanOptions{
		RepoPath:   repoPath,
		OutputDir:  *outDir,
		MaxFiles:   *maxFiles,
		GitCommits: *gitCommits,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "scan failed: %v\n", err)
		os.Exit(1)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(summary)
}

func runVerifyCmd(args []string) {
	fs := flag.NewFlagSet("verify-citations", flag.ExitOnError)
	outJSON := fs.String("out", "", "optional path to write JSON report")
	noFail := fs.Bool("no-fail", false, "exit 0 even when invalid citations are found")

	var positionals []string
	var flagArgs []string
	for i := 0; i < len(args); i++ {
		if len(args[i]) > 0 && args[i][0] == '-' {
			flagArgs = append(flagArgs, args[i])
			if (args[i] == "--out" || args[i] == "-out") && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		} else {
			positionals = append(positionals, args[i])
		}
	}
	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(1)
	}
	positionals = append(positionals, fs.Args()...)
	if len(positionals) < 2 {
		fmt.Fprintln(os.Stderr, "error: <repo-path> and <markdown-file-or-dir> are required")
		os.Exit(1)
	}

	report, err := verify.VerifyCitations(positionals[0], positionals[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "verify-citations failed: %v\n", err)
		os.Exit(1)
	}
	if *outJSON != "" {
		if err := verify.WriteReport(*outJSON, report); err != nil {
			fmt.Fprintf(os.Stderr, "write report failed: %v\n", err)
			os.Exit(1)
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)

	if report.InvalidCitations > 0 && !*noFail {
		os.Exit(2)
	}
}

func runFixMarkdownCmd(args []string) {
	fs := flag.NewFlagSet("fix-markdown", flag.ExitOnError)
	checkOnly := fs.Bool("check", false, "check only without modifying files")
	outJSON := fs.String("out", "", "optional path to write JSON report")

	target, flagArgs := splitFirstPositional(args)
	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(1)
	}
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if target == "" {
		fmt.Fprintln(os.Stderr, "error: <markdown-file-or-dir> is required")
		os.Exit(1)
	}

	report, err := verify.FixMarkdown(target, *checkOnly)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fix-markdown failed: %v\n", err)
		os.Exit(1)
	}
	if *outJSON != "" {
		if err := verify.WriteMarkdownReport(*outJSON, report); err != nil {
			fmt.Fprintf(os.Stderr, "write report failed: %v\n", err)
			os.Exit(1)
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)

	if report.RemainingBrokenSpans > 0 {
		os.Exit(2)
	}
}

func runLintGuideCmd(args []string) {
	fs := flag.NewFlagSet("lint-guide", flag.ExitOnError)
	outJSON := fs.String("out", "", "optional path to write JSON report")
	noFail := fs.Bool("no-fail", false, "exit 0 even when lint errors are found")

	var positionals []string
	var flagArgs []string
	for i := 0; i < len(args); i++ {
		if len(args[i]) > 0 && args[i][0] == '-' {
			flagArgs = append(flagArgs, args[i])
			if (args[i] == "--out" || args[i] == "-out") && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		} else {
			positionals = append(positionals, args[i])
		}
	}
	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(1)
	}
	positionals = append(positionals, fs.Args()...)
	if len(positionals) < 2 {
		fmt.Fprintln(os.Stderr, "error: <repo-path> and <markdown-file-or-dir> are required")
		os.Exit(1)
	}

	report, err := verify.LintGuide(positionals[0], positionals[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "lint-guide failed: %v\n", err)
		os.Exit(1)
	}
	if *outJSON != "" {
		if err := verify.WriteLintReport(*outJSON, report); err != nil {
			fmt.Fprintf(os.Stderr, "write report failed: %v\n", err)
			os.Exit(1)
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)

	if report.ErrorCount > 0 && !*noFail {
		os.Exit(2)
	}
}

func runRenderBookCmd(args []string) {
	fs := flag.NewFlagSet("render-book", flag.ExitOnError)
	outHTML := fs.String("out", "", "output HTML path (default: <guide-dir>/BOOK.html)")
	metaPath := fs.String("meta", "", "optional meta.json path")
	profilePath := fs.String("profile", "", "optional reader_profile.json path")

	var positionals []string
	var flagArgs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) > 0 && a[0] == '-' {
			flagArgs = append(flagArgs, a)
			if (a == "--out" || a == "-out" || a == "--meta" || a == "-meta" || a == "--profile" || a == "-profile") && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		} else {
			positionals = append(positionals, a)
		}
	}
	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(1)
	}
	positionals = append(positionals, fs.Args()...)
	if len(positionals) < 2 {
		fmt.Fprintln(os.Stderr, "error: <repo-path> and <guide-dir> are required")
		os.Exit(1)
	}

	summary, err := book.RenderBook(book.RenderOptions{
		RepoPath:    positionals[0],
		GuideDir:    positionals[1],
		OutputPath:  *outHTML,
		MetaPath:    *metaPath,
		ProfilePath: *profilePath,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "render-book failed: %v\n", err)
		os.Exit(1)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(summary)
}

func splitFirstPositional(args []string) (string, []string) {
	var pos string
	var flags []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) > 0 && a[0] == '-' {
			flags = append(flags, a)
			if (a == "--out" || a == "-out" || a == "--max-files" || a == "-max-files" || a == "--git-commits" || a == "-git-commits") && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else if pos == "" {
			pos = a
		} else {
			flags = append(flags, a)
		}
	}
	return pos, flags
}
