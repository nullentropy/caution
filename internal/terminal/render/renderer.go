package render

import (
	"cmp"
	"encoding/binary"
	"log"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/wire"
)

const floatsPerInstance = gpu.InstanceFloats

const (
	modeRect     = 0
	modeShadow   = 1
	modeTextured = 2
	modeSolid    = 3
	modeGlyph    = 4
)

var (
	imgPlaceholder = gfx.RGBA(0.5, 0.55, 0.6, 0.08)
	imgErrorTint   = gfx.RGBA(0.9, 0.3, 0.3, 0.12)
)

type target struct {
	tex              gpu.Texture
	originX, originY float32
	viewW, viewH     float32
	devW, devH       int32
	flipY            float32
	pooled           *pooledLayer
	scissor          [4]int32
	scissored        bool
}

type layerState struct {
	t     target
	dirty []gfx.Rect
	fresh bool
	frame uint64

	blur      *pooledLayer
	blurSigma float32
	blurStale bool
}

type eraser interface{ Erase() bool }

type pooledLayer struct {
	tex      gpu.Texture
	key      layerKey
	bytes    int
	released uint64
}

const (
	layerIdleFrames = 60
	maxPoolBytes    = 64 << 20
)

type userProgram struct {
	pipe gpu.Pipeline
	used uint64
}

const maxUserProgs = 48

type shaderState struct {
	prog     *userProgram
	frag     string
	shape    uint32
	gen      uint32
	resolved bool
	content  bool
	blur     bool

	tex    gpu.Texture
	rows   int
	rev    uint32
	synced bool
	cut    bool
	slots  []dataSlot
	seen   uint64
}

type dataSlot struct {
	name             string
	lenName, rowName string
	row, n           int
	rev              uint32
}

const DataWidth = 1024

type Frame struct {
	ViewW, ViewH  float32
	DevW, DevH    int32
	Target        gpu.Texture
	Time          float32
	SkipUnpainted bool
}

type Renderer struct {
	Fonts  *text.Registry
	Shaper *text.Shaper
	Atlas  *text.Atlas
	Images *ImageStore

	Transparent bool

	dev       gpu.Device
	eraser    eraser
	prog      gpu.Pipeline
	tex       gpu.Texture
	cur       target
	bound     bool
	oversized bool
	failed    bool

	liveImages map[string]bool
	live       map[gfx.LiveSource]liveFrame

	data                 []float32
	count                int
	quads                text.Quads
	texRows              int
	lastDPR              float32
	time                 float32
	layerPool            map[layerKey][]*pooledLayer
	poolBytes            int
	frameNo              uint64
	userProgs            map[progKey]*userProgram
	progTick             uint64
	progGen              uint32
	shaders              map[*gfx.ShaderData]*shaderState
	dataBuf              []byte
	uniform              [4]float32
	lastViewW, lastViewH float32

	scene         *sceneFBO
	retained      *gfx.DisplayList
	plan          gfx.DamagePlan
	nextPlan      gfx.DamagePlan
	scissor       [4]int32
	layers        map[int]*layerState
	heldBytes     int
	viewRect      [1]gfx.Rect
	lastBg        gfx.Color
	lastBgSet     bool
	lastTarget    gpu.Texture
	lastTargetSet bool
	Frames        FrameCounts
}

type FrameResult struct {
	Painted   bool
	Rects     int
	Full      bool
	Oversized bool
	Stopped   bool
	Empty     bool
}

type FrameCounts struct {
	Full, Damage, Partial int
}

type sceneFBO struct {
	tex          gpu.Texture
	devW, devH   int32
	viewW, viewH float32
}

func New(dev gpu.Device) (*Renderer, error) {
	fonts := text.NewRegistry()
	r := &Renderer{
		Fonts:     fonts,
		Shaper:    text.NewShaper(fonts),
		Atlas:     text.NewAtlas(fonts),
		Images:    newImageStore(dev),
		dev:       dev,
		data:      make([]float32, 4096*floatsPerInstance),
		layerPool: make(map[layerKey][]*pooledLayer),
		userProgs: make(map[progKey]*userProgram),
		shaders:   make(map[*gfx.ShaderData]*shaderState),
		layers:    make(map[int]*layerState),
	}
	r.eraser, _ = dev.(eraser)
	prog, err := dev.NewPipeline(vertSrc, fragSrc, true)
	if err != nil {
		return nil, err
	}
	r.prog = prog
	r.texRows = r.Atlas.Rows()
	if r.tex, err = dev.NewTexture(text.AtlasSize, r.texRows, gpu.Linear, gpu.R8); err != nil {
		dev.DeletePipeline(prog)
		return nil, err
	}
	r.Atlas.OnReset = func() { r.flushBatch(r.cur, nil) }
	r.Atlas.OnGrow = r.Atlas.OnReset
	return r, nil
}

type restorer interface{ Restore() bool }

func (r *Renderer) Lost() bool { return r.dev.Lost() }

func (r *Renderer) Restore() bool {
	rd, ok := r.dev.(restorer)
	if !ok || !rd.Restore() {
		return false
	}
	// every gpu object died with the old context, so nothing is deleted
	prog, err := r.dev.NewPipeline(vertSrc, fragSrc, true)
	if err != nil {
		r.fail(err)
		return true
	}
	tex, err := r.dev.NewTexture(text.AtlasSize, r.Atlas.Rows(), gpu.Linear, gpu.R8)
	if err != nil {
		r.fail(err)
		return true
	}
	r.prog, r.tex, r.texRows = prog, tex, r.Atlas.Rows()
	r.failed = false
	r.count = 0
	r.Atlas.Reset()
	r.Images.evict()
	clear(r.layers)
	clear(r.layerPool)
	r.poolBytes, r.heldBytes = 0, 0
	clear(r.userProgs)
	clear(r.shaders)
	r.progGen++
	r.scene = nil
	r.retained = nil
	r.plan = gfx.DamagePlan{}
	r.lastBgSet = false
	r.lastTargetSet = false
	return true
}

func (r *Renderer) fail(err error) {
	if !r.failed {
		log.Printf("caution: %v, drawing stopped", err)
	}
	r.failed = true
}

