// In-memory component testing. No browser, server, or JavaScript engine is started.
package runtime

import (
	"bytes"
	"context"
	"errors"
	"strings"
)

// Harness mounts one component and records its last successful render. Use it
// serially, like a single GoVex session.
type Harness struct {
	ctx  *Context
	comp Component
	html string
	css  string
}

// MountTestComponent builds a component with a fresh context and renders it.
// Pass a JSBridge stub to intercept @js calls, or nil for no bridge.
func MountTestComponent(factory func(*Context) Component, bridge JSBridge) (*Harness, error) {
	if factory == nil {
		return nil, errors.New("component factory is nil")
	}
	ctx := NewContext()
	ctx.ReqCtx = context.Background()
	ctx.Bridge = bridge
	comp := factory(ctx)
	if comp == nil {
		return nil, errors.New("component factory returned nil")
	}
	h := &Harness{ctx: ctx, comp: comp}
	if err := h.Render(); err != nil {
		return nil, err
	}
	return h, nil
}

// Render updates the HTML and CSS snapshots from the same mounted component.
func (h *Harness) Render() error {
	var buf bytes.Buffer
	h.ctx.BeginRender()
	err := h.comp.Render(&buf)
	h.ctx.EndRender()
	if err != nil {
		return err
	}

	var css []string
	if styled, ok := h.comp.(StyledComponent); ok {
		if s := styled.Styles(); s != "" {
			css = append(css, s)
		}
	}
	if s := h.ctx.CollectedCSS(); s != "" {
		css = append(css, s)
	}
	h.html = buf.String()
	h.css = strings.Join(css, "\n")
	return nil
}

// RenderedHTML returns the HTML from the last successful render.
func (h *Harness) RenderedHTML() string { return h.html }

// CollectedCSS returns component styles followed by per-render style rules.
func (h *Harness) CollectedCSS() string { return h.css }

// SetBind applies an input update without rendering. Like the browser, apply
// binds before dispatching the event. Use Render for a bind-only assertion.
func (h *Harness) SetBind(name, value string) bool { return h.ctx.SetBind(name, value) }

// Dispatch invokes a handler by its data-gox-on-* ID and re-renders on success.
// An unknown ID returns false without rendering. A render error is returned
// after the handler has already run.
func (h *Harness) Dispatch(id string, args ...any) (bool, error) {
	if !h.ctx.Dispatch(id, args) {
		return false, nil
	}
	return true, h.Render()
}
