package diag

import (
	"strings"
	"testing"
)

func TestDiagnosticFormat(t *testing.T) {
	cases := []struct {
		name string
		diag Diagnostic
		want string
	}{
		{
			name: "full location with hints",
			diag: Diagnostic{
				File:     "App.gox",
				Line:     3,
				Col:      6,
				Code:     "E001",
				Severity: Error,
				Message:  `unknown alias "uii" in _mod.gox`,
				Hints: []string{
					"available aliases: root, ui, css",
					`did you mean "ui"?`,
				},
			},
			// "App.gox:3:6" has length 11 + 2 spaces = 13 spaces indent
			want: "App.gox:3:6  E001 unknown alias \"uii\" in _mod.gox\n" +
				"             available aliases: root, ui, css\n" +
				"             did you mean \"ui\"?",
		},
		{
			name: "file and line without column",
			diag: Diagnostic{
				File:    "main.gox",
				Line:    12,
				Code:    "W022",
				Message: "duplicate path",
			},
			want: "main.gox:12  W022 duplicate path",
		},
		{
			name: "empty file defaults to input",
			diag: Diagnostic{
				Code:    "E010",
				Message: "reserved key",
			},
			want: "<input>  E010 reserved key",
		},
		{
			name: "empty file with line and col",
			diag: Diagnostic{
				Line:    1,
				Col:     5,
				Code:    "E012",
				Message: "uppercase key",
			},
			want: "<input>:1:5  E012 uppercase key",
		},
		{
			name: "warning severity",
			diag: Diagnostic{
				File:     "main.gox",
				Line:     12,
				Code:     "W022",
				Severity: Warning,
				Message:  "duplicate path",
			},
			want: "main.gox:12  W022 duplicate path",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.diag.Format()
			if got != tc.want {
				t.Errorf("Format() =\n%q\nwant:\n%q", got, tc.want)
			}
			// Error() must match Format()
			if tc.diag.Error() != got {
				t.Errorf("Error() = %q, want %q", tc.diag.Error(), got)
			}
		})
	}
}

func TestListMethods(t *testing.T) {
	warn := Diagnostic{File: "a.gox", Line: 1, Code: "W022", Severity: Warning, Message: "warning msg"}
	errExplicit := Diagnostic{File: "b.gox", Line: 2, Code: "E010", Severity: Error, Message: "explicit error"}
	errDefault := Diagnostic{File: "c.gox", Line: 3, Code: "E011", Message: "default severity error"}

	t.Run("empty list", func(t *testing.T) {
		var empty List
		if empty.HasErrors() {
			t.Errorf("expected HasErrors() = false for empty list")
		}
		if len(empty.Errors()) != 0 || len(empty.Warnings()) != 0 {
			t.Errorf("expected empty Errors() and Warnings()")
		}
		if empty.ContainsCode("E010") {
			t.Errorf("expected ContainsCode() = false for empty list")
		}
		if empty.Error() != "" {
			t.Errorf("expected empty Error() string, got %q", empty.Error())
		}
	})

	t.Run("warnings only", func(t *testing.T) {
		onlyWarns := List{warn}
		if onlyWarns.HasErrors() {
			t.Errorf("expected HasErrors() = false when list only has warnings")
		}
		if len(onlyWarns.Warnings()) != 1 {
			t.Errorf("expected 1 warning, got %d", len(onlyWarns.Warnings()))
		}
		if len(onlyWarns.Errors()) != 0 {
			t.Errorf("expected 0 errors, got %d", len(onlyWarns.Errors()))
		}
	})

	t.Run("mixed errors and warnings", func(t *testing.T) {
		mixed := List{warn, errExplicit, errDefault}

		if !mixed.HasErrors() {
			t.Errorf("expected HasErrors() = true")
		}
		if got := len(mixed.Errors()); got != 2 {
			t.Errorf("expected 2 errors (explicit + empty severity), got %d", got)
		}
		if got := len(mixed.Warnings()); got != 1 {
			t.Errorf("expected 1 warning, got %d", got)
		}
		if !mixed.ContainsCode("W022") || !mixed.ContainsCode("E010") || !mixed.ContainsCode("E011") {
			t.Errorf("ContainsCode failed for existing codes")
		}
		if mixed.ContainsCode("E999") {
			t.Errorf("ContainsCode returned true for non-existent code")
		}

		errStr := mixed.Error()
		lines := strings.Split(errStr, "\n")
		if len(lines) != 3 {
			t.Errorf("expected 3 formatted lines joined by newline, got %d:\n%s", len(lines), errStr)
		}
	})
}

func TestDidYouMean(t *testing.T) {
	candidates := []string{"root", "ui", "services", "styles"}

	cases := []struct {
		name       string
		input      string
		candidates []string
		want       string
	}{
		{
			name:       "exact match",
			input:      "styles",
			candidates: candidates,
			want:       "styles",
		},
		{
			name:       "distance 1 typo",
			input:      "uii",
			candidates: candidates,
			want:       "ui",
		},
		{
			name:       "distance 2 typo",
			input:      "servces",
			candidates: candidates,
			want:       "services",
		},
		{
			name:       "case insensitive match",
			input:      "STYLE",
			candidates: candidates,
			want:       "styles",
		},
		{
			name:       "distance 4 exceeds max threshold",
			input:      "serv", // distance 4 from "services"
			candidates: candidates,
			want:       "",
		},
		{
			name:       "unrelated input has no suggestion",
			input:      "butijão",
			candidates: candidates,
			want:       "",
		},
		{
			name:       "empty input with short candidate",
			input:      "",
			candidates: []string{"ui"}, // distance is 2 (<= 2)
			want:       "ui",
		},
		{
			name:       "empty input with long candidates",
			input:      "",
			candidates: []string{"services", "styles"}, // distances > 2
			want:       "",
		},
		{
			name:       "empty candidates slice",
			input:      "ui",
			candidates: nil,
			want:       "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DidYouMean(tc.input, tc.candidates)
			if got != tc.want {
				t.Errorf("DidYouMean(%q, %v) = %q, want %q", tc.input, tc.candidates, got, tc.want)
			}
		})
	}
}
