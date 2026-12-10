package flow

import (
	"reflect"
	"sync"

	goxrt "github.com/newoxanamerym/GoVex/pkg/runtime"
)

// Controller exposes built-in mutation and batching primitives (`Ctrl` namespace)
// separated from user state fields (`Data`) and custom business actions (`Actions`).
type Controller[S any] struct {
	get    func() S
	set    func(S)
	mutate func(func(*S))
	reset  func()
	batch  func(func())
}

// Get returns a fresh snapshot of the current flow state.
func (c Controller[S]) Get() S {
	return c.get()
}

// Set replaces the current flow state with next and notifies subscribed components.
func (c Controller[S]) Set(next S) {
	c.set(next)
}

// Mutate applies an in-place update fn to a writable pointer and notifies subscribers.
func (c Controller[S]) Mutate(fn func(*S)) {
	c.mutate(fn)
}

// Reset restores the flow state to a fresh clone of its initial value.
func (c Controller[S]) Reset() {
	c.reset()
}

// Batch executes fn while coalescing multiple mutations on the bound context into a single render patch.
func (c Controller[S]) Batch(fn func()) {
	c.batch(fn)
}

// Handle binds a Flow to a component context with separated Data (read) and Ctrl (write) namespaces.
type Handle[S any] struct {
	Data S
	Ctrl Controller[S]
	mu   sync.Mutex
	sync func() S
}

// Sync refreshes Data from the underlying vault or shared store.
// Vex inserts Sync() automatically at the beginning of every component render.
func (h *Handle[S]) Sync() {
	if h != nil && h.sync != nil {
		next := h.sync()
		h.mu.Lock()
		h.Data = next
		h.mu.Unlock()
	}
}

// ActionHandle binds an ActionFlow to a component context with separated Data, Ctrl, and Actions namespaces.
type ActionHandle[S, A any] struct {
	Data    S
	Ctrl    Controller[S]
	Actions A
	mu      sync.Mutex
	sync    func() S
}

// Sync refreshes Data from the underlying vault or shared store.
// Vex inserts Sync() automatically at the beginning of every component render.
func (h *ActionHandle[S, A]) Sync() {
	if h != nil && h.sync != nil {
		next := h.sync()
		h.mu.Lock()
		h.Data = next
		h.mu.Unlock()
	}
}

// DerivedHandle binds a read-only DerivedFlow to a component context.
type DerivedHandle[R any] struct {
	Data R
	mu   sync.Mutex
	sync func() R
}

// Sync recomputes Data from the upstream flow(s).
// Vex inserts Sync() automatically at the beginning of every component render.
func (h *DerivedHandle[R]) Sync() {
	if h != nil && h.sync != nil {
		next := h.sync()
		h.mu.Lock()
		h.Data = next
		h.mu.Unlock()
	}
}

// Readable is implemented by Flow, ActionFlow, and DerivedFlow so any flow can feed Derived/Derived2.
type Readable[S any] interface {
	readFor(ctx *goxrt.Context) S
}

type cell[S any] struct {
	mu  sync.RWMutex
	val S
}

// Flow represents a decentralized, session-isolated (or opt-in shared) reactive state container.
type Flow[S any] struct {
	name    string
	initial S
	shared  bool

	mu   sync.RWMutex
	val  S
	subs map[*goxrt.Context]struct{}
}

// Define declares a session-isolated flow backed by each session's Context vault.
func Define[S any](name string, initial S) *Flow[S] {
	return &Flow[S]{
		name:    name,
		initial: cloneValue(initial),
	}
}

// DefineShared declares a shared multi-session flow whose updates fan out in real time across subscribers.
func DefineShared[S any](name string, initial S) *Flow[S] {
	return &Flow[S]{
		name:    name,
		initial: cloneValue(initial),
		val:     cloneValue(initial),
		shared:  true,
		subs:    make(map[*goxrt.Context]struct{}),
	}
}

// Name returns the flow identifier.
func (f *Flow[S]) Name() string { return f.name }

// IsShared reports whether this flow shares state across all subscribed sessions.
func (f *Flow[S]) IsShared() bool { return f.shared }

func (f *Flow[S]) readFor(ctx *goxrt.Context) S {
	if f.shared {
		f.subscribe(ctx)
		f.mu.RLock()
		snap := cloneValue(f.val)
		f.mu.RUnlock()
		return snap
	}
	c := f.sessionCell(ctx)
	c.mu.RLock()
	snap := cloneValue(c.val)
	c.mu.RUnlock()
	return snap
}

func (f *Flow[S]) sessionCell(ctx *goxrt.Context) *cell[S] {
	if ctx == nil {
		return &cell[S]{val: cloneValue(f.initial)}
	}
	raw := ctx.VaultGetOrCreate(f, func() any {
		return &cell[S]{val: cloneValue(f.initial)}
	})
	return raw.(*cell[S])
}

