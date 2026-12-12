package lsp

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/newoxanamerym/GoVex/internal/modfile"
	"github.com/newoxanamerym/GoVex/internal/parser"
)

func (s *Server) hover(uri string, line, char int) any {
	text, ok := s.docs[uri]
	if !ok {
		return nil
	}
	if h := s.goxSymbolHover(uri, text, line, char); h != nil {
		return h
	}
	client, shadowURI, doc := s.syncShadow(uri, text)
	if client == nil {
		return nil
	}
	shadowCol := char + doc.ColDeltas[line]
	if shadowCol < 0 {
		shadowCol = 0
	}
	res, err := client.Hover(shadowURI, line, shadowCol)
	if err != nil {
		return nil
	}
	return res
}

func (s *Server) definition(uri string, line, char int) any {
	text, ok := s.docs[uri]
	if !ok {
		return nil
	}
	if loc := s.goxRouterDefinition(uri, text, line, char); loc != nil {
		return loc
	}
	if loc := s.goxComponentDefinition(uri, text, line, char); loc != nil {
		return loc
	}
	client, shadowURI, doc := s.syncShadow(uri, text)
	if client == nil {
		return nil
	}
	shadowCol := char + doc.ColDeltas[line]
	if shadowCol < 0 {
		shadowCol = 0
	}
	res, err := client.Definition(shadowURI, line, shadowCol)
	if err != nil {
		return nil
	}
	return res
}

func (s *Server) goxSymbolHover(uri, text string, line, char int) any {
	filePath := uriToPath(uri)
	mf := findModFileUp(filepath.Dir(filePath))
	lines := strings.Split(text, "\n")
	if line < 0 || line >= len(lines) {
		return nil
	}
	rawLine := lines[line]
	curLine := strings.TrimSpace(rawLine)
	if routerAlias := detectRouterImportAlias(text); routerAlias != "" {
		word := wordAt(rawLine, char)
		if word == "Outlet" && strings.Contains(rawLine, routerAlias+".Outlet") {
			return map[string]any{
				"contents": map[string]any{
					"kind":  "markdown",
					"value": "```go\nfunc router.NewOutlet(ctx *runtime.Context) runtime.Component\n```\nRenders the next nested sub-layout or active leaf page component in the layout chain (`pkg/router/components.go`).",
				},
			}
		}
		if word == "Link" && strings.Contains(rawLine, routerAlias+".Link") {
			return map[string]any{
				"contents": map[string]any{
					"kind":  "markdown",
					"value": "```go\nfunc router.NewLink(ctx *runtime.Context, props router.LinkProps, children func(io.Writer) error) runtime.Component\n```\nSPA navigation `<a>` element using History API + WebSocket (`pkg/router/components.go`).\n\nProps: `to`, `class`, `activeClass`, `style`, `activeStyle`, `replace`, `target`, `noFocus`.",
				},
			}
		}
	}
	if !strings.HasPrefix(curLine, `from "`) {
		return nil
	}
	parts := strings.SplitN(curLine, `"`, 3)
	if len(parts) < 2 {
		return nil
	}
	alias := parts[1]
	if mf == nil {
		return map[string]any{
			"contents": map[string]any{
				"kind":  "markdown",
				"value": fmt.Sprintf("**GoX Import** `%s`\n\n⚠ No `_mod.gox` found in project.", alias),
			},
		}
	}
	resolved, err := mf.Resolve(alias)
	if err != nil {
		return map[string]any{
			"contents": map[string]any{
				"kind":  "markdown",
				"value": fmt.Sprintf("**GoX Import** `%s`\n\n❌ Unknown alias (available: `%s`)", alias, strings.Join(mf.AliasNames(), "`, `")),
			},
		}
	}
	items := exportedComponentsInDir(resolved)
	var names []string
	for _, it := range items {
		names = append(names, "`"+it.Label+"`")
	}
	cssFiles := cssFilesInDir(resolved)
	var cssNames []string
	for _, f := range cssFiles {
		cssNames = append(cssNames, "`"+f+"`")
	}
	var details []string
	if len(names) > 0 {
		details = append(details, "Exports: "+strings.Join(names, ", "))
	}
	if len(cssNames) > 0 {
		details = append(details, "Stylesheets: "+strings.Join(cssNames, ", "))
	}
	body := fmt.Sprintf("**GoX Module** `%s` → `%s`", alias, resolved)
	if len(details) > 0 {
		body += "\n\n" + strings.Join(details, "\n\n")
	}
	return map[string]any{
		"contents": map[string]any{
			"kind":  "markdown",
			"value": body,
		},
	}
}

