package scanner

import (
	"path/filepath"
	"sort"
	"strings"
	"unsafe"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	ts_c "github.com/tree-sitter/tree-sitter-c/bindings/go"
	ts_csharp "github.com/tree-sitter/tree-sitter-c-sharp/bindings/go"
	ts_cpp "github.com/tree-sitter/tree-sitter-cpp/bindings/go"
	ts_go "github.com/tree-sitter/tree-sitter-go/bindings/go"
	ts_java "github.com/tree-sitter/tree-sitter-java/bindings/go"
	ts_js "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	ts_py "github.com/tree-sitter/tree-sitter-python/bindings/go"
	ts_rust "github.com/tree-sitter/tree-sitter-rust/bindings/go"
	ts_ts "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// Symbol represents an AST-extracted declaration with exact line span.
type Symbol struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Signature string `json:"signature,omitempty"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

// FileAnalysis holds AST-extracted symbols and imports for one file.
type FileAnalysis struct {
	Path    string   `json:"path"`
	Lang    string   `json:"lang"`
	LOC     int      `json:"loc"`
	IsTest  bool     `json:"is_test,omitempty"`
	Imports []string `json:"imports,omitempty"`
	Symbols []Symbol `json:"symbols,omitempty"`
}

// DepEdge represents an internal dependency from one file to another file or directory.
type DepEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// HubFile ranks highly connected files by fan-in and fan-out.
type HubFile struct {
	Path   string `json:"path"`
	FanIn  int    `json:"fan_in"`
	FanOut int    `json:"fan_out"`
	LOC    int    `json:"loc"`
}

// SymbolsDepsReport is written to analysis/00_static/symbols_deps.json.
type SymbolsDepsReport struct {
	SupportedLanguages []string       `json:"supported_languages"`
	ParsedFiles        int            `json:"parsed_files"`
	Files              []FileAnalysis `json:"files"`
	InternalEdges      []DepEdge      `json:"internal_edges"`
	TopHubs            []HubFile      `json:"top_hubs"`
}

var SupportedASTLanguages = []string{
	"go", "python", "typescript", "tsx", "javascript",
	"rust", "csharp", "java", "c", "cpp",
}

func languagePtr(lang string) unsafe.Pointer {
	switch lang {
	case "go":
		return ts_go.Language()
	case "python":
		return ts_py.Language()
	case "typescript":
		return ts_ts.LanguageTypescript()
	case "tsx":
		return ts_ts.LanguageTSX()
	case "javascript":
		return ts_js.Language()
	case "rust":
		return ts_rust.Language()
	case "csharp":
		return ts_csharp.Language()
	case "java":
		return ts_java.Language()
	case "c":
		return ts_c.Language()
	case "cpp":
		return ts_cpp.Language()
	default:
		return nil
	}
}

// ParseFileAST parses a single source file using the caller's worker-local Parser.
func ParseFileAST(parser *tree_sitter.Parser, relPath, lang string, loc int, src []byte) (FileAnalysis, bool) {
	ptr := languagePtr(lang)
	if ptr == nil || len(src) == 0 {
		return FileAnalysis{}, false
	}
	if err := parser.SetLanguage(tree_sitter.NewLanguage(ptr)); err != nil {
		return FileAnalysis{}, false
	}
	tree := parser.Parse(src, nil)
	if tree == nil {
		return FileAnalysis{}, false
	}
	defer tree.Close()

	fa := FileAnalysis{
		Path:   relPath,
		Lang:   lang,
		LOC:    loc,
		IsTest: IsTestFile(relPath),
	}
	root := tree.RootNode()
	if root == nil {
		return fa, true
	}

	seenImports := make(map[string]bool)
	addImport := func(imp string) {
		imp = strings.TrimSpace(strings.Trim(imp, `"'<>`))
		if imp != "" && !seenImports[imp] {
			seenImports[imp] = true
			fa.Imports = append(fa.Imports, imp)
		}
	}
	addSymbol := func(name, kind string, n *tree_sitter.Node) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		fa.Symbols = append(fa.Symbols, Symbol{
			Name:      name,
			Kind:      kind,
			Signature: extractSignature(n, lang, src),
			StartLine: int(n.StartPosition().Row) + 1,
			EndLine:   int(n.EndPosition().Row) + 1,
		})
	}

	// Walk shallowly (max depth 6) so we capture top-level declarations,
	// namespace/module contents, and class/impl methods without exploding on inner lambdas.
	var walk func(n *tree_sitter.Node, depth int, container string)
	walk = func(n *tree_sitter.Node, depth int, container string) {
		if n == nil || depth > 6 {
			return
		}
		kind := n.Kind()
		switch lang {
		case "go":
			switch kind {
			case "import_spec":
				if p := n.ChildByFieldName("path"); p != nil {
					addImport(p.Utf8Text(src))
				}
				return
			case "function_declaration":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "function", n)
				}
				return
			case "method_declaration":
				recv := extractGoReceiver(n, src)
				name := fieldText(n, "name", src)
				if name != "" {
					if recv != "" {
						name = recv + "." + name
					}
					addSymbol(name, "method", n)
				}
				return
			case "type_spec":
				if name := fieldText(n, "name", src); name != "" {
					symKind := "type"
					if t := n.ChildByFieldName("type"); t != nil {
						switch t.Kind() {
						case "struct_type":
							symKind = "struct"
						case "interface_type":
							symKind = "interface"
						}
					}
					addSymbol(name, symKind, n)
				}
				return
			}

		case "python":
			switch kind {
			case "import_statement":
				for i := uint(0); i < n.NamedChildCount(); i++ {
					ch := n.NamedChild(i)
					if ch.Kind() == "dotted_name" {
						addImport(ch.Utf8Text(src))
					} else if ch.Kind() == "aliased_import" {
						addImport(fieldText(ch, "name", src))
					}
				}
				return
			case "import_from_statement":
				if mod := fieldText(n, "module_name", src); mod != "" {
					addImport(mod)
				}
				return
			case "class_definition":
				name := fieldText(n, "name", src)
				if name != "" {
					addSymbol(name, "class", n)
				}
				if body := n.ChildByFieldName("body"); body != nil {
					walk(body, depth+1, name)
				}
				return
			case "function_definition":
				name := fieldText(n, "name", src)
				if name != "" {
					if container != "" {
						addSymbol(container+"."+name, "method", n)
					} else {
						addSymbol(name, "function", n)
					}
				}
				return
			}

		case "typescript", "tsx", "javascript":
			switch kind {
			case "import_statement":
				if s := fieldText(n, "source", src); s != "" {
					addImport(s)
				}
				return
			case "export_statement":
				if s := fieldText(n, "source", src); s != "" {
					addImport(s)
				}
			case "call_expression":
				if fn := fieldText(n, "function", src); fn == "require" {
					if args := n.ChildByFieldName("arguments"); args != nil && args.NamedChildCount() > 0 {
						addImport(args.NamedChild(0).Utf8Text(src))
					}
				}
			case "lexical_declaration", "variable_declaration":
				if container == "" && depth <= 2 {
					for i := uint(0); i < n.NamedChildCount(); i++ {
						ch := n.NamedChild(i)
						if ch.Kind() != "variable_declarator" {
							continue
						}
						val := ch.ChildByFieldName("value")
						if val == nil {
							continue
						}
						if val.Kind() == "arrow_function" || val.Kind() == "function_expression" {
							if name := fieldText(ch, "name", src); name != "" {
								addSymbol(name, "function", ch)
							}
						}
					}
				}
			case "function_declaration":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "function", n)
				}
				return
			case "class_declaration":
				name := fieldText(n, "name", src)
				if name != "" {
					addSymbol(name, "class", n)
				}
				if body := n.ChildByFieldName("body"); body != nil {
					walk(body, depth+1, name)
				}
				return
			case "method_definition":
				if name := fieldText(n, "name", src); name != "" {
					if container != "" {
						name = container + "." + name
					}
					addSymbol(name, "method", n)
				}
				return
			case "interface_declaration":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "interface", n)
				}
				return
			case "type_alias_declaration":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "type", n)
				}
				return
			case "enum_declaration":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "enum", n)
				}
				return
			}

		case "rust":
			switch kind {
			case "use_declaration":
				if arg := n.ChildByFieldName("argument"); arg != nil {
					addImport(arg.Utf8Text(src))
				}
				return
			case "mod_item":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "module", n)
					if n.ChildByFieldName("body") == nil {
						addImport("mod::" + name)
					}
				}
			case "struct_item":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "struct", n)
				}
				return
			case "enum_item":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "enum", n)
				}
				return
			case "trait_item":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "trait", n)
				}
				return
			case "type_item":
				if name := fieldText(n, "name", src); name != "" {
					addSymbol(name, "type", n)
				}
				return
			case "impl_item":
				implType := fieldText(n, "type", src)
				if body := n.ChildByFieldName("body"); body != nil {
					walk(body, depth+1, implType)
				}
				return
			case "function_item":
				if name := fieldText(n, "name", src); name != "" {
					if container != "" {
						addSymbol(container+"::"+name, "method", n)
					} else {
						addSymbol(name, "function", n)
					}
				}
				return
			}

		case "csharp":
			switch kind {
			case "using_directive":
				for i := uint(0); i < n.NamedChildCount(); i++ {
					ch := n.NamedChild(i)
					if ch.Kind() == "qualified_name" || ch.Kind() == "identifier" {
						addImport(ch.Utf8Text(src))
						break
					}
				}
				return
			case "class_declaration", "struct_declaration", "interface_declaration", "record_declaration", "enum_declaration":
				name := fieldText(n, "name", src)
				symKind := strings.TrimSuffix(kind, "_declaration")
				if name != "" {
					addSymbol(name, symKind, n)
				}
				if body := n.ChildByFieldName("body"); body != nil {
					walk(body, depth+1, name)
				}
				return
			case "method_declaration":
				if name := fieldText(n, "name", src); name != "" {
					if container != "" {
						name = container + "." + name
					}
					addSymbol(name, "method", n)
				}
				return
			}

		case "java":
			switch kind {
			case "import_declaration":
				txt := strings.TrimPrefix(strings.TrimSpace(n.Utf8Text(src)), "import")
				txt = strings.TrimPrefix(strings.TrimSpace(txt), "static")
				txt = strings.TrimSuffix(strings.TrimSpace(txt), ";")
				addImport(txt)
				return
			case "class_declaration", "interface_declaration", "enum_declaration", "record_declaration":
				name := fieldText(n, "name", src)
				symKind := strings.TrimSuffix(kind, "_declaration")
				if name != "" {
					addSymbol(name, symKind, n)
				}
				if body := n.ChildByFieldName("body"); body != nil {
					walk(body, depth+1, name)
				}
				return
			case "method_declaration":
				if name := fieldText(n, "name", src); name != "" {
					if container != "" {
						name = container + "." + name
					}
					addSymbol(name, "method", n)
				}
				return
			}

		case "c", "cpp":
			switch kind {
			case "preproc_include":
				if p := n.ChildByFieldName("path"); p != nil {
					addImport(p.Utf8Text(src))
				}
				return
			case "struct_specifier", "class_specifier", "enum_specifier":
				if name := fieldText(n, "name", src); name != "" {
					symKind := strings.TrimSuffix(kind, "_specifier")
					addSymbol(name, symKind, n)
				}
			case "function_definition":
				if decl := n.ChildByFieldName("declarator"); decl != nil {
					if name := extractCDeclaratorName(decl, src); name != "" {
						addSymbol(name, "function", n)
					}
				}
				return
			}
		}

		for i := uint(0); i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i), depth+1, container)
		}
	}

	walk(root, 0, "")
	return fa, true
}

