package vex

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/newoxanamerym/GoVex/internal/diag"
	"github.com/newoxanamerym/GoVex/internal/parser"
)

// Lint inspects a parsed .gox AST for non-fatal warnings (such as W033: stale derived state,
// and W034-W036: HTML/router accessibility checks).
func Lint(file *parser.File, opts Options) diag.List {
	if file == nil {
		return nil
	}
	var warnings diag.List
	fileName := diagFileName(file, opts)
	routerAlias := detectRouterImportAlias(file)

	for _, comp := range file.Components {
		warnings = append(warnings, lintStaleDerived(comp, fileName)...)
		warnings = append(warnings, lintComponentA11y(comp, fileName, routerAlias)...)
	}

	return warnings
}

func lintStaleDerived(comp *parser.Component, fileName string) diag.List {
	if comp == nil || (len(comp.States) == 0 && len(comp.Derived) == 0) || comp.GoLogic == "" {
		return nil
	}

	reactiveNames := make(map[string]bool, len(comp.States)+len(comp.Derived))
	for _, st := range comp.States {
		reactiveNames[st.Name] = true
	}
	for _, d := range comp.Derived {
		reactiveNames[d.Name] = true
	}

	var warnings diag.List
	lines := strings.Split(comp.GoLogic, "\n")
	braceDepth := 0
	for i, line := range lines {
		if braceDepth == 0 {
			trimmed := strings.TrimSpace(line)
			if shouldCheckStaleDecl(trimmed) {
				if varName, rhs, ok := extractTopLevelVarDecl(trimmed); ok {
					cleanRHS := stripGoStringsAndComments(rhs)
					if referencesAnyIdent(cleanRHS, reactiveNames) {
						lineNum := comp.Line
						if comp.GoLogicLine > 0 {
							lineNum = comp.GoLogicLine + i
						}
						warnings = append(warnings, diag.Diagnostic{
							File:     fileName,
							Line:     lineNum,
							Code:     "W033",
							Severity: diag.Warning,
							Message:  fmt.Sprintf("variable %q reads reactive state during mount only and will not update on re-render", varName),
							Hints:    []string{fmt.Sprintf("use `derived %s = %s` to recompute automatically on every render", varName, strings.TrimSpace(rhs))},
						})
					}
				}
			}
		}
		braceDepth += countNetBraces(line)
	}
	return warnings
}

func detectRouterImportAlias(file *parser.File) string {
	for _, imp := range file.GoImports {
		if resolveBuiltinImport(imp.Path) == RouterImportPath {
			if imp.Alias != "" {
				return imp.Alias
			}
			return "router"
		}
	}
	return ""
}

func lintComponentA11y(comp *parser.Component, fileName, routerAlias string) diag.List {
	if comp == nil {
		return nil
	}
	var warnings diag.List
	var walk func(node parser.Node, fallbackLine int)
	walk = func(node parser.Node, fallbackLine int) {
		switch n := node.(type) {
		case *parser.ElementNode:
			warnings = append(warnings, lintElementA11y(n, fileName, fallbackLine, routerAlias)...)
			nextFallback := fallbackLine
			if n.Line > 0 {
				nextFallback = n.Line
			}
			for _, child := range n.Children {
				walk(child, nextFallback)
			}
		case *parser.GoBlockNode:
			nextFallback := fallbackLine
			if n.Line > 0 {
				nextFallback = n.Line
			}
			for _, seg := range n.Segments {
				if seg.Element != nil {
					walk(seg.Element, nextFallback)
				}
			}
		}
	}

	if comp.View != nil {
		walk(comp.View, comp.Line)
	}
	for _, er := range comp.EarlyReturns {
		if er.View != nil {
			erLine := er.Line
			if erLine <= 0 {
				erLine = comp.Line
			}
			walk(er.View, erLine)
		}
	}
	return warnings
}

