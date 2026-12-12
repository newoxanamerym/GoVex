package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWebsiteRoutes(t *testing.T) {
	dir := t.TempDir()
	copyExampleDir(t, filepath.Join(detectGoXRepoRoot(), "website"), dir)

	b, err := NewBuilder(dir)
	if err != nil {
		t.Fatal(err)
	}
	b.ForceEmbeddedSDK = true
	if _, _, _, err := b.CompileGox(); err != nil {
		t.Fatalf("compile website: %v", err)
	}
	if err := b.ensureAutoMain(); err != nil {
		t.Fatalf("generate website main: %v", err)
	}

	// Compile and test the generated Go module rather than hand-building a
	// router that could drift from website/_app.gox.
	if err := os.WriteFile(filepath.Join(b.WorkDir, "website_routes_test.go"), []byte(websiteRoutesTest), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", ".")
	cmd.Dir = b.WorkDir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated website route tests failed: %v\n%s", err, out)
	}
}

const websiteRoutesTest = `package main

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	rootpkg "__gox_internal__/gen/__app__"
	"github.com/newoxanamerym/GoVex/pkg/server"
)

func TestRoutes(t *testing.T) {
	cfg := rootpkg.AppConfig()
	app := server.NewWithRouter(cfg.Title, rootpkg.BuildRouter())
	app.TitleTemplate = cfg.TitleTemplate
	app.HeadHTML = cfg.HeadHTML

	for _, tc := range []struct {
		path     string
		status   int
		body     []string
		head     []string
		notHead  []string
	}{
		{
			"/",
			http.StatusOK,
			[]string{"Read the Docs"},
			[]string{
				"<meta property=\"og:title\" content=\"GoVex - Go-First Full-Stack Web UI Framework\" />",
				"<link rel=\"canonical\" href=\"https://govex-website.onrender.com/\" />",
				"<link rel=\"icon\" type=\"image/svg+xml\" href=\"/favicon.svg\" />",
			},
			nil,
		},
		{
			"/docs/getting-started",
			http.StatusOK,
			[]string{"<title>Docs: getting-started | GoVex</title>", "Getting Started"},
			[]string{
				"<meta property=\"og:title\" content=\"Getting Started | GoVex Docs\" />",
				"<link rel=\"canonical\" href=\"https://govex-website.onrender.com/docs/getting-started\" />",
				"<link rel=\"icon\" type=\"image/svg+xml\" href=\"/favicon.svg\" />",
			},
			[]string{"content=\"GoVex - Go-First Full-Stack Web UI Framework\""},
		},
		{
			"/examples",
			http.StatusOK,
			[]string{"<title>Examples | GoVex</title>", "Routing Tour"},
			[]string{
				"<meta property=\"og:title\" content=\"GoVex Examples &amp; Routing Tour\" />",
				"<link rel=\"canonical\" href=\"https://govex-website.onrender.com/examples\" />",
				"<link rel=\"icon\" type=\"image/svg+xml\" href=\"/favicon.svg\" />",
			},
			[]string{"content=\"GoVex - Go-First Full-Stack Web UI Framework\""},
		},
		{"/does-not-exist", http.StatusNotFound, []string{"Page Not Found", "/does-not-exist"}, []string{"Page Not Found | GoVex"}, nil},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			body := w.Body.String()
			for _, want := range tc.body {
				if !strings.Contains(body, want) {
					t.Errorf("response missing %q", want)
				}
			}
			for _, want := range tc.head {
				if !strings.Contains(body, want) {
					t.Errorf("response missing head %q", want)
				}
			}
			for _, unwanted := range tc.notHead {
				if strings.Contains(body, unwanted) {
					t.Errorf("response still contains shared head %q", unwanted)
				}
			}
			if tc.status == http.StatusNotFound {
				for _, link := range []string{
					"<a[^>]* href=\"/\"[^>]*>\\s*Back to Home\\s*</a>",
					"<a[^>]* href=\"/docs\"[^>]*>\\s*Browse Docs\\s*</a>",
				} {
					if !regexp.MustCompile(link).MatchString(body) {
						t.Errorf("404 page missing navigation matching %s", link)
					}
				}
			}
		})
	}
}
`