func (r *Renderer) Render(dl *gfx.DisplayList, background gfx.Color, fr Frame) FrameResult {
	res := r.render(dl, r.backdrop(background), fr)
	res.Stopped = res.Stopped || r.failed
	return res
}

func (r *Renderer) render(dl *gfx.DisplayList, background gfx.Color, fr Frame) FrameResult {
	if r.dev.Lost() || r.failed {
		r.Images.discardUploads()
		return FrameResult{Stopped: true}
	}
	if fr.DevW <= 0 || fr.DevH <= 0 || fr.ViewW <= 0 || fr.ViewH <= 0 {
		return FrameResult{Empty: true}
	}
	if !r.fits(fr) {
		return FrameResult{Oversized: true}
	}
	r.time = fr.Time
	imagesChanged := r.Images.drainUploads()
	r.sweepImages(dl)
	r.pullLive(dl)
	dpr := float32(fr.DevW) / fr.ViewW
	dprChanged := dpr != r.lastDPR
	if dprChanged {
		if r.lastDPR != 0 {
			r.Atlas.Reset()
			r.dropLayers()
			r.clearLayerPool()
		}
		r.lastDPR = dpr
	}
	if fr.ViewW != r.lastViewW || fr.ViewH != r.lastViewH {
		if r.lastViewW != 0 {
			r.clearLayerPool()
		}
		r.lastViewW, r.lastViewH = fr.ViewW, fr.ViewH
	}
	view := gfx.R(0, 0, fr.ViewW, fr.ViewH)
	r.nextPlan.Plan(dl, view)
	var diff gfx.Diff
	if !dprChanged && !imagesChanged {
		diff = gfx.Compare(r.retained, dl, view, &r.nextPlan)
	}
	partial := diff.Partial && r.sceneMatches(fr) && r.lastBgSet && background == r.lastBg && r.canRepaint(background)

	r.trimLayerPool()
	r.syncShaders(dl)
	if !r.ensureScene(fr) {
		return FrameResult{Stopped: true}
	}
	r.retained = dl
	r.plan, r.nextPlan = r.nextPlan, r.plan
	r.lastBg, r.lastBgSet = background, true
	r.count = 0
	r.bound = false
	r.noteLayers(&diff)

	if partial {
		damage := diff.Rects
		r.Frames.Damage++
		if len(damage) == 0 && fr.SkipUnpainted && r.lastTargetSet && r.lastTarget == fr.Target {
			r.settleLayers()
			return FrameResult{}
		}
		r.repaint(damage, background, dpr)
		r.settleLayers()
		r.blit(fr)
		return FrameResult{Painted: len(damage) > 0, Rects: len(damage)}
	}

	r.Frames.Full++
	r.viewRect[0] = view
	r.prepare(-1, r.viewRect[:], dpr)
	scene := r.sceneTarget()
	r.bindTarget(scene)
	from, clear := coverOf(dl, r.plan.Layers, nil, pxBox{0, 0, scene.devW, scene.devH},
		float32(scene.devW)/scene.viewW, float32(scene.devH)/scene.viewH, background)
	a := clear.A
	r.dev.Clear(clear.R*a, clear.G*a, clear.B*a, a)
	r.paint(0, len(dl.Cmds), from, scene, nil, dpr)
	r.flushBatch(scene, nil)
	r.settleLayers()
	r.blit(fr)
	return FrameResult{Painted: true, Full: true}
}

func (r *Renderer) fits(fr Frame) bool {
	max := int32(r.dev.MaxTextureSize())
	if fr.DevW <= max && fr.DevH <= max {
		r.oversized = false
		return true
	}
	if !r.oversized {
		log.Printf("caution: %dx%d frame is past the GPU's %d px texture limit, not drawing", fr.DevW, fr.DevH, max)
	}
	r.oversized = true
	return false
}

func (r *Renderer) sceneMatches(fr Frame) bool {
	s := r.scene
	return s != nil && s.devW == fr.DevW && s.devH == fr.DevH &&
		s.viewW == fr.ViewW && s.viewH == fr.ViewH
}

func (r *Renderer) paint(lo, hi, firstVisible int, t target, region *gfx.Rect, dpr float32) {
	cmds := r.retained.Cmds
	for i := lo; i < hi; i++ {
		cmd := &cmds[i]
		switch cmd.Kind {
		case gfx.CmdLayerBegin:
			span, ok := r.plan.Layers[i]
			if !ok {
				continue
			}
			if st := r.layers[i]; st != nil && st.frame == r.frameNo && (region == nil || gfx.Overlaps(cmd.Rect, *region)) {
				if i < firstVisible {
					r.prepareCovered(&cmds[span.End])
				} else {
					r.flushBatch(t, nil)
					r.drawComposite(&cmds[span.End], st, t)
				}
			}
			i = span.End
		case gfx.CmdLayerEnd:
		default:
			if region != nil && !gfx.Overlaps(gfx.PaintedBounds(r.retained, cmd), *region) {
				continue
			}
			if i < firstVisible {
				r.prepareCovered(cmd)
			} else {
				r.emitCmd(cmd, t, dpr)
			}
		}
	}
}

func (r *Renderer) prepare(parent int, regions []gfx.Rect, dpr float32) {
	cmds := r.retained.Cmds
	for _, begin := range r.plan.Order {
		if r.plan.Layers[begin].Parent != parent {
			continue
		}
		for i := range regions {
			if gfx.Overlaps(cmds[begin].Rect, regions[i]) {
				r.update(begin, dpr)
				break
			}
		}
	}
}

