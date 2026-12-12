package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDoctorHealthyProject(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "_app.gox"), []byte("mod app\n\nexport component App() { return <h1>Hello</h1>\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module testapp\n\ngo 1.22\n"), 0o644)

	code := Doctor(dir)
	if code != 0 {
		t.Fatalf("expected exit code 0 for healthy project, got %d", code)
	}
}

func TestDoctorMissingAppGox(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module testapp\n\ngo 1.22\n"), 0o644)

	code := Doctor(dir)
	if code == 0 {
		t.Fatalf("expected exit code 1 for missing _app.gox, got %d", code)
	}
}

func TestDoctorModGoxNoGoMod(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "_mod.gox"), []byte("map {\n\troot -> \"./App.gox\"\n}"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "App.gox"), []byte("mod app\n\nexport component App() { return <h1>Hello</h1>\n}"), 0o644)

	code := Doctor(dir)
	if code != 0 {
		t.Fatalf("expected exit code 0 for project with _mod.gox and App.gox, got %d", code)
	}
}

func TestDoctorNoGoModNoAppGox(t *testing.T) {
	dir := t.TempDir()

	code := Doctor(dir)
	if code == 0 {
		t.Fatalf("expected exit code 1 for project with neither go.mod nor _mod.gox, got %d", code)
	}
}