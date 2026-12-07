package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEmbeddedSDKComponentHarness(t *testing.T) {
	dir := t.TempDir()
	core := filepath.Join(dir, "core")
	if err := os.MkdirAll(core, 0o755); err != nil {
		t.Fatal(err)
	}
	app := `mod app
@style(
    .greeting { color: green; }
)
export component App() {
    state name = "initial"
    state greeting = "Waiting"
    submit := func() {
        greeting = @js[string](window.prompt("Confirm name", $name))
    }
    return (
        <form onSubmit={submit}>
            <input bind={name} />
            <button type="submit">Greet</button>
            <p class="greeting">{greeting}</p>
        </form>
    )
}
`
	if err := os.WriteFile(filepath.Join(core, "App.gox"), []byte(app), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := NewBuilder(dir)
	if err != nil {
		t.Fatal(err)
	}
	b.ForceEmbeddedSDK = true
	if _, err := b.Build(filepath.Join(dir, "app"), false); err != nil {
		t.Fatal(err)
	}

	test := `package app

import (
    "regexp"
    "strings"
    "testing"

    goxrt "github.com/newoxanamerym/GoVex/pkg/runtime"
)

type promptStub struct {
    calls int
    vars map[string]any
}

func (*promptStub) ExecJS(string, map[string]any) {}
func (s *promptStub) EvalJS(_ string, vars map[string]any) (any, error) {
    s.calls++
    s.vars = vars
    return "Hello Ada", nil
}

func TestGreeting(t *testing.T) {
    stub := &promptStub{}
    h, err := goxrt.MountTestComponent(func(ctx *goxrt.Context) goxrt.Component {
        return NewApp(ctx)
    }, stub)
    if err != nil { t.Fatal(err) }
    if !strings.Contains(h.RenderedHTML(), "Waiting") || !strings.Contains(h.CollectedCSS(), ".greeting") {
        t.Fatalf("missing initial content or component styles: %s / %s", h.RenderedHTML(), h.CollectedCSS())
    }
    match := regexp.MustCompile("data-gox-on-submit=\"([^\"]+)\"").FindStringSubmatch(h.RenderedHTML())
    if len(match) != 2 || !h.SetBind("name", "Ada") {
        t.Fatalf("missing submit ID or binding: %s", h.RenderedHTML())
    }
    ok, err := h.Dispatch(match[1])
    if !ok || err != nil || !strings.Contains(h.RenderedHTML(), "Hello Ada") ||
        stub.calls != 1 || stub.vars["name"] != "Ada" {
        t.Fatalf("dispatch %v/%v, HTML %s, bridge %+v", ok, err, h.RenderedHTML(), stub)
    }
}
`
	if err := os.WriteFile(filepath.Join(b.GenDir, "app", "app_harness_test.go"), []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "./gen/app")
	cmd.Dir = b.WorkDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("test compiled component against embedded SDK: %v\n%s", err, out)
	}
}