func lintElementA11y(el *parser.ElementNode, fileName string, fallbackLine int, routerAlias string) diag.List {
	line := el.Line
	if line <= 0 {
		line = fallbackLine
	}
	if line <= 0 {
		line = 1
	}

	var warnings diag.List

	// W034: <img> requires alt (empty alt="" allowed for decorative images)
	if !el.IsComponent && strings.EqualFold(el.Tag, "img") {
		if !hasAttr(el, "alt") {
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W034",
				Severity: diag.Warning,
				Message:  "<img> element is missing an alt attribute",
				Hints:    []string{`add alt="description" for informative images or alt="" for decorative images`},
			})
		}
		return warnings
	}

	// W035: <button> requires explicit type ("button", "submit", or "reset")
	if !el.IsComponent && strings.EqualFold(el.Tag, "button") {
		typeAttr, hasType := findAttr(el, "type")
		if !hasType {
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W035",
				Severity: diag.Warning,
				Message:  "<button> element is missing an explicit type attribute",
				Hints:    []string{`add type="button", type="submit", or type="reset" to avoid unintended form submissions`},
			})
		} else if typeAttr.Kind == parser.AttrBool {
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W035",
				Severity: diag.Warning,
				Message:  "<button> element has an empty type attribute",
				Hints:    []string{`use type="button", type="submit", or type="reset"`},
			})
		} else if typeAttr.Kind == parser.AttrString {
			v := strings.ToLower(strings.TrimSpace(typeAttr.Value))
			if v != "button" && v != "submit" && v != "reset" {
				warnings = append(warnings, diag.Diagnostic{
					File:     fileName,
					Line:     line,
					Code:     "W035",
					Severity: diag.Warning,
					Message:  fmt.Sprintf("<button> element has invalid type attribute %q", typeAttr.Value),
					Hints:    []string{`use type="button", type="submit", or type="reset"`},
				})
			}
		}
		return warnings
	}

	// W036: <a> href/onClick checks
	if !el.IsComponent && strings.EqualFold(el.Tag, "a") {
		hrefAttr, hasHref := findAttr(el, "href")
		validHref := hasHref && isValidNavTarget(hrefAttr)
		hasClick := hasAttr(el, "onclick")
		hasAnchorID := hasAttr(el, "id") || hasAttr(el, "name")

		switch {
		case hasClick && !validHref:
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W036",
				Severity: diag.Warning,
				Message:  "<a> element has a click handler without a valid href",
				Hints:    []string{`use <button type="button" onClick={...}> for actions, or provide a valid href URL`},
			})
		case !validHref && hasHref:
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W036",
				Severity: diag.Warning,
				Message:  "<a> element has an empty or non-navigational href",
				Hints:    []string{`provide a valid href URL, or use <button type="button"> for non-navigational actions`},
			})
		case !validHref && hasAttr(el, "to"):
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W036",
				Severity: diag.Warning,
				Message:  "<a> element is missing an href attribute (found to instead)",
				Hints:    []string{`use href="..." on <a> or switch to <router.Link to="...">`},
			})
		case !validHref && !hasAnchorID:
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W036",
				Severity: diag.Warning,
				Message:  "<a> element is missing an href attribute",
				Hints:    []string{`add a valid href URL, or use <button type="button"> for non-navigational actions`},
			})
		}
		return warnings
	}

	// W036: <router.Link> to/onClick checks
	if isRouterLinkTag(el.Tag, routerAlias) {
		toAttr, hasTo := findAttr(el, "to")
		validTo := hasTo && isValidNavTarget(toAttr)
		hasClick := hasAttr(el, "onclick")

		switch {
		case !validTo && hasClick:
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W036",
				Severity: diag.Warning,
				Message:  fmt.Sprintf("<%s> has a click handler without a valid to attribute", el.Tag),
				Hints:    []string{`use <button type="button" onClick={...}> for actions, or provide a valid to="/path" destination`},
			})
		case !validTo && hasAttr(el, "href"):
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W036",
				Severity: diag.Warning,
				Message:  fmt.Sprintf("<%s> is missing a valid to attribute (found href instead)", el.Tag),
				Hints:    []string{`replace href="..." with to="..." on <router.Link>`},
			})
		case !validTo:
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W036",
				Severity: diag.Warning,
				Message:  fmt.Sprintf("<%s> is missing a valid to attribute", el.Tag),
				Hints:    []string{`provide a destination path such as to="/about"`},
			})
		case hasClick:
			warnings = append(warnings, diag.Diagnostic{
				File:     fileName,
				Line:     line,
				Code:     "W036",
				Severity: diag.Warning,
				Message:  fmt.Sprintf("<%s> ignores onClick handlers because navigation is driven by to", el.Tag),
				Hints:    []string{`remove onClick from <router.Link>, or use <button type="button" onClick={...}> with nav.Go(...) for interactive actions`},
			})
		}
	}

	return warnings
}