func (f *Flow[S]) subscribe(ctx *goxrt.Context) {
	if !f.shared || ctx == nil {
		return
	}
	f.mu.Lock()
	if f.subs == nil {
		f.subs = make(map[*goxrt.Context]struct{})
	}
	_, already := f.subs[ctx]
	if !already {
		f.subs[ctx] = struct{}{}
	}
	f.mu.Unlock()

	if !already && ctx.ReqCtx != nil {
		go func() {
			<-ctx.ReqCtx.Done()
			f.Unsubscribe(ctx)
		}()
	}
}

// Unsubscribe removes ctx from a shared flow's notification set.
func (f *Flow[S]) Unsubscribe(ctx *goxrt.Context) {
	if !f.shared || ctx == nil {
		return
	}
	f.mu.Lock()
	delete(f.subs, ctx)
	f.mu.Unlock()
}

func (f *Flow[S]) notifyShared() {
	f.mu.RLock()
	targets := make([]*goxrt.Context, 0, len(f.subs))
	for sub := range f.subs {
		targets = append(targets, sub)
	}
	f.mu.RUnlock()

	for _, sub := range targets {
		sub.MarkDirty()
	}
}

func (f *Flow[S]) setFor(ctx *goxrt.Context, next S) {
	if f.shared {
		f.mu.Lock()
		f.val = cloneValue(next)
		f.mu.Unlock()
		f.notifyShared()
		return
	}
	c := f.sessionCell(ctx)
	c.mu.Lock()
	c.val = cloneValue(next)
	c.mu.Unlock()
	ctx.MarkDirty()
}

func (f *Flow[S]) mutateFor(ctx *goxrt.Context, fn func(*S)) {
	if fn == nil {
		return
	}
	if f.shared {
		f.mu.Lock()
		next := cloneValue(f.val)
		fn(&next)
		f.val = next
		f.mu.Unlock()
		f.notifyShared()
		return
	}
	c := f.sessionCell(ctx)
	c.mu.Lock()
	next := cloneValue(c.val)
	fn(&next)
	c.val = next
	c.mu.Unlock()
	ctx.MarkDirty()
}

func (f *Flow[S]) resetFor(ctx *goxrt.Context) {
	f.setFor(ctx, cloneValue(f.initial))
}

func makeBoundController[S any](ctx *goxrt.Context, read func() S, set func(S), mutate func(func(*S)), reset func(), onAfterWrite func()) Controller[S] {
	return Controller[S]{
		get: read,
		set: func(next S) {
			set(next)
			if onAfterWrite != nil {
				onAfterWrite()
			}
		},
		mutate: func(fn func(*S)) {
			mutate(fn)
			if onAfterWrite != nil {
				onAfterWrite()
			}
		},
		reset: func() {
			reset()
			if onAfterWrite != nil {
				onAfterWrite()
			}
		},
		batch: func(fn func()) {
			Batch(ctx, fn)
			if onAfterWrite != nil {
				onAfterWrite()
			}
		},
	}
}

// Use attaches the flow to ctx (subscribing if shared) and returns a handle with separated Data and Ctrl.
func (f *Flow[S]) Use(ctx *goxrt.Context) *Handle[S] {
	read := func() S { return f.readFor(ctx) }
	h := &Handle[S]{
		Data: read(),
		sync: read,
	}
	h.Ctrl = makeBoundController(
		ctx,
		read,
		func(next S) { f.setFor(ctx, next) },
		func(fn func(*S)) { f.mutateFor(ctx, fn) },
		func() { f.resetFor(ctx) },
		func() { h.Sync() },
	)
	return h
}

// ActionFlow binds custom Actions onto an underlying Flow so user action names never collide with Ctrl methods.
type ActionFlow[S, A any] struct {
	core  *Flow[S]
	build func(Controller[S]) A
}

// DefineWithActions declares a session-isolated flow with a custom Actions namespace built from its Controller.
func DefineWithActions[S, A any](name string, initial S, build func(ctrl Controller[S]) A) *ActionFlow[S, A] {
	return &ActionFlow[S, A]{
		core:  Define(name, initial),
		build: build,
	}
}

// DefineSharedWithActions declares a shared multi-session flow with a custom Actions namespace.
func DefineSharedWithActions[S, A any](name string, initial S, build func(ctrl Controller[S]) A) *ActionFlow[S, A] {
	return &ActionFlow[S, A]{
		core:  DefineShared(name, initial),
		build: build,
	}
}

// Name returns the flow identifier.
func (af *ActionFlow[S, A]) Name() string { return af.core.Name() }

// IsShared reports whether this flow shares state across all subscribed sessions.
func (af *ActionFlow[S, A]) IsShared() bool { return af.core.IsShared() }