func fieldText(n *tree_sitter.Node, field string, src []byte) string {
	ch := n.ChildByFieldName(field)
	if ch == nil {
		return ""
	}
	return ch.Utf8Text(src)
}

func extractGoReceiver(n *tree_sitter.Node, src []byte) string {
	recv := n.ChildByFieldName("receiver")
	if recv == nil {
		return ""
	}
	txt := recv.Utf8Text(src)
	txt = strings.Trim(txt, "()")
	parts := strings.Fields(txt)
	if len(parts) == 0 {
		return ""
	}
	return strings.TrimLeft(parts[len(parts)-1], "*")
}

func extractSignature(n *tree_sitter.Node, lang string, src []byte) string {
	if n == nil {
		return ""
	}
	var header string
	body := n.ChildByFieldName("body")
	if body == nil && n.Kind() == "variable_declarator" {
		if val := n.ChildByFieldName("value"); val != nil {
			body = val.ChildByFieldName("body")
		}
	}
	if body != nil && body.StartByte() > n.StartByte() && body.StartByte() <= uint(len(src)) {
		header = string(src[n.StartByte():body.StartByte()])
	} else {
		raw := n.Utf8Text(src)
		if idx := strings.IndexByte(raw, '\n'); idx >= 0 {
			raw = raw[:idx]
		}
		if idx := strings.IndexByte(raw, '{'); idx >= 0 {
			raw = raw[:idx]
		}
		if idx := strings.Index(raw, "=>"); idx >= 0 {
			raw = raw[:idx]
		}
		header = raw
	}
	header = strings.Join(strings.Fields(header), " ")
	header = strings.TrimSpace(strings.TrimSuffix(header, "{"))
	header = strings.TrimSpace(strings.TrimSuffix(header, "=>"))
	if lang == "python" {
		header = strings.TrimSpace(strings.TrimSuffix(header, ":"))
	}
	runes := []rune(header)
	if len(runes) > 120 {
		header = strings.TrimSpace(string(runes[:120]))
	}
	return header
}

