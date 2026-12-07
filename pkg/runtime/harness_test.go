package runtime

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

type exampleTestComponent struct {
	ctx          *Context
	name, result string
	renders      int
	shouldFail   bool
}

var errHarnessRender = errors.New("example render failed")

func (c *exampleTestComponent) Render(w io.Writer) error {
	c.renders++
	c.ctx.RegisterBinder("name", func(value string) { c.name = value })
	if c.result == "" {
		c.ctx.RegisterHandler("submit", func(_ []any) {
			c.result = EvalJS[string](c.ctx, "return label", map[string]any{"label": c.name})
		})
	} else {
		c.ctx.RegisterStyle("done", ".done { color: green; }")
	}
	if c.shouldFail {
		return errHarnessRender
	}
	_, err := fmt.Fprintf(w, "%s/%s", c.name, c.result)
	return err
}

func (c *exampleTestComponent) Styles() string { return ".root { display: block; }" }

type sampleBridge struct {
	code  string
	vars  map[string]any
	calls int
}

func (*sampleBridge) ExecJS(string, map[string]any) {}
func (s *sampleBridge) EvalJS(code string, vars map[string]any) (any, error) {
	s.code, s.vars = code, vars
	s.calls++
	return "hello " + fmt.Sprint(vars["label"]), nil
}

func TestHarnessBindsDispatchesAndRenders(t *testing.T) {
	bridge := &sampleBridge{}
	var component *exampleTestComponent
	h, err := MountTestComponent(func(ctx *Context) Component {
		component = &exampleTestComponent{ctx: ctx, name: "start"}
		return component
	}, bridge)
	if err != nil {
		t.Fatal(err)
	}
	if got := h.RenderedHTML(); got != "start/" {
		t.Fatalf("initial HTML = %q", got)
	}
	if got := h.CollectedCSS(); got != ".root { display: block; }" {
		t.Fatalf("initial CSS = %q", got)
	}
	if h.SetBind("missing", "ignored") || !h.SetBind("name", "Ada") || component.renders != 1 {
		t.Fatalf("bind must update state without rendering")
	}
	ok, err := h.Dispatch("submit")
	if !ok || err != nil || h.RenderedHTML() != "Ada/hello Ada" || component.renders != 2 {
		t.Fatalf("dispatch = %v, %v; HTML = %q; renders = %d", ok, err, h.RenderedHTML(), component.renders)
	}
	if bridge.calls != 1 || bridge.code != "return label" || bridge.vars["label"] != "Ada" {
		t.Fatalf("unexpected bridge input: %+v", bridge)
	}
	if got := h.CollectedCSS(); !strings.Contains(got, ".root") || !strings.Contains(got, ".done") {
		t.Fatalf("missing styles after dispatch: %q", got)
	}
	if ok, err := h.Dispatch("submit"); ok || err != nil || component.renders != 2 {
		t.Fatalf("stale handler dispatched: ok=%v err=%v", ok, err)
	}
	component.shouldFail = true
	if err := h.Render(); !errors.Is(err, errHarnessRender) || h.RenderedHTML() != "Ada/hello Ada" {
		t.Fatalf("failed render replaced snapshot or lost error: %v / %q", err, h.RenderedHTML())
	}
}

func TestHarnessRejectsInvalidMount(t *testing.T) {
	if _, err := MountTestComponent(nil, nil); err == nil {
		t.Fatal("nil factory must report an error")
	}
	_, err := MountTestComponent(func(ctx *Context) Component {
		return &exampleTestComponent{ctx: ctx, shouldFail: true}
	}, nil)
	if !errors.Is(err, errHarnessRender) {
		t.Fatalf("initial render error = %v", err)
	}
}
