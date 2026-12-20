package scanner

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Dependency represents a declared external dependency in a manifest.
type Dependency struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Dev     bool   `json:"dev,omitempty"`
}

// ManifestInfo describes a parsed build/package manifest.
type ManifestInfo struct {
	Path         string       `json:"path"`
	Ecosystem    string       `json:"ecosystem"`
	PackageName  string       `json:"package_name,omitempty"`
	Dependencies []Dependency `json:"dependencies"`
}

// ManifestReport is written to analysis/00_static/manifests.json.
type ManifestReport struct {
	Manifests  []ManifestInfo `json:"manifests"`
	UniqueDeps []string       `json:"unique_deps"`
}

func ParseManifests(repoRoot string, relPaths []string) ManifestReport {
	var report ManifestReport
	seenDep := make(map[string]bool)

	for _, rel := range relPaths {
		base := filepath.Base(rel)
		lowerBase := strings.ToLower(base)
		full := filepath.Join(repoRoot, filepath.FromSlash(rel))

		var m *ManifestInfo
		switch {
		case base == "go.mod":
			m = parseGoMod(full, rel)
		case base == "package.json":
			m = parsePackageJSON(full, rel)
		case base == "Cargo.toml":
			m = parseCargoToml(full, rel)
		case base == "pyproject.toml":
			m = parsePyprojectToml(full, rel)
		case lowerBase == "requirements.txt" || strings.HasPrefix(lowerBase, "requirements-") && strings.HasSuffix(lowerBase, ".txt"):
			m = parseRequirementsTxt(full, rel)
		case strings.HasSuffix(lowerBase, ".csproj"):
			m = parseCsproj(full, rel)
		case base == "pom.xml":
			m = parsePomXML(full, rel)
		case base == "build.gradle" || base == "build.gradle.kts":
			m = parseGradle(full, rel)
		case base == "CMakeLists.txt":
			m = parseCMake(full, rel)
		}

		if m != nil {
			report.Manifests = append(report.Manifests, *m)
			for _, d := range m.Dependencies {
				if !d.Dev && d.Name != "" && !seenDep[d.Name] {
					seenDep[d.Name] = true
					report.UniqueDeps = append(report.UniqueDeps, d.Name)
				}
			}
		}
	}
	sort.Strings(report.UniqueDeps)
	return report
}

func parseGoMod(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "go"}
	inRequire := false
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if idx := strings.Index(line, "//"); idx >= 0 {
			comment := line[idx:]
			line = strings.TrimSpace(line[:idx])
			if strings.Contains(comment, "indirect") {
				continue
			}
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "module ") {
			m.PackageName = strings.TrimSpace(strings.TrimPrefix(line, "module "))
			continue
		}
		if strings.HasPrefix(line, "require (") || line == "require(" {
			inRequire = true
			continue
		}
		if inRequire && line == ")" {
			inRequire = false
			continue
		}
		if strings.HasPrefix(line, "require ") {
			fields := strings.Fields(strings.TrimPrefix(line, "require "))
			if len(fields) >= 1 {
				ver := ""
				if len(fields) >= 2 {
					ver = fields[1]
				}
				m.Dependencies = append(m.Dependencies, Dependency{Name: fields[0], Version: ver})
			}
			continue
		}
		if inRequire {
			fields := strings.Fields(line)
			if len(fields) >= 1 {
				ver := ""
				if len(fields) >= 2 {
					ver = fields[1]
				}
				m.Dependencies = append(m.Dependencies, Dependency{Name: fields[0], Version: ver})
			}
		}
	}
	return m
}

func parsePackageJSON(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	var pkg struct {
		Name            string            `json:"name"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "npm", PackageName: pkg.Name}
	for k, v := range pkg.Dependencies {
		m.Dependencies = append(m.Dependencies, Dependency{Name: k, Version: v})
	}
	for k, v := range pkg.DevDependencies {
		m.Dependencies = append(m.Dependencies, Dependency{Name: k, Version: v, Dev: true})
	}
	sortDeps(m.Dependencies)
	return m
}

var reTomlSection = regexp.MustCompile(`^\s*\[([^\]]+)\]`)
var reTomlKV = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*=\s*(.+)$`)

func parseCargoToml(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "cargo"}
	section := ""
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(stripHashComment(raw))
		if line == "" {
			continue
		}
		if sm := reTomlSection.FindStringSubmatch(line); sm != nil {
			section = strings.TrimSpace(sm[1])
			continue
		}
		kv := reTomlKV.FindStringSubmatch(line)
		if kv == nil {
			continue
		}
		key, val := kv[1], strings.Trim(kv[2], `"' `)
		if section == "package" && key == "name" {
			m.PackageName = val
		} else if section == "dependencies" || section == "workspace.dependencies" {
			m.Dependencies = append(m.Dependencies, Dependency{Name: key, Version: val})
		} else if section == "dev-dependencies" || section == "build-dependencies" {
			m.Dependencies = append(m.Dependencies, Dependency{Name: key, Version: val, Dev: true})
		}
	}
	return m
}

var rePyDepName = regexp.MustCompile(`^([A-Za-z0-9_.-]+)`)