// Unsubscribe removes ctx from a shared ActionFlow's notification set.
func (af *ActionFlow[S, A]) Unsubscribe(ctx *goxrt.Context) {
	af.core.Unsubscribe(ctx)
}

func (af *ActionFlow[S, A]) readFor(ctx *goxrt.Context) S {
	return af.core.readFor(ctx)
}

// Use attaches the ActionFlow to ctx and returns a handle with Data, Ctrl, and Actions.
func (af *ActionFlow[S, A]) Use(ctx *goxrt.Context) *ActionHandle[S, A] {
	read := func() S { return af.core.readFor(ctx) }
	h := &ActionHandle[S, A]{
		Data: read(),
		sync: read,
	}
	h.Ctrl = makeBoundController(
		ctx,
		read,
		func(next S) { af.core.setFor(ctx, next) },
		func(fn func(*S)) { af.core.mutateFor(ctx, fn) },
		func() { af.core.resetFor(ctx) },
		func() { h.Sync() },
	)
	if af.build != nil {
		h.Actions = af.build(h.Ctrl)
	}
	return h
}

// DerivedFlow is a read-only computed flow derived from one, two, or three upstream Readable flows.
type DerivedFlow[R any] struct {
	compute func(ctx *goxrt.Context) R
}

// Derived creates a read-only flow computed from source (for use with `derived flow name = ...` in .gox).
func Derived[S, R any](source Readable[S], compute func(S) R) *DerivedFlow[R] {
	return &DerivedFlow[R]{
		compute: func(ctx *goxrt.Context) R {
			return compute(source.readFor(ctx))
		},
	}
}

// Derived2 creates a read-only flow computed from two upstream Readable flows.
func Derived2[S1, S2, R any](s1 Readable[S1], s2 Readable[S2], compute func(S1, S2) R) *DerivedFlow[R] {
	return &DerivedFlow[R]{
		compute: func(ctx *goxrt.Context) R {
			return compute(s1.readFor(ctx), s2.readFor(ctx))
		},
	}
}

// Derived3 creates a read-only flow computed from three upstream Readable flows.
func Derived3[S1, S2, S3, R any](s1 Readable[S1], s2 Readable[S2], s3 Readable[S3], compute func(S1, S2, S3) R) *DerivedFlow[R] {
	return &DerivedFlow[R]{
		compute: func(ctx *goxrt.Context) R {
			return compute(s1.readFor(ctx), s2.readFor(ctx), s3.readFor(ctx))
		},
	}
}

func (d *DerivedFlow[R]) readFor(ctx *goxrt.Context) R {
	return d.compute(ctx)
}

// Value computes the derived result for ctx.
func (d *DerivedFlow[R]) Value(ctx *goxrt.Context) R {
	return d.compute(ctx)
}

// Use binds the derived flow to ctx and returns a read-only DerivedHandle.
func (d *DerivedFlow[R]) Use(ctx *goxrt.Context) *DerivedHandle[R] {
	read := func() R { return d.compute(ctx) }
	return &DerivedHandle[R]{
		Data: read(),
		sync: read,
	}
}

// Batch executes fn while batching all MarkDirty notifications on ctx into at most one patch.
func Batch(ctx *goxrt.Context, fn func()) {
	ctx.Batch(fn)
}

func cloneValue[S any](v S) S {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return v
	}
	cloned := cloneReflect(rv)
	return cloned.Interface().(S)
}

func cloneReflect(rv reflect.Value) reflect.Value {
	switch rv.Kind() {
	case reflect.Slice:
		if rv.IsNil() {
			return rv
		}
		out := reflect.MakeSlice(rv.Type(), rv.Len(), rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out.Index(i).Set(cloneReflect(rv.Index(i)))
		}
		return out

	case reflect.Map:
		if rv.IsNil() {
			return rv
		}
		out := reflect.MakeMapWithSize(rv.Type(), rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			out.SetMapIndex(iter.Key(), cloneReflect(iter.Value()))
		}
		return out

	case reflect.Array:
		out := reflect.New(rv.Type()).Elem()
		for i := 0; i < rv.Len(); i++ {
			out.Index(i).Set(cloneReflect(rv.Index(i)))
		}
		return out

	case reflect.Ptr:
		if rv.IsNil() {
			return rv
		}
		out := reflect.New(rv.Type().Elem())
		out.Elem().Set(cloneReflect(rv.Elem()))
		return out

	case reflect.Struct:
		out := reflect.New(rv.Type()).Elem()
		out.Set(rv)
		for i := 0; i < rv.NumField(); i++ {
			f := out.Field(i)
			if f.CanSet() {
				f.Set(cloneReflect(rv.Field(i)))
			}
		}
		return out

	default:
		return rv
	}
}