func findAttr(el *parser.ElementNode, name string) (parser.Attr, bool) {
	for _, a := range el.Attrs {
		if strings.EqualFold(a.Name, name) {
			return a, true
		}
	}
	return parser.Attr{}, false
}

func hasAttr(el *parser.ElementNode, name string) bool {
	_, ok := findAttr(el, name)
	return ok
}

func isValidNavTarget(attr parser.Attr) bool {
	switch attr.Kind {
	case parser.AttrExpr:
		return true
	case parser.AttrString:
		v := strings.TrimSpace(attr.Value)
		if v == "" || v == "#" {
			return false
		}
		return !strings.HasPrefix(strings.ToLower(v), "javascript:")
	default:
		return false
	}
}

func isRouterLinkTag(tag, routerAlias string) bool {
	if tag == "router.Link" {
		return true
	}
	return routerAlias != "" && tag == routerAlias+".Link"
}

func diagFileName(file *parser.File, opts Options) string {
	if opts.SourceFile != "" {
		return filepath.Base(opts.SourceFile)
	}
	return file.Module + ".gox"
}

func shouldCheckStaleDecl(trimmed string) bool {
	if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") {
		return false
	}
	for _, kw := range []string{"if ", "for ", "switch ", "select ", "return", "type ", "const ", "func ", "defer ", "go "} {
		if strings.HasPrefix(trimmed, kw) {
			return false
		}
	}
	return true
}

func extractTopLevelVarDecl(trimmed string) (string, string, bool) {
	if strings.HasPrefix(trimmed, "var ") {
		rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "var "))
		eqIdx := strings.IndexByte(rest, '=')
		if eqIdx == -1 {
			return "", "", false
		}
		lhs := strings.TrimSpace(rest[:eqIdx])
		if strings.Contains(lhs, ",") {
			return "", "", false
		}
		fields := strings.Fields(lhs)
		if len(fields) == 0 || !isPlainIdent(fields[0]) {
			return "", "", false
		}
		rhs := strings.TrimSpace(rest[eqIdx+1:])
		if rhs == "" || strings.HasPrefix(rhs, "func(") || strings.HasPrefix(rhs, "func ") {
			return "", "", false
		}
		return fields[0], rhs, true
	}

	if idx := strings.Index(trimmed, ":="); idx != -1 {
		lhs := strings.TrimSpace(trimmed[:idx])
		if !isPlainIdent(lhs) {
			return "", "", false
		}
		rhs := strings.TrimSpace(trimmed[idx+2:])
		if rhs == "" || strings.HasPrefix(rhs, "func(") || strings.HasPrefix(rhs, "func ") {
			return "", "", false
		}
		return lhs, rhs, true
	}

	return "", "", false
}

func isPlainIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if i == 0 && unicode.IsDigit(rune(ch)) {
			return false
		}
		if !isIdentChar(ch) {
			return false
		}
	}
	return true
}

func stripGoStringsAndComments(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inStr := byte(0)
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inStr != 0 {
			if ch == '\\' && inStr != '`' {
				i++
				continue
			}
			if ch == inStr {
				inStr = 0
				b.WriteByte(' ')
			}
			continue
		}
		if ch == '/' && i+1 < len(s) && s[i+1] == '/' {
			break
		}
		if ch == '"' || ch == '\'' || ch == '`' {
			inStr = ch
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}