func (r *Renderer) update(begin int, dpr float32) {
	st := r.layers[begin]
	if st != nil && st.frame == r.frameNo {
		return
	}
	rect := r.retained.Cmds[begin].Rect
	if st == nil {
		t, ok := r.acquireLayer(rect, dpr)
		if !ok {
			return
		}
		st = &layerState{t: t, fresh: true}
		r.layers[begin] = st
		r.heldBytes += t.pooled.bytes
	}
	st.frame = r.frameNo
	end := r.plan.Layers[begin].End
	dirty, fresh := st.dirty, st.fresh
	st.dirty, st.fresh = nil, false
	if !fresh && r.repaintLayer(st.t, begin, end, dirty, dpr) {
		st.blurStale = st.blurStale || len(dirty) > 0
		r.blurLayer(st, r.retained.ShaderOf(&r.retained.Cmds[end]).Blur)
		return
	}
	whole := [1]gfx.Rect{rect}
	r.prepare(begin, whole[:], dpr)
	r.bindTarget(st.t)
	r.dev.Clear(0, 0, 0, 0)
	r.paint(begin+1, end, begin+1, st.t, nil, dpr)
	r.flushBatch(st.t, nil)
	st.blurStale = true
	r.blurLayer(st, r.retained.ShaderOf(&r.retained.Cmds[end]).Blur)
}

func (r *Renderer) blurLayer(st *layerState, sigma float32) {
	if sigma <= 0 {
		r.dropBlur(st)
		return
	}
	if st.blur != nil && !st.blurStale && st.blurSigma == sigma {
		return
	}
	t := st.t
	out, ok := r.blur(t.tex, [4]float32{0, 0, 1, 1}, gfx.R(t.originX, t.originY, t.viewW, t.viewH), t.devW, t.devH, sigma, false)
	r.dropBlur(st)
	if !ok {
		return
	}
	st.blur, st.blurSigma, st.blurStale = out, sigma, false
	r.heldBytes += out.bytes
}

func (r *Renderer) blur(src gpu.Texture, uv [4]float32, area gfx.Rect, w, h int32, sigma float32, own bool) (*pooledLayer, bool) {
	devSigma := sigma * float32(w) / max(area.W, 1)
	down := 1
	for down < 32 && devSigma/float32(down) > blurLevelSigma {
		down *= 2
	}
	var scratch [8]*pooledLayer
	used := 0
	defer func() {
		for _, p := range scratch[:used] {
			r.releaseLayer(p)
		}
	}()
	pass := func(from gpu.Texture, fromUV [4]float32, w, h int32, frag string, set func(gpu.Pipeline)) (*pooledLayer, bool) {
		p, ok := r.scratchLayer(w, h)
		if !ok {
			return nil, false
		}
		to := target{
			tex: p.tex, originX: area.X, originY: area.Y,
			viewW: area.W, viewH: area.H, devW: w, devH: h,
			flipY: r.dev.FlipY(true), pooled: p,
		}
		up := r.userProgram(frag, nil, nil, true, false)
		if up == nil {
			r.releaseLayer(p)
			return nil, false
		}
		r.bindTarget(to)
		r.dev.Clear(0, 0, 0, 0)
		r.setQuadUniforms(up, area, fromUV, to)
		if set != nil {
			set(up.pipe)
		}
		r.dev.Draw(up.pipe, gpu.Textures{from}, nil, 1)
		return p, true
	}
	whole := [4]float32{0, 0, 1, 1}
	cur, curUV := src, uv
	if own && down == 1 {
		p, ok := pass(cur, curUV, w, h, passthroughFrag, nil)
		if !ok {
			return nil, false
		}
		scratch[used], used = p, used+1
		cur, curUV = p.tex, whole
	}
	for step := 1; step < down; step *= 2 {
		fw, fh := cur.Size()
		w, h = max(1, (w+1)/2), max(1, (h+1)/2)
		p, ok := pass(cur, curUV, w, h, halveFrag, func(p gpu.Pipeline) {
			r.set(p, "u_texel", 1/float32(fw), 1/float32(fh))
		})
		if !ok {
			return nil, false
		}
		scratch[used], used = p, used+1
		cur, curUV = p.tex, whole
	}
	levelSigma := max(devSigma/float32(down), 0.5)
	horiz, ok := pass(cur, curUV, w, h, blurFrag, func(p gpu.Pipeline) {
		r.set(p, "u_step", 1/float32(w), 0)
		r.set(p, "u_sigma", levelSigma)
	})
	if !ok {
		return nil, false
	}
	scratch[used], used = horiz, used+1
	return pass(horiz.tex, whole, w, h, blurFrag, func(p gpu.Pipeline) {
		r.set(p, "u_step", 0, 1/float32(h))
		r.set(p, "u_sigma", levelSigma)
	})
}

func (r *Renderer) drawBackdrop(cmd *gfx.Cmd, t target) {
	sigma := r.retained.StrokeOf(cmd).Blur
	if sigma <= 0 || cmd.Color.A <= 0 {
		return
	}
	box, ok := pixelsOf(t, gfx.Intersect(cmd.Rect, cmd.Clip))
	if !ok {
		return
	}
	sx, sy := float32(t.devW)/t.viewW, float32(t.devH)/t.viewH
	area := gfx.R(t.originX+float32(box.x0)/sx, t.originY+float32(box.y0)/sy,
		float32(box.x1-box.x0)/sx, float32(box.y1-box.y0)/sy)
	uv := [4]float32{
		float32(box.x0) / float32(t.devW), float32(box.y0) / float32(t.devH),
		float32(box.x1) / float32(t.devW), float32(box.y1) / float32(t.devH),
	}
	if t.flipY != r.dev.FlipY(true) {
		uv[1], uv[3] = 1-uv[1], 1-uv[3]
	}
	out, ok := r.blur(t.tex, uv, area, box.x1-box.x0, box.y1-box.y0, sigma, true)
	if !ok {
		return
	}
	rc := cmd.Rect
	r.bindTarget(t)
	r.inst(instance{rect: rc, radii: cmd.Radii, color: cmd.Color, mode: modeTextured, clip: cmd.Clip, clipR: cmd.ClipR, uv: [4]float32{
		(rc.X - area.X) / area.W, (rc.Y - area.Y) / area.H,
		(rc.X + rc.W - area.X) / area.W, (rc.Y + rc.H - area.Y) / area.H,
	}})
	r.flushBatch(t, out.tex)
	r.releaseLayer(out)
}

func (r *Renderer) dropBlur(st *layerState) {
	if st.blur == nil {
		return
	}
	r.heldBytes -= st.blur.bytes
	r.releaseLayer(st.blur)
	st.blur = nil
}