func extractCDeclaratorName(n *tree_sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier", "field_identifier", "qualified_identifier", "destructor_name":
		return n.Utf8Text(src)
	}
	if d := n.ChildByFieldName("declarator"); d != nil {
		return extractCDeclaratorName(d, src)
	}
	return ""
}

type goModuleInfo struct {
	prefix string
	dir    string
}

// BuildDepGraph resolves internal file/module edges and computes hub rankings.
func BuildDepGraph(analyses []FileAnalysis, manifests ManifestReport) ([]DepEdge, []HubFile) {
	// Index repo files by normalized path, path without extension, directory, Go module prefix, and namespace/package suffixes.
	fileSet := make(map[string]bool, len(analyses))
	locMap := make(map[string]int, len(analyses))
	dirLOC := make(map[string]int)
	dirFiles := make(map[string][]string)
	noExtMap := make(map[string]string)
	dirBySuffix := make(map[string]string)

	hasProd := false
	for _, fa := range analyses {
		isTest := fa.IsTest || IsTestFile(fa.Path)
		fileSet[fa.Path] = true
		locMap[fa.Path] = fa.LOC
		dir := filepath.ToSlash(filepath.Dir(fa.Path))
		dirFiles[dir] = append(dirFiles[dir], fa.Path)
		dirBySuffix[strings.ToLower(dir)] = dir + "/"
		if !isTest {
			hasProd = true
			dirLOC[dir+"/"] += fa.LOC
		}
		ext := filepath.Ext(fa.Path)
		if ext != "" {
			noExt := strings.TrimSuffix(fa.Path, ext)
			noExtMap[noExt] = fa.Path
		}
	}

	var goModules []goModuleInfo
	for _, m := range manifests.Manifests {
		if m.Ecosystem == "go" && m.PackageName != "" {
			dir := filepath.ToSlash(filepath.Dir(m.Path))
			if dir == "" {
				dir = "."
			}
			goModules = append(goModules, goModuleInfo{prefix: m.PackageName, dir: dir})
		}
	}
	sort.Slice(goModules, func(i, j int) bool {
		if len(goModules[i].prefix) != len(goModules[j].prefix) {
			return len(goModules[i].prefix) > len(goModules[j].prefix)
		}
		return goModules[i].prefix < goModules[j].prefix
	})

	edgeSeen := make(map[string]bool)
	var edges []DepEdge
	fanIn := make(map[string]int)
	fanOut := make(map[string]int)

	addEdge := func(from, to string) {
		if from == to || to == "" {
			return
		}
		k := from + "->" + to
		if edgeSeen[k] {
			return
		}
		edgeSeen[k] = true
		edges = append(edges, DepEdge{From: from, To: to})
		fanOut[from]++
		fanIn[to]++
	}

	for _, fa := range analyses {
		if hasProd && (fa.IsTest || IsTestFile(fa.Path)) {
			continue
		}
		fromDir := filepath.ToSlash(filepath.Dir(fa.Path))
		for _, imp := range fa.Imports {
			target := resolveInternalTarget(fa.Lang, fromDir, imp, goModules, fileSet, noExtMap, dirFiles, dirBySuffix)
			if target != "" {
				addEdge(fa.Path, target)
			}
		}
	}

	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})

	hubSet := make(map[string]bool)
	for p := range fanIn {
		hubSet[p] = true
	}
	for p := range fanOut {
		hubSet[p] = true
	}
	hubs := make([]HubFile, 0, len(hubSet))
	for p := range hubSet {
		loc := locMap[p]
		if loc == 0 {
			loc = dirLOC[p]
		}
		hubs = append(hubs, HubFile{
			Path:   p,
			FanIn:  fanIn[p],
			FanOut: fanOut[p],
			LOC:    loc,
		})
	}
	sort.Slice(hubs, func(i, j int) bool {
		si := hubs[i].FanIn*2 + hubs[i].FanOut
		sj := hubs[j].FanIn*2 + hubs[j].FanOut
		if si != sj {
			return si > sj
		}
		return hubs[i].Path < hubs[j].Path
	})
	if len(hubs) > 50 {
		hubs = hubs[:50]
	}
	return edges, hubs
}