func parsePyprojectToml(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "python"}
	section := ""
	inDepsArray := false
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(stripHashComment(raw))
		if line == "" {
			continue
		}
		if sm := reTomlSection.FindStringSubmatch(line); sm != nil {
			section = strings.TrimSpace(sm[1])
			inDepsArray = false
			continue
		}
		if section == "project" || section == "tool.poetry" {
			if kv := reTomlKV.FindStringSubmatch(line); kv != nil && kv[1] == "name" {
				m.PackageName = strings.Trim(kv[2], `"' `)
			}
		}
		if section == "project" && strings.HasPrefix(line, "dependencies") && strings.Contains(line, "[") {
			inDepsArray = true
			extractQuotedPyDeps(line, &m.Dependencies)
			if strings.Contains(line, "]") {
				inDepsArray = false
			}
			continue
		}
		if inDepsArray {
			extractQuotedPyDeps(line, &m.Dependencies)
			if strings.Contains(line, "]") {
				inDepsArray = false
			}
			continue
		}
		if section == "tool.poetry.dependencies" {
			if kv := reTomlKV.FindStringSubmatch(line); kv != nil && kv[1] != "python" {
				m.Dependencies = append(m.Dependencies, Dependency{Name: kv[1], Version: strings.Trim(kv[2], `"' `)})
			}
		}
	}
	return m
}

func extractQuotedPyDeps(line string, out *[]Dependency) {
	reQ := regexp.MustCompile(`["']([^"']+)["']`)
	for _, match := range reQ.FindAllStringSubmatch(line, -1) {
		spec := strings.TrimSpace(match[1])
		if nm := rePyDepName.FindStringSubmatch(spec); nm != nil {
			*out = append(*out, Dependency{Name: nm[1], Version: spec})
		}
	}
}

func parseRequirementsTxt(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "python"}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(stripHashComment(raw))
		if line == "" || strings.HasPrefix(line, "-") {
			continue
		}
		if nm := rePyDepName.FindStringSubmatch(line); nm != nil {
			m.Dependencies = append(m.Dependencies, Dependency{Name: nm[1], Version: line})
		}
	}
	return m
}

func parseCsproj(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	var proj struct {
		PropertyGroup []struct {
			AssemblyName string `xml:"AssemblyName"`
			RootNS       string `xml:"RootNamespace"`
		} `xml:"PropertyGroup"`
		ItemGroup []struct {
			PackageReference []struct {
				Include string `xml:"Include,attr"`
				Version string `xml:"Version,attr"`
			} `xml:"PackageReference"`
		} `xml:"ItemGroup"`
	}
	if err := xml.Unmarshal(data, &proj); err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "dotnet", PackageName: strings.TrimSuffix(filepath.Base(rel), ".csproj")}
	for _, pg := range proj.PropertyGroup {
		if pg.AssemblyName != "" {
			m.PackageName = pg.AssemblyName
		}
	}
	for _, ig := range proj.ItemGroup {
		for _, pr := range ig.PackageReference {
			if pr.Include != "" {
				m.Dependencies = append(m.Dependencies, Dependency{Name: pr.Include, Version: pr.Version})
			}
		}
	}
	return m
}

func parsePomXML(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	var pom struct {
		ArtifactID   string `xml:"artifactId"`
		Dependencies struct {
			Dependency []struct {
				GroupID    string `xml:"groupId"`
				ArtifactID string `xml:"artifactId"`
				Version    string `xml:"version"`
				Scope      string `xml:"scope"`
			} `xml:"dependency"`
		} `xml:"dependencies"`
	}
	if err := xml.Unmarshal(data, &pom); err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "maven", PackageName: pom.ArtifactID}
	for _, d := range pom.Dependencies.Dependency {
		name := d.ArtifactID
		if d.GroupID != "" {
			name = d.GroupID + ":" + d.ArtifactID
		}
		m.Dependencies = append(m.Dependencies, Dependency{
			Name:    name,
			Version: d.Version,
			Dev:     d.Scope == "test",
		})
	}
	return m
}

var reGradleDep = regexp.MustCompile(`\b((?:androidTest|test)(?:Implementation|Api|CompileOnly|RuntimeOnly)|implementation|api|compileOnly|runtimeOnly)\s*\(?\s*["']([^"']+)["']`)

func parseGradle(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "gradle"}
	for _, match := range reGradleDep.FindAllStringSubmatch(string(data), -1) {
		cfg := match[1]
		m.Dependencies = append(m.Dependencies, Dependency{
			Name: match[2],
			Dev:  strings.Contains(strings.ToLower(cfg), "test"),
		})
	}
	return m
}

var reCMakeFind = regexp.MustCompile(`(?i)find_package\s*\(\s*([A-Za-z0-9_+-]+)`)

func parseCMake(full, rel string) *ManifestInfo {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	m := &ManifestInfo{Path: rel, Ecosystem: "cmake"}
	seen := make(map[string]bool)
	for _, match := range reCMakeFind.FindAllStringSubmatch(string(data), -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			m.Dependencies = append(m.Dependencies, Dependency{Name: match[1]})
		}
	}
	return m
}

func stripHashComment(s string) string {
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				return s[:i]
			}
		}
	}
	return s
}

func sortDeps(deps []Dependency) {
	sort.Slice(deps, func(i, j int) bool {
		if deps[i].Dev != deps[j].Dev {
			return !deps[i].Dev
		}
		return deps[i].Name < deps[j].Name
	})
}