func (r *Renderer) scratchLayer(w, h int32) (*pooledLayer, bool) {
	key := layerKey{w, h}
	if list := r.layerPool[key]; len(list) > 0 {
		p := list[len(list)-1]
		r.layerPool[key] = list[:len(list)-1]
		r.poolBytes -= p.bytes
		return p, true
	}
	tex, err := r.dev.NewTexture(int(w), int(h), gpu.Linear, gpu.RGBA8)
	if err != nil {
		r.fail(err)
		return nil, false
	}
	return &pooledLayer{key: key, bytes: int(w) * int(h) * 4, tex: tex}, true
}

func (r *Renderer) repaintLayer(t target, begin, end int, dirty []gfx.Rect, dpr float32) bool {
	if len(dirty) == 0 {
		return true
	}
	if r.eraser == nil {
		return false
	}
	r.prepare(begin, dirty, dpr)
	for i := range dirty {
		sc, ok := r.scissorOf(t, dirty[i])
		if !ok {
			continue
		}
		t.scissor, t.scissored = sc, true
		r.bindTarget(t)
		if !r.eraser.Erase() {
			return false
		}
		r.paint(begin+1, end, begin+1, t, &dirty[i], dpr)
		r.flushBatch(t, nil)
	}
	return true
}

func (r *Renderer) scissorOf(t target, d gfx.Rect) ([4]int32, bool) {
	b, ok := pixelsOf(t, d)
	if !ok {
		return [4]int32{}, false
	}
	x0, y0, x1, y1 := b.x0, b.y0, b.x1, b.y1
	if t.flipY != r.dev.FlipY(false) {
		y0, y1 = t.devH-y1, t.devH-y0
	}
	return [4]int32{x0, y0, x1 - x0, y1 - y0}, true
}

func pixelsOf(t target, d gfx.Rect) (pxBox, bool) {
	sx, sy := float32(t.devW)/t.viewW, float32(t.devH)/t.viewH
	b := boxOf(d, t.originX, t.originY, sx, sy).intersect(pxBox{0, 0, t.devW, t.devH})
	return b, !b.empty()
}

func (r *Renderer) noteLayers(d *gfx.Diff) {
	if !d.Stable {
		r.dropLayers()
		return
	}
	for i := range d.Layers {
		l := &d.Layers[i]
		st := r.layers[l.Begin]
		switch {
		case st == nil:
		case l.Whole:
			r.dropLayer(l.Begin)
		default:
			st.dirty = l.Rects
		}
	}
}

func (r *Renderer) settleLayers() {
	for begin, st := range r.layers {
		if st.frame != r.frameNo && len(st.dirty) > 0 {
			r.dropLayer(begin)
		}
	}
	for r.heldBytes > maxPoolBytes {
		oldest := -1
		for begin, st := range r.layers {
			if st.frame == r.frameNo {
				continue
			}
			if oldest < 0 || st.frame < r.layers[oldest].frame {
				oldest = begin
			}
		}
		if oldest < 0 {
			break
		}
		r.dropLayer(oldest)
	}
	r.capLayerPool(maxPoolBytes - r.heldBytes)
}

func (r *Renderer) dropLayer(begin int) {
	st := r.layers[begin]
	r.dropBlur(st)
	r.heldBytes -= st.t.pooled.bytes
	r.releaseLayer(st.t.pooled)
	delete(r.layers, begin)
}

func (r *Renderer) dropLayers() {
	for begin := range r.layers {
		r.dropLayer(begin)
	}
}

func (r *Renderer) emitCmd(cmd *gfx.Cmd, t target, dpr float32) {
	switch cmd.Kind {
	case gfx.CmdRect:
		r.emitRect(cmd)
	case gfx.CmdShadow:
		r.emitShadow(cmd)
	case gfx.CmdText:
		r.emitText(cmd, dpr)
	case gfx.CmdShaderQuad:
		r.flushBatch(t, nil)
		r.drawShaderQuad(cmd, t)
	case gfx.CmdImage:
		r.drawImage(cmd, t)
	case gfx.CmdBackdrop:
		r.flushBatch(t, nil)
		r.drawBackdrop(cmd, t)
	}
}

func (r *Renderer) AnimationIsInvisible() bool {
	return r.retained != nil && r.retained.WantsAnimation() &&
		!r.retained.GeomAnimation && len(r.plan.Rects) == 0
}

func (r *Renderer) AnimationEvery() time.Duration {
	if r.retained == nil || r.retained.GeomAnimation {
		return 0
	}
	return time.Duration(float64(r.plan.Every) * float64(time.Second))
}

func (r *Renderer) RenderPartial(background gfx.Color, fr Frame) bool {
	if r.dev.Lost() || r.failed {
		return false
	}
	background = r.backdrop(background)
	dl := r.retained
	if dl == nil || r.scene == nil || len(r.plan.Rects) == 0 || dl.GeomAnimation {
		return false
	}
	if !r.sceneMatches(fr) || !r.canRepaint(background) {
		return false
	}
	if float32(fr.DevW)/fr.ViewW != r.lastDPR {
		return false
	}
	r.Frames.Partial++
	r.trimLayerPool()
	r.pullLive(dl)
	r.time = fr.Time
	r.count = 0
	r.bound = false
	for begin, st := range r.layers {
		st.dirty = r.plan.Layers[begin].Animated
	}
	r.repaint(r.plan.Rects, background, r.lastDPR)
	r.settleLayers()
	r.blit(fr)
	return true
}

func (r *Renderer) repaint(rects []gfx.Rect, background gfx.Color, dpr float32) {
	r.prepare(-1, rects, dpr)
	scene := r.sceneTarget()
	fill := gfx.R(-1, -1, scene.viewW+2, scene.viewH+2)
	sx, sy := float32(scene.devW)/scene.viewW, float32(scene.devH)/scene.viewH
	for i := range rects {
		sc, ok := r.scissorOf(scene, rects[i])
		if !ok {
			continue
		}
		box, _ := pixelsOf(scene, rects[i])
		from, clear := coverOf(r.retained, r.plan.Layers, &rects[i], box, sx, sy, background)
		t := scene
		t.scissor, t.scissored = sc, true
		r.bindTarget(t)
		if clear.A < 1 {
			r.eraser.Erase()
		}
		// this is a draw because clears in explicit APIs ignore the scissor
		if clear.A > 0 {
			r.inst(instance{rect: fill, color: clear, mode: modeSolid, clip: fill})
		}
		r.paint(0, len(r.retained.Cmds), from, t, &rects[i], dpr)
		r.flushBatch(t, nil)
	}
}