func resolveInternalTarget(
	lang, fromDir, imp string,
	goModules []goModuleInfo,
	fileSet map[string]bool,
	noExtMap map[string]string,
	dirFiles map[string][]string,
	dirBySuffix map[string]string,
) string {
	switch lang {
	case "go":
		for _, gm := range goModules {
			var relSub string
			if imp == gm.prefix {
				relSub = ""
			} else if strings.HasPrefix(imp, gm.prefix+"/") {
				relSub = strings.TrimPrefix(imp, gm.prefix+"/")
			} else {
				continue
			}
			var targetDir string
			if gm.dir == "." {
				targetDir = relSub
			} else if relSub == "" {
				targetDir = gm.dir
			} else {
				targetDir = gm.dir + "/" + relSub
			}
			if targetDir != "" {
				if _, ok := dirFiles[targetDir]; ok {
					return targetDir + "/"
				}
			}
			if relSub != "" {
				if _, ok := dirFiles[relSub]; ok {
					return relSub + "/"
				}
			}
		}
	case "csharp":
		// Match `using Root.Sub.Folder;` against both dot-named project dirs and slash-nested dirs.
		impLower := strings.ToLower(imp)
		if target, ok := dirBySuffix[impLower]; ok {
			return target
		}
		slashImp := strings.ReplaceAll(impLower, ".", "/")
		if target, ok := dirBySuffix[slashImp]; ok {
			return target
		}
		for dirLower, target := range dirBySuffix {
			if strings.HasSuffix(dirLower, "/"+impLower) || strings.HasSuffix(dirLower, "/"+slashImp) {
				return target
			}
		}
		// Strip leading root namespace segment (e.g. `MyApp.Core.Input` -> `core/input`).
		if idx := strings.IndexByte(slashImp, '/'); idx >= 0 {
			rest := slashImp[idx+1:]
			if target, ok := dirBySuffix[rest]; ok {
				return target
			}
			for dirLower, target := range dirBySuffix {
				if strings.HasSuffix(dirLower, "/"+rest) {
					return target
				}
			}
		}
	case "java":
		slashImp := strings.ReplaceAll(strings.TrimSuffix(imp, ".*"), ".", "/")
		if f, ok := noExtMap[slashImp]; ok {
			return f
		}
		for _, pre := range []string{"src/main/java/", "src/"} {
			if f, ok := noExtMap[pre+slashImp]; ok {
				return f
			}
		}
	case "typescript", "tsx", "javascript":
		if strings.HasPrefix(imp, ".") {
			cand := filepath.ToSlash(filepath.Clean(filepath.Join(fromDir, imp)))
			if fileSet[cand] {
				return cand
			}
			if f, ok := noExtMap[cand]; ok {
				return f
			}
			for _, idx := range []string{"index.ts", "index.tsx", "index.js", "index.jsx"} {
				p := cand + "/" + idx
				if fileSet[p] {
					return p
				}
			}
		}
	case "python":
		if strings.HasPrefix(imp, ".") {
			dots := 0
			for dots < len(imp) && imp[dots] == '.' {
				dots++
			}
			baseDir := fromDir
			for i := 1; i < dots; i++ {
				baseDir = filepath.ToSlash(filepath.Dir(baseDir))
			}
			cleaned := imp[dots:]
			slashes := strings.ReplaceAll(cleaned, ".", "/")
			cand := filepath.ToSlash(filepath.Clean(filepath.Join(baseDir, slashes)))
			if slashes != "" {
				if f, ok := noExtMap[cand]; ok {
					return f
				}
			}
			initPath := "__init__.py"
			if cand != "." && cand != "" {
				initPath = cand + "/__init__.py"
			}
			if fileSet[initPath] {
				return initPath
			}
		} else {
			slashes := strings.ReplaceAll(imp, ".", "/")
			if f, ok := noExtMap[slashes]; ok {
				return f
			}
			if fileSet[slashes+"/__init__.py"] {
				return slashes + "/__init__.py"
			}
			if f, ok := noExtMap["src/"+slashes]; ok {
				return f
			}
			if fileSet["src/"+slashes+"/__init__.py"] {
				return "src/" + slashes + "/__init__.py"
			}
		}
	case "rust":
		if strings.HasPrefix(imp, "mod::") {
			modName := strings.TrimPrefix(imp, "mod::")
			for _, cand := range []string{
				filepath.ToSlash(filepath.Clean(filepath.Join(fromDir, modName+".rs"))),
				filepath.ToSlash(filepath.Clean(filepath.Join(fromDir, modName, "mod.rs"))),
			} {
				if fileSet[cand] {
					return cand
				}
			}
		} else if strings.HasPrefix(imp, "crate::") {
			rest := strings.TrimPrefix(imp, "crate::")
			parts := strings.Split(rest, "::")
			if len(parts) > 0 {
				cand := "src/" + parts[0] + ".rs"
				if fileSet[cand] {
					return cand
				}
				candDir := "src/" + parts[0] + "/mod.rs"
				if fileSet[candDir] {
					return candDir
				}
			}
		}
	case "c", "cpp":
		cand := filepath.ToSlash(filepath.Clean(filepath.Join(fromDir, imp)))
		if fileSet[cand] {
			return cand
		}
		if fileSet[imp] {
			return imp
		}
	}
	return ""
}