func (s *Server) goxComponentDefinition(uri, text string, line, char int) any {
	filePath := uriToPath(uri)
	mf := findModFileUp(filepath.Dir(filePath))
	if mf == nil {
		return nil
	}
	lines := strings.Split(text, "\n")
	if line < 0 || line >= len(lines) {
		return nil
	}
	word := wordAt(lines[line], char)
	if word == "" {
		return nil
	}

	var goxImports []parser.GoxImport
	if astFile, err := parser.Parse(text); err == nil {
		goxImports = astFile.GoxImports
	} else {
		goxImports = scanGoxImportsFallback(text)
	}
	quoted := quotedStringAt(lines[line], char)
	for _, imp := range goxImports {
		targetDir, err := mf.Resolve(imp.From)
		if err != nil {
			continue
		}
		if imp.IsCSS && imp.Line-1 == line {
			for _, f := range imp.Files {
				if f == quoted || (len(imp.Files) == 1 && quoted != imp.From) {
					if fullPath, ok := resolveCSSPathInTarget(targetDir, f); ok {
						return map[string]any{
							"uri": pathToFileURI(fullPath),
							"range": lspRange{
								Start: lspPosition{Line: 0, Character: 0},
								End:   lspPosition{Line: 0, Character: 0},
							},
						}
					}
				}
			}
			continue
		}
		for _, item := range imp.Items {
			localName := item.Name
			if item.Alias != "" {
				localName = item.Alias
			}
			if word == localName || word == item.Name || (word == imp.From && !imp.IsNamed) {
				if loc := findComponentDeclInDir(targetDir, item.Name); loc != nil {
					return loc
				}
			}
		}
	}
	return nil
}

func (s *Server) goxRouterDefinition(uri, text string, line, char int) any {
	lines := strings.Split(text, "\n")
	if line < 0 || line >= len(lines) {
		return nil
	}
	rawLine := lines[line]
	word := wordAt(rawLine, char)
	if word == "" && quotedStringAt(rawLine, char) == "" {
		return nil
	}

	routerAlias := detectRouterImportAlias(text)
	if routerAlias == "" {
		return nil
	}

	var relFile, declMatch string
	switch word {
	case "Outlet", "NewOutlet":
		if strings.Contains(rawLine, routerAlias+".") {
			relFile, declMatch = "pkg/router/components.go", "func NewOutlet("
		}
	case "Link", "NewLink":
		if strings.Contains(rawLine, routerAlias+".") {
			relFile, declMatch = "pkg/router/components.go", "func NewLink("
		}
	case "LinkProps":
		relFile, declMatch = "pkg/router/components.go", "type LinkProps struct"
	case "Nav":
		relFile, declMatch = "pkg/router/nav.go", "type Nav struct"
	case "Tree", "NewTree":
		relFile, declMatch = "pkg/router/radix.go", "type Tree struct"
	case routerAlias:
		switch {
		case strings.Contains(rawLine, routerAlias+".Outlet"):
			relFile, declMatch = "pkg/router/components.go", "func NewOutlet("
		case strings.Contains(rawLine, routerAlias+".Link"):
			relFile, declMatch = "pkg/router/components.go", "func NewLink("
		case strings.Contains(rawLine, routerAlias+".Nav"):
			relFile, declMatch = "pkg/router/nav.go", "type Nav struct"
		case strings.Contains(rawLine, routerAlias+".Tree"), strings.Contains(rawLine, routerAlias+".NewTree"):
			relFile, declMatch = "pkg/router/radix.go", "type Tree struct"
		default:
			relFile, declMatch = "pkg/router/components.go", "package router"
		}
	default:
		if q := quotedStringAt(rawLine, char); q == "govex/router" || q == "govex/pkg/router" || q == "gox/router" {
			relFile, declMatch = "pkg/router/components.go", "package router"
		}
	}
	if relFile == "" {
		return nil
	}

	fullPath := resolveSDKSourceFile(uriToPath(uri), relFile)
	if fullPath == "" {
		return nil
	}
	declLine := findLinePrefixInFile(fullPath, declMatch)
	return map[string]any{
		"uri": pathToFileURI(fullPath),
		"range": lspRange{
			Start: lspPosition{Line: declLine, Character: 0},
			End:   lspPosition{Line: declLine, Character: len(declMatch)},
		},
	}
}