func (r *Renderer) backdrop(c gfx.Color) gfx.Color {
	if !r.Transparent {
		c.A = 1
	}
	return c
}

func (r *Renderer) canRepaint(background gfx.Color) bool {
	return background.A >= 1 || r.eraser != nil
}

func (r *Renderer) ensureScene(fr Frame) bool {
	s := r.scene
	if s != nil && s.devW == fr.DevW && s.devH == fr.DevH {
		s.viewW, s.viewH = fr.ViewW, fr.ViewH
		return true
	}
	if s != nil {
		r.dev.DeleteTexture(s.tex)
		r.scene = nil
	}
	tex, err := r.dev.NewTexture(int(fr.DevW), int(fr.DevH), gpu.Nearest, gpu.RGBA8)
	if err != nil {
		r.fail(err)
		return false
	}
	r.scene = &sceneFBO{tex: tex, devW: fr.DevW, devH: fr.DevH, viewW: fr.ViewW, viewH: fr.ViewH}
	return true
}

func (r *Renderer) sceneTarget() target {
	s := r.scene
	return target{tex: s.tex, viewW: s.viewW, viewH: s.viewH, devW: s.devW, devH: s.devH, flipY: r.dev.FlipY(false)}
}

// the whole scene is copied because the window's backbuffer is undefined after a swap
func (r *Renderer) blit(fr Frame) {
	r.lastTarget, r.lastTargetSet = fr.Target, true
	r.bound = false
	r.dev.SetScissor(nil)
	r.dev.SetTarget(fr.Target, int(fr.DevW), int(fr.DevH))
	r.dev.Copy(r.scene.tex)
}

func (r *Renderer) sweepImages(dl *gfx.DisplayList) {
	clear(r.liveImages)
	if r.liveImages == nil {
		r.liveImages = map[string]bool{}
	}
	if len(dl.Cmds) > 0 {
		for i := range dl.Images {
			if dl.Images[i].Live == nil {
				r.liveImages[dl.Images[i].Src] = true
			}
		}
	}
	r.Images.Sweep(r.liveImages)
}

type liveFrame struct {
	tex  gpu.Texture
	w, h int
}

func (r *Renderer) pullLive(dl *gfx.DisplayList) {
	clear(r.live)
	for i := range dl.Images {
		src := dl.Images[i].Live
		if src == nil {
			continue
		}
		if _, ok := r.live[src]; ok {
			continue
		}
		if r.live == nil {
			r.live = map[gfx.LiveSource]liveFrame{}
		}
		tex, w, h := src.Frame(r.dev)
		r.live[src] = liveFrame{tex, w, h}
	}
}

func (r *Renderer) drawImage(cmd *gfx.Cmd, t target) {
	if cmd.Rect.W <= 0 || cmd.Rect.H <= 0 || cmd.Clip.W <= 0 || cmd.Clip.H <= 0 {
		return
	}
	im := r.retained.ImageOf(cmd)
	if im.Live != nil {
		f := r.live[im.Live]
		if f.tex == nil || f.w <= 0 || f.h <= 0 {
			return
		}
		r.flushBatch(t, nil)
		quad, u0, v0, u1, v1 := fitImage(cmd.Rect, f.w, f.h, im.Fit)
		r.inst(instance{rect: quad, radii: cmd.Radii, color: gfx.White, mode: modeTextured, uv: [4]float32{u0, v0, u1, v1}, clip: cmd.Clip, clipR: cmd.ClipR})
		r.flushBatch(t, f.tex)
		return
	}
	img := r.Images.get(im.Src, false)
	if img.state != imgReady {
		tint := imgPlaceholder
		if img.state == imgError {
			tint = imgErrorTint
		}
		r.inst(instance{rect: cmd.Rect, radii: cmd.Radii, color: tint, mode: modeRect, clip: cmd.Clip, clipR: cmd.ClipR})
		return
	}
	r.flushBatch(t, nil)
	quad, u0, v0, u1, v1 := fitImage(cmd.Rect, img.w, img.h, im.Fit)
	r.inst(instance{rect: quad, radii: cmd.Radii, color: gfx.White, mode: modeTextured, uv: [4]float32{u0, v0, u1, v1}, clip: cmd.Clip, clipR: cmd.ClipR})
	r.flushBatch(t, img.tex)
}

func (r *Renderer) flushBatch(t target, tex gpu.Texture) {
	if r.count == 0 {
		return
	}
	if rows := r.Atlas.Rows(); rows != r.texRows {
		grown, err := r.dev.NewTexture(text.AtlasSize, rows, gpu.Linear, gpu.R8)
		if err != nil {
			r.fail(err)
			r.count = 0
			return
		}
		r.dev.DeleteTexture(r.tex)
		r.tex, r.texRows = grown, rows
		r.Atlas.DirtyUsed()
	}
	if y0, y1 := r.Atlas.TakeDirty(); y1 > y0 {
		const stride = text.AtlasSize
		if err := r.dev.WriteTexture(r.tex, y0, r.Atlas.Pix[y0*stride:y1*stride]); err != nil {
			r.fail(err)
		}
	}
	r.set(r.prog, "u_view", t.viewW, t.viewH)
	r.set(r.prog, "u_origin", t.originX, t.originY)
	r.set(r.prog, "u_flipY", t.flipY)
	if tex == nil {
		tex = r.tex
	}
	r.dev.Draw(r.prog, gpu.Textures{tex}, r.data[:r.count*floatsPerInstance], r.count)
	r.count = 0
}

func (r *Renderer) bindTarget(t target) {
	switch {
	case !r.bound || r.cur.tex != t.tex:
		r.dev.SetTarget(t.tex, int(t.devW), int(t.devH))
		r.setScissor(t)
	case r.cur.scissored != t.scissored || r.cur.scissor != t.scissor:
		r.setScissor(t)
	}
	r.cur, r.bound = t, true
}

// devices may keep the pointer, so it points at storage that changes only here
func (r *Renderer) setScissor(t target) {
	if !t.scissored {
		r.dev.SetScissor(nil)
		return
	}
	r.scissor = t.scissor
	r.dev.SetScissor(&r.scissor)
}

func (r *Renderer) acquireLayer(rect gfx.Rect, dpr float32) (target, bool) {
	limit := float64(r.dev.MaxTextureSize())
	devW := int32(math.Min(limit, math.Max(1, math.Round(float64(rect.W*dpr)))))
	devH := int32(math.Min(limit, math.Max(1, math.Round(float64(rect.H*dpr)))))
	pooled, ok := r.scratchLayer(devW, devH)
	if !ok {
		return target{}, false
	}
	return target{
		tex: pooled.tex, originX: rect.X, originY: rect.Y,
		viewW: rect.W, viewH: rect.H, devW: devW, devH: devH,
		flipY:  r.dev.FlipY(true),
		pooled: pooled,
	}, true
}

func (r *Renderer) releaseLayer(p *pooledLayer) {
	p.released = r.frameNo
	r.layerPool[p.key] = append(r.layerPool[p.key], p)
	r.poolBytes += p.bytes
}

func (r *Renderer) clearLayerPool() {
	for _, list := range r.layerPool {
		for _, p := range list {
			r.dev.DeleteTexture(p.tex)
		}
	}
	clear(r.layerPool)
	r.poolBytes = 0
}

func (r *Renderer) trimLayerPool() {
	r.frameNo++
	if r.poolBytes == 0 {
		return
	}
	for key, list := range r.layerPool {
		live := list[:0]
		for _, p := range list {
			if r.frameNo-p.released > layerIdleFrames {
				r.dev.DeleteTexture(p.tex)
				r.poolBytes -= p.bytes
			} else {
				live = append(live, p)
			}
		}
		if len(live) == 0 {
			delete(r.layerPool, key)
			continue
		}
		r.layerPool[key] = live
	}
}

func (r *Renderer) capLayerPool(limit int) {
	if r.poolBytes <= max(limit, 0) {
		return
	}
	var kept []*pooledLayer
	for _, list := range r.layerPool {
		kept = append(kept, list...)
	}
	slices.SortFunc(kept, func(a, b *pooledLayer) int { return cmp.Compare(a.released, b.released) })
	for _, p := range kept {
		if r.poolBytes <= max(limit, 0) {
			break
		}
		list := r.layerPool[p.key]
		r.layerPool[p.key] = slices.DeleteFunc(list, func(q *pooledLayer) bool { return q == p })
		r.dev.DeleteTexture(p.tex)
		r.poolBytes -= p.bytes
	}
}

func (r *Renderer) drawComposite(cmd *gfx.Cmd, st *layerState, parent target) {
	sh := r.retained.ShaderOf(cmd)
	blur := sh.Blur > 0
	up := r.program(sh, r.shaders[sh.Data], true, blur)
	if up == nil {
		blur = false
		up = r.userProgram(passthroughFrag, nil, nil, true, false)
	}
	if up == nil {
		return
	}
	r.bindTarget(parent)
	r.setQuadUniforms(up, cmd.Rect, [4]float32{0, 0, 1, 1}, parent)
	r.set(up.pipe, "u_res", cmd.Rect.W, cmd.Rect.H)
	r.set(up.pipe, "u_fxBleed", sh.Bleed)
	r.setCustomUniforms(up, sh.Uniforms)
	tex := gpu.Textures{st.t.pooled.tex}
	if blur {
		tex[1] = st.t.pooled.tex
		if st.blur != nil {
			tex[1] = st.blur.tex
		}
	}
	r.dev.Draw(up.pipe, tex, nil, 1)
}

func (r *Renderer) drawShaderQuad(cmd *gfx.Cmd, t target) {
	sh := r.retained.ShaderOf(cmd)
	st := r.shaders[sh.Data]
	up := r.program(sh, st, false, false)
	if up == nil {
		return
	}
	var data gpu.Texture
	if sh.Data != nil && len(sh.Data.Arrays) > 0 {
		if st == nil || st.tex == nil {
			return
		}
		data = st.tex
		for i := range st.slots {
			a := &st.slots[i]
			r.set(up.pipe, a.lenName, float32(a.n))
			r.set(up.pipe, a.rowName, float32(a.row))
		}
	}
	r.setQuadUniforms(up, cmd.Rect, sh.UV, t)
	r.set(up.pipe, "u_res", cmd.Rect.W, cmd.Rect.H)
	r.setCustomUniforms(up, sh.Uniforms)
	if sh.Clock != nil {
		r.set(up.pipe, "u_clock", sh.Clock.Advance(r.time, sh.Uniforms[wire.URate], sh.Uniforms[wire.URateEase]))
	}
	r.dev.Draw(up.pipe, gpu.Textures{data}, nil, 1)
}

func (r *Renderer) setQuadUniforms(up *userProgram, rect gfx.Rect, uv [4]float32, t target) {
	p := up.pipe
	r.set(p, "u_rect", rect.X, rect.Y, rect.W, rect.H)
	r.set(p, "u_uvrect", uv[0], uv[1], uv[2], uv[3])
	r.set(p, "u_view", t.viewW, t.viewH)
	r.set(p, "u_origin", t.originX, t.originY)
	r.set(p, "u_flipY", t.flipY)
	r.set(p, "u_time", r.time)
}

func (r *Renderer) set(p gpu.Pipeline, name string, v ...float32) {
	n := copy(r.uniform[:], v)
	p.Set(name, r.uniform[:n]...)
}

func (r *Renderer) setCustomUniforms(up *userProgram, uniforms map[string]float32) {
	for k, v := range uniforms {
		r.set(up.pipe, k, v)
	}
}