func resolveSDKSourceFile(docPath, relFile string) string {
	dir := filepath.Dir(docPath)
	for dir != "" {
		cand := filepath.Join(dir, filepath.FromSlash(relFile))
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
		sdkCand := filepath.Join(dir, ".gox", "_sdk", filepath.FromSlash(relFile))
		if _, err := os.Stat(sdkCand); err == nil {
			return sdkCand
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		cand := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", filepath.FromSlash(relFile)))
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return ""
}

func findLinePrefixInFile(path, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	for i, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, needle) {
			return i
		}
	}
	return 0
}

func scanGoxImportsFallback(text string) []parser.GoxImport {
	var imps []parser.GoxImport
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, `from "`) {
			continue
		}
		parts := strings.SplitN(trimmed, `"`, 3)
		if len(parts) < 3 {
			continue
		}
		from := parts[1]
		after := parts[2]
		open := strings.IndexByte(after, '{')
		closeIdx := strings.IndexByte(after, '}')
		if open != -1 && closeIdx > open {
			var items []parser.ImportItem
			for _, seg := range strings.Split(after[open+1:closeIdx], ",") {
				fields := strings.Fields(seg)
				if len(fields) == 0 {
					continue
				}
				it := parser.ImportItem{Name: fields[0]}
				if len(fields) >= 3 && fields[1] == "as" {
					it.Alias = fields[2]
				}
				items = append(items, it)
			}
			imps = append(imps, parser.GoxImport{From: from, IsNamed: true, Items: items, Line: i + 1})
		}
	}
	return imps
}

func quotedStringAt(line string, col int) string {
	for i := 0; i < len(line); i++ {
		if line[i] != '"' {
			continue
		}
		end := strings.IndexByte(line[i+1:], '"')
		if end == -1 {
			break
		}
		closeIdx := i + 1 + end
		if col >= i && col <= closeIdx {
			return line[i+1 : closeIdx]
		}
		i = closeIdx
	}
	return ""
}

func resolveCSSPathInTarget(targetPath, fileName string) (string, bool) {
	if strings.Contains(fileName, "..") || !strings.HasSuffix(strings.ToLower(fileName), ".css") {
		return "", false
	}
	info, err := os.Stat(targetPath)
	if err != nil {
		return "", false
	}
	if !info.IsDir() {
		if filepath.Base(targetPath) == fileName {
			return targetPath, true
		}
		return "", false
	}
	full := filepath.Join(targetPath, filepath.FromSlash(fileName))
	if fi, err := os.Stat(full); err == nil && !fi.IsDir() {
		return full, true
	}
	return "", false
}

func findComponentDeclInDir(dir, compName string) map[string]any {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".gox") || modfile.IsModFile(e.Name()) {
			continue
		}
		fp := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(fp)
		if err != nil {
			continue
		}
		f, err := parser.Parse(string(data))
		if err != nil {
			continue
		}
		for _, c := range f.Components {
			if c.Name == compName {
				ln := c.Line - 1
				if ln < 0 {
					ln = 0
				}
				return map[string]any{
					"uri": pathToFileURI(fp),
					"range": lspRange{
						Start: lspPosition{Line: ln, Character: 0},
						End:   lspPosition{Line: ln, Character: len(c.Name)},
					},
				}
			}
		}
		for _, rb := range f.Routes {
			if rb.Name == compName {
				ln := rb.Line - 1
				if ln < 0 {
					ln = 0
				}
				return map[string]any{
					"uri": pathToFileURI(fp),
					"range": lspRange{
						Start: lspPosition{Line: ln, Character: 0},
						End:   lspPosition{Line: ln, Character: len(rb.Name)},
					},
				}
			}
		}
	}
	return nil
}

func wordAt(line string, col int) string {
	if col < 0 || col > len(line) || len(line) == 0 {
		return ""
	}
	isW := func(b byte) bool {
		return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
	}
	idx := col
	if idx == len(line) || !isW(line[idx]) {
		if idx > 0 && isW(line[idx-1]) {
			idx--
		} else {
			return ""
		}
	}
	start := idx
	for start > 0 && isW(line[start-1]) {
		start--
	}
	end := idx + 1
	for end < len(line) && isW(line[end]) {
		end++
	}
	return line[start:end]
}