func uniformNames(uniforms map[string]float32) []string {
	if len(uniforms) == 0 {
		return nil
	}
	names := make([]string, 0, len(uniforms))
	for k := range uniforms {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

type layerKey struct{ w, h int32 }

type progKey struct {
	content, blur       bool
	names, arrays, frag string
}

func uniformSig(uniforms map[string]float32) string {
	switch len(uniforms) {
	case 0:
		return ""
	case 1:
		for k := range uniforms {
			return k
		}
	}
	return strings.Join(uniformNames(uniforms), ",")
}

func arrayNames(d *gfx.ShaderData) []string {
	if d == nil || len(d.Arrays) == 0 {
		return nil
	}
	names := make([]string, len(d.Arrays))
	for i := range d.Arrays {
		names[i] = d.Arrays[i].Name
	}
	return names
}

func (r *Renderer) program(sh *gfx.ShaderRef, st *shaderState, content, blur bool) *userProgram {
	if st == nil {
		return r.userProgram(sh.Frag, sh.Uniforms, arrayNames(sh.Data), content, blur)
	}
	if st.resolved && st.gen == r.progGen && st.shape == sh.Data.Shape && st.content == content && st.blur == blur && st.frag == sh.Frag {
		if st.prog != nil {
			r.progTick++
			st.prog.used = r.progTick
		}
		return st.prog
	}
	st.prog = r.userProgram(sh.Frag, sh.Uniforms, arrayNames(sh.Data), content, blur)
	st.resolved, st.gen, st.shape, st.content, st.blur, st.frag = true, r.progGen, sh.Data.Shape, content, blur, sh.Frag
	return st.prog
}

func (r *Renderer) userProgram(frag string, uniforms map[string]float32, arrays []string, withContent, blur bool) *userProgram {
	key := progKey{content: withContent, blur: blur, names: uniformSig(uniforms), arrays: strings.Join(arrays, ","), frag: frag}
	r.progTick++
	if up, ok := r.userProgs[key]; ok {
		if up != nil {
			up.used = r.progTick
		}
		return up
	}
	if len(r.userProgs) >= maxUserProgs {
		oldestKey, oldest := progKey{}, uint64(math.MaxUint64)
		for k, p := range r.userProgs {
			t := uint64(0)
			if p != nil {
				t = p.used
			}
			if t < oldest {
				oldest, oldestKey = t, k
			}
		}
		if old := r.userProgs[oldestKey]; old != nil {
			r.dev.DeletePipeline(old.pipe)
		}
		delete(r.userProgs, oldestKey)
		r.progGen++
	}
	var up *userProgram
	pipe, err := r.dev.NewPipeline(quadVertSrc, wrapUserFrag(frag, uniformNames(uniforms), arrays, withContent, blur), false)
	if err != nil {
		log.Println("caution: custom shader failed to compile:", err)
	} else {
		up = &userProgram{pipe: pipe, used: r.progTick}
	}
	r.userProgs[key] = up
	return up
}

func (r *Renderer) syncShaders(dl *gfx.DisplayList) {
	live := 0
	if len(dl.Cmds) > 0 {
		for i := range dl.Shaders {
			d := dl.Shaders[i].Data
			if d == nil {
				continue
			}
			st := r.shaders[d]
			if st == nil {
				st = &shaderState{}
				r.shaders[d] = st
			}
			if st.seen == r.frameNo {
				continue
			}
			st.seen = r.frameNo
			live++
			if len(d.Arrays) > 0 && (!st.synced || st.rev != d.Rev) {
				r.uploadArrays(st, d)
			}
		}
	}
	if live == len(r.shaders) {
		return
	}
	for d, st := range r.shaders {
		if r.frameNo-st.seen > layerIdleFrames {
			if st.tex != nil {
				r.dev.DeleteTexture(st.tex)
			}
			delete(r.shaders, d)
		}
	}
}

func (r *Renderer) uploadArrays(st *shaderState, d *gfx.ShaderData) {
	st.synced, st.rev = true, d.Rev
	limit := r.dev.MaxTextureSize()
	if limit < DataWidth {
		return
	}
	if len(st.slots) != len(d.Arrays) {
		st.slots = make([]dataSlot, len(d.Arrays))
	}
	rows := 0
	for i := range d.Arrays {
		a, slot := &d.Arrays[i], &st.slots[i]
		n := len(a.Values)
		need := (n + DataWidth - 1) / DataWidth
		if rows+need > limit {
			need = limit - rows
			n = need * DataWidth
			if !st.cut {
				st.cut = true
				log.Printf("caution: shader array %s is cut to %d of %d values, the data texture is full", a.Name, n, len(a.Values))
			}
		}
		if slot.name != a.Name {
			*slot = dataSlot{name: a.Name, lenName: a.Name + "_n", rowName: a.Name + "_r", row: -1}
		}
		if slot.row != rows || slot.n != n {
			slot.row, slot.n, slot.rev = rows, n, a.Rev-1
		}
		rows += need
	}
	rows = max(rows, 1)
	if st.tex == nil || rows != st.rows {
		if st.tex != nil {
			r.dev.DeleteTexture(st.tex)
			st.tex = nil
		}
		tex, err := r.dev.NewTexture(DataWidth, rows, gpu.Nearest, gpu.RGBA8)
		if err != nil {
			log.Printf("caution: no texture for a shader's arrays: %v", err)
			return
		}
		st.tex, st.rows = tex, rows
		for i := range st.slots {
			st.slots[i].rev = d.Arrays[i].Rev - 1
		}
	}
	for i := range d.Arrays {
		a, slot := &d.Arrays[i], &st.slots[i]
		if slot.rev == a.Rev {
			continue
		}
		slot.rev = a.Rev
		size := (slot.n + DataWidth - 1) / DataWidth * DataWidth * 4
		if size == 0 {
			continue
		}
		if cap(r.dataBuf) < size {
			r.dataBuf = make([]byte, size)
		}
		buf := r.dataBuf[:size]
		for j, v := range a.Values[:slot.n] {
			binary.LittleEndian.PutUint32(buf[j*4:], math.Float32bits(v))
		}
		clear(buf[slot.n*4:])
		if err := r.dev.WriteTexture(st.tex, slot.row, buf); err != nil {
			log.Printf("caution: shader array %s was not uploaded: %v", a.Name, err)
		}
	}
}

func (r *Renderer) emitRect(cmd *gfx.Cmd) {
	if cmd.Rect.W <= 0 || cmd.Rect.H <= 0 || cmd.Clip.W <= 0 || cmd.Clip.H <= 0 {
		return
	}
	if cmd.Crisp {
		r.inst(instance{rect: cmd.Rect, color: cmd.Color, mode: modeSolid, clip: cmd.Clip, clipR: cmd.ClipR})
		return
	}
	st := r.retained.StrokeOf(cmd)
	r.inst(instance{rect: cmd.Rect, radii: cmd.Radii, color: cmd.Color, border: st.Border, borderWidth: st.Width, mode: modeRect, clip: cmd.Clip, clipR: cmd.ClipR})
}

func (r *Renderer) emitShadow(cmd *gfx.Cmd) {
	if cmd.Rect.W <= 0 || cmd.Rect.H <= 0 || cmd.Clip.W <= 0 || cmd.Clip.H <= 0 {
		return
	}
	r.inst(instance{rect: cmd.Rect, radii: cmd.Radii, color: cmd.Color, mode: modeShadow, blur: r.retained.StrokeOf(cmd).Blur, clip: cmd.Clip, clipR: cmd.ClipR})
}

func (r *Renderer) emitText(cmd *gfx.Cmd, dpr float32) {
	if cmd.Clip.W <= 0 || cmd.Clip.H <= 0 {
		return
	}
	tr := r.retained.TextOf(cmd)
	run := r.Shaper.Shape(tr.Font, dpr, tr.Text)
	baseline := tr.Y + run.Ascent
	penY := float32(math.Round(float64(baseline * dpr)))
	epoch := r.Atlas.Epoch()
	q := run.Quads
	if q == nil || q.X != tr.X || q.DPR != dpr || q.Epoch != epoch {
		q = r.placeQuads(run, tr, dpr)
	}
	rows := float32(r.Atlas.Rows())
	for i := range q.Items {
		g := &q.Items[i]
		r.inst(instance{
			rect:  gfx.Rect{X: g.X, Y: (penY + float32(g.BY)) / dpr, W: float32(g.W) / dpr, H: float32(g.H) / dpr},
			color: cmd.Color, mode: modeGlyph, clip: cmd.Clip, clipR: cmd.ClipR,
			uv: [4]float32{
				float32(g.X0) / text.AtlasSize, float32(g.Y0) / rows,
				float32(g.X0+g.W) / text.AtlasSize, float32(g.Y0+g.H) / rows,
			},
		})
	}
}

func (r *Renderer) placeQuads(run *text.Run, tr *gfx.TextRun, dpr float32) *text.Quads {
	q := &r.quads
	if len(run.Glyphs) <= text.QuadRunMax {
		if run.Quads == nil {
			run.Quads = &text.Quads{Items: make([]text.Quad, 0, len(run.Glyphs))}
		}
		q = run.Quads
	}
	for range 2 {
		q.Items = q.Items[:0]
		reset := false
		for _, g := range run.Glyphs {
			xDev := (tr.X + g.X) * dpr
			penX := float32(math.Floor(float64(xDev)))
			phase := int(math.Round(float64(xDev-penX) * text.Phases))
			if phase >= text.Phases {
				penX++
				phase = 0
			}
			epoch := r.Atlas.Epoch()
			glyph := r.Atlas.Get(g.Face, r.Shaper.Size(tr.Font), dpr, g.GID, phase)
			if r.Atlas.Epoch() != epoch {
				q.Items, reset = q.Items[:0], true
			}
			if glyph == nil {
				continue
			}
			q.Items = append(q.Items, text.Quad{
				X:  (penX + float32(glyph.BX)) / dpr,
				BY: int16(glyph.BY),
				X0: uint16(glyph.X0), Y0: uint16(glyph.Y0), W: uint16(glyph.W), H: uint16(glyph.H),
			})
		}
		if !reset {
			break
		}
	}
	q.X, q.DPR, q.Epoch = tr.X, dpr, r.Atlas.Epoch()
	return q
}

type instance struct {
	rect        gfx.Rect
	radii       gfx.Corners
	color       gfx.Color
	border      gfx.Color
	borderWidth float32
	mode        int
	blur        float32
	uv          [4]float32
	clip        gfx.Rect
	clipR       float32
}

func (r *Renderer) inst(in instance) {
	if (r.count+1)*floatsPerInstance > len(r.data) {
		grown := make([]float32, len(r.data)*2)
		copy(grown, r.data)
		r.data = grown
	}
	d := r.data
	o := r.count * floatsPerInstance
	d[o+0], d[o+1], d[o+2], d[o+3] = in.rect.X, in.rect.Y, in.rect.W, in.rect.H
	d[o+4], d[o+5], d[o+6], d[o+7] = in.radii.TL, in.radii.TR, in.radii.BR, in.radii.BL
	d[o+8], d[o+9], d[o+10], d[o+11] = in.color.R, in.color.G, in.color.B, in.color.A
	d[o+12], d[o+13], d[o+14], d[o+15] = in.border.R, in.border.G, in.border.B, in.border.A
	d[o+16], d[o+17], d[o+18], d[o+19] = in.borderWidth, float32(in.mode), in.blur, in.clipR
	d[o+20], d[o+21], d[o+22], d[o+23] = in.uv[0], in.uv[1], in.uv[2], in.uv[3]
	d[o+24], d[o+25], d[o+26], d[o+27] = in.clip.X, in.clip.Y, in.clip.W, in.clip.H
	r.count++
}

const TrimAfter = 5 * time.Second

func (r *Renderer) Held() int { return r.heldBytes + r.poolBytes }

func (r *Renderer) Trim() {
	r.dropLayers()
	r.clearLayerPool()
}

func (r *Renderer) Release() {
	r.Trim()
	if r.scene != nil {
		r.dev.DeleteTexture(r.scene.tex)
		r.scene = nil
	}
	r.retained = nil
	r.plan = gfx.DamagePlan{}
	r.lastBgSet = false
	r.lastTargetSet = false
}

func (r *Renderer) PoolSizes() (pooledLayers, pooledBytes, userPrograms int) {
	for _, ls := range r.layerPool {
		pooledLayers += len(ls)
	}
	return pooledLayers, r.poolBytes, len(r.userProgs)
}
