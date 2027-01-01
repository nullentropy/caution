package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nullentropy/caution"
	"github.com/nullentropy/caution/dev"
	"github.com/nullentropy/caution/native"
)

//go:embed assets/Lucide.ttf
var iconFont []byte

const (
	icLayers = "\ue529"
	icFolder = "\ue0d7"
	icZap    = "\ue1b4"
	icSend   = "\ue152"
)

var themes = map[string]map[string]string{
	"Midnight": {
		"bg": "#111317", "ink": "#e6e8ec", "inkDim": "#a0a6b1", "inkFaint": "#6c7380",
		"panel": "#1a1d23", "panelAlt": "#16191e", "panelInset": "#0e1013",
		"edge": "#2b3039", "edgeSoft": "#242830", "titlebar": "#16191e",
		"control": "#232730", "controlEdge": "#363c48", "accent": "#5b8cff",
		"good": "#3ecf8e", "chip": "#232730",
	},
	"Violet": {
		"bg": "#13111a", "ink": "#ebe8f4", "inkDim": "#a59fbc", "inkFaint": "#6f6987",
		"panel": "#1d1a27", "panelAlt": "#181622", "panelInset": "#100e16",
		"edge": "#322d42", "edgeSoft": "#29253a", "titlebar": "#181622",
		"control": "#262234", "controlEdge": "#3d3752", "accent": "#9b7bff",
		"good": "#3ecf8e", "chip": "#29253a",
	},
	"Light": {
		"bg": "#eef0f3", "ink": "#1a1d23", "inkDim": "#545c69", "inkFaint": "#8a919c",
		"panel": "#ffffff", "panelAlt": "#f7f8fa", "panelInset": "#f0f2f5",
		"edge": "#d6dae1", "edgeSoft": "#e4e7ec", "titlebar": "#f7f8fa",
		"control": "#f2f3f6", "controlEdge": "#c9ced7", "accent": "#2f6bff",
		"good": "#169c63", "chip": "#eceef2",
	},
}

var themeNames = []string{"Midnight", "Violet", "Light"}

const fadeFrag = `
vec4 effect(vec2 uv) {
  float y = uv.y * u_res.y;
  float f = smoothstep(0.0, 18.0, y) * smoothstep(0.0, 18.0, u_res.y - y);
  return src(uv) * f;
}`

const torusFrag = `
float sdTorus(vec3 p, vec2 t) {
  vec2 q = vec2(length(p.xz) - t.x, p.y);
  return length(q) - t.y;
}
vec3 rot(vec3 p) {
  float ca = cos(u_time * 0.6 * u_speed), sa = sin(u_time * 0.6 * u_speed);
  float cb = cos(u_time * 0.37 * u_speed), sb = sin(u_time * 0.37 * u_speed);
  p.xz = mat2(ca, -sa, sa, ca) * p.xz;
  p.xy = mat2(cb, -sb, sb, cb) * p.xy;
  return p;
}
float map(vec3 p) { return sdTorus(rot(p), vec2(0.82, 0.34)); }
vec4 effect(vec2 uv) {
  vec2 sc = uv * 2.0 - 1.0;
  sc.x *= u_res.x / u_res.y;
  sc.y = -sc.y;
  vec3 ro = vec3(0.0, 0.0, -3.1);
  vec3 rd = normalize(vec3(sc, 1.7));
  float t = 0.0;
  float d = 1e9;
  for (int i = 0; i < 72; i++) {
    d = map(ro + rd * t);
    if (d < 0.001 || t > 7.0) break;
    t += d;
  }
  vec3 col = vec3(u_bgR, u_bgG, u_bgB);
  if (d < 0.01) {
    vec3 p = ro + rd * t;
    vec2 e = vec2(0.0025, 0.0);
    vec3 n = normalize(vec3(map(p + e.xyy) - map(p - e.xyy),
                            map(p + e.yxy) - map(p - e.yxy),
                            map(p + e.yyx) - map(p - e.yyx)));
    vec3 l = normalize(vec3(0.5, 0.8, -0.6));
    float dif = clamp(dot(n, l), 0.0, 1.0);
    float spe = pow(clamp(dot(reflect(-l, n), -rd), 0.0, 1.0), 24.0);
    col = vec3(0.36, 0.55, 1.0) * (0.12 + 0.88 * dif) + spe * 0.5;
  }
  return vec4(col, 1.0);
}`

func main() {
	nativeFlag := flag.Bool("native", false, "open as a native desktop window (in-process, no port) instead of serving HTTP")
	addr := flag.String("addr", ":8787", `listen address - ":8787" or "unix:/path/to.sock"`)
	shot := flag.String("shot", "", "native mode: render offscreen to this PNG and exit")
	clicks := flag.String("clicks", "", `native mode: synthetic clicks for -shot, "x,y@ms;..."`)
	console := flag.Bool("console", false, "serve the glowing console scene: Effect bleed and blur, and a whole-window filter over a dialog")
	flag.Parse()
	mountFn := caution.MountFunc(mount)
	if *console {
		mountFn = consoleMount
	}

	dev.ServeClient("")

	avatar := makeAvatar()
	http.HandleFunc("/assets/avatar.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(avatar)
	})
	for name, wav := range makeTones() {
		http.HandleFunc("/assets/sfx/"+name+".wav", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "audio/wav")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			_, _ = w.Write(wav)
		})
	}

	http.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		u := r.URL.Query().Get("u")
		if u == "" {
			u = "demo"
		}
		http.SetCookie(w, &http.Cookie{Name: "user", Value: u, Path: "/", HttpOnly: true})
		http.Redirect(w, r, "/", http.StatusFound)
	})

	opts := caution.Options{
		Authorize: func(r *http.Request) (any, error) {
			if c, err := r.Cookie("user"); err == nil && c.Value != "" {
				return c.Value, nil
			}
			return "anonymous", nil
		},
	}

	if *nativeFlag || native.InBundle() {
		if err := native.Run(mountFn, native.Options{
			Title: "caution demo", Serve: opts,
			Shot: *shot, SettleMs: 2500, Clicks: *clicks,
		}); err != nil {
			log.Fatal(err)
		}
		return
	}

	log.Fatal(caution.ServeOpts(*addr, mountFn, opts))
}

func makeAvatar() []byte {
	const size = 128
	center := float64(size) / 2
	top := [3]float64{0x5b, 0x8c, 0xff}
	bottom := [3]float64{0x9b, 0x7b, 0xff}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		f := float64(y) / size
		c := color.NRGBA{A: 0xff}
		c.R = uint8(top[0]*(1-f) + bottom[0]*f)
		c.G = uint8(top[1]*(1-f) + bottom[1]*f)
		c.B = uint8(top[2]*(1-f) + bottom[2]*f)
		for x := range size {
			d := math.Hypot(float64(x)+0.5-center, float64(y)+0.5-center)
			switch {
			case d > center:
				continue
			case math.Hypot(float64(x)+0.5-center, float64(y)+0.5-center*0.78) < size*0.17,
				d < center && math.Hypot(float64(x)+0.5-center, float64(y)+0.5-size*1.02) < size*0.4:
				img.SetNRGBA(x, y, color.NRGBA{R: 0xf4, G: 0xf6, B: 0xff, A: 0xff})
			default:
				img.SetNRGBA(x, y, c)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func makeTones() map[string][]byte {
	tone := func(hz float64, ms int) []byte {
		const rate = 48000
		n := rate * ms / 1000
		var pcm bytes.Buffer
		for i := range n {
			t := float64(i) / rate
			env := math.Exp(-t*18) * math.Min(1, float64(i)/200)
			binary.Write(&pcm, binary.LittleEndian, int16(math.Sin(2*math.Pi*hz*t)*env*9000))
		}
		var out bytes.Buffer
		out.WriteString("RIFF")
		binary.Write(&out, binary.LittleEndian, uint32(36+pcm.Len()))
		out.WriteString("WAVEfmt ")
		for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
			binary.Write(&out, binary.LittleEndian, v)
		}
		out.WriteString("data")
		binary.Write(&out, binary.LittleEndian, uint32(pcm.Len()))
		out.Write(pcm.Bytes())
		return out.Bytes()
	}
	return map[string][]byte{
		"press":  tone(880, 60),
		"toggle": tone(1320, 70),
		"select": tone(660, 80),
		"open":   tone(523, 90),
		"close":  tone(392, 90),
		"ding":   tone(1046, 320),
	}
}

var px = caution.Px

func shaderBg(theme map[string]string, u map[string]float64) map[string]float64 {
	if u == nil {
		u = map[string]float64{}
	}
	var r, g, b uint8
	fmt.Sscanf(theme["panelInset"], "#%02x%02x%02x", &r, &g, &b)
	u["u_bgR"], u["u_bgG"], u["u_bgB"] = float64(r)/255, float64(g)/255, float64(b)/255
	return u
}

func icon(glyph string, size float64, ink string) *caution.LabelNode {
	return caution.Label(glyph).Font("Lucide").FontSize(size).Color(ink)
}

func card() *caution.PanelNode {
	return caution.Panel().Bg("$panel").Radius(12).Border("$edgeSoft", 1)
}

func section(title string, body caution.Node) *caution.StackNode {
	return caution.VStack().Gap(8).Kids(
		caution.Label(strings.ToUpper(title)).FontSize(11).Weight(600).Color("$inkFaint"),
		body,
	)
}

func dim(text string) *caution.LabelNode { return caution.Label(text).FontSize(12).Color("$inkDim") }

type chip struct {
	box  *caution.PanelNode
	text *caution.LabelNode
}

func newChip(text string) chip {
	c := chip{text: caution.Label(text).FontSize(11).Weight(600).Color("$inkDim").
		Anchor(caution.A{CenterX: px(0), CenterY: px(0)})}
	c.box = caution.Panel().Height(20).Radius(10).Bg("$chip").Kids(c.text)
	c.set(text)
	return c
}

func (c chip) set(text string) {
	w, _ := caution.MeasureText(text, 11, caution.TextOpts{Weight: 600})
	c.text.SetText(text)
	c.box.Width(math.Ceil(w) + 16)
}

func cardHeader(glyph, title string, extra caution.Node, right ...caution.Node) *caution.PanelNode {
	head := caution.HStack().Gap(10).Align(caution.AlignCenter).
		Anchor(caution.A{Left: px(16), CenterY: px(0)}).
		Kids(icon(glyph, 15, "$inkDim"), caution.Label(title).FontSize(14).Weight(600))
	if extra != nil {
		head.Add(extra)
	}
	return caution.Panel().Dock("top").Height(52).Kids(
		head,
		caution.HStack().Gap(8).Align(caution.AlignCenter).
			Anchor(caution.A{Right: px(12), CenterY: px(0)}).Kids(right...),
	)
}

func rule(side caution.DockSide) *caution.PanelNode {
	return caution.Panel().Dock(side).Height(1).Bg("$edgeSoft")
}

func kbd(keys string) *caution.PanelNode {
	w, _ := caution.MeasureText(keys, 11, caution.TextOpts{})
	return caution.Panel().Width(math.Ceil(w)+12).Height(18).Radius(4).Bg("$panel").Border("$edge", 1).Kids(
		caution.Label(keys).FontSize(11).Color("$inkDim").Anchor(caution.A{CenterX: px(0), CenterY: px(0)}))
}

func stat(value *caution.LabelNode, label string) *caution.StackNode {
	return caution.VStack().Gap(1).Kids(
		value.FontSize(18).Weight(650),
		caution.Label(label).FontSize(11).Color("$inkFaint"),
	)
}

func mount(s *caution.Session) caution.Node {
	count := 0
	auto := false
	events := 0
	rowN := 0
	start := time.Now()
	who, _ := s.Identity().(string)

	s.SetTitle(fmt.Sprintf("caution demo - %s", who))
	s.AddFontData("Lucide", iconFont)
	s.SetTheme(themes[themeNames[0]])

	sfx := map[string]string{}
	var srcs []string
	for _, tok := range []string{"press", "toggle", "select", "open", "close"} {
		sfx[tok] = "/assets/sfx/" + tok + ".wav"
		srcs = append(srcs, sfx[tok])
	}
	const ding = "/assets/sfx/ding.wav"
	s.PreloadSounds(append(srcs, ding)...)
	soundsOn := false
	var soundsBox *caution.CheckboxNode
	var installMenu func()
	setSounds := func(on bool) {
		events++
		soundsOn = on
		if on {
			s.SetSounds(sfx)
		} else {
			s.SetSounds(nil)
		}
		soundsBox.SetChecked(on)
		installMenu()
	}

	rowsStat := caution.Label("0")
	eventsStat := caution.Label("0")
	uptimeStat := caution.Label("0:00")

	counter := caution.Label("0").FontSize(34).Weight(650).
		Anchor(caution.A{Left: px(16), Top: px(10)})
	dec := caution.Button("−")
	inc := caution.Button("+").Primary()
	autoBox := caution.Checkbox("Count up every second", false).
		Tip("The server pushes the new value; nothing is clicked").
		Anchor(caution.A{Left: px(16), Bottom: px(14)})
	counterCard := card().Height(146).Kids(
		counter,
		dim("Each click is a round trip to the Go server, which sends a patch back.").Wrap().Selectable().
			Anchor(caution.A{Left: px(16), Top: px(58), Right: px(16)}),
		caution.HStack().Gap(8).Anchor(caution.A{Right: px(16), Top: px(14)}).Kids(dec, inc),
		autoBox,
	)

	prefixField := caution.TextField("row").Placeholder("Enter commits").Secret()
	mirror := caution.Label(`server sees "row"`).FontSize(12).Mono().Color("$inkDim").Selectable().Span(2)
	inputCard := card().Height(98).Kids(
		caution.Grid([]caution.GridCol{{Align: caution.AlignEnd}, {Grow: 1, Align: caution.AlignStretch}}).
			ColGap(12).RowGap(12).
			Anchor(caution.A{Left: px(16), Top: px(16), Right: px(16)}).
			Kids(dim("Row prefix"), prefixField, mirror),
	)

	torus := caution.Shader(caution.FX{
		Frag: torusFrag, Animate: true, Uniforms: shaderBg(themes[themeNames[0]], map[string]float64{"u_speed": 1}),
	}).Anchor(caution.A{Left: px(1), Top: px(1), Right: px(1), Bottom: px(52)})
	speedBar := caution.Progress(1.0 / 3).Width(64).
		Anchor(caution.A{Right: px(16), Bottom: px(23)})
	frost := caution.Panel().BackdropBlur(12).Bg("#ffffff1a").Border("#ffffff33", 1).Radius(10).
		Width(132).Height(58).Anchor(caution.A{Right: px(14), Top: px(14)}).Kids(
		caution.Label("Frosted").FontSize(13).Weight(600).Anchor(caution.A{Left: px(12), Top: px(10)}),
		caution.Label("BackdropBlur(12)").FontSize(11).Mono().Color("$inkDim").Anchor(caution.A{Left: px(12), Top: px(32)}),
	)
	shaderCard := card().Height(206).Clips().Kids(
		torus,
		frost,
		caution.Panel().Height(1).Bg("$edgeSoft").Anchor(caution.A{Left: px(0), Right: px(0), Bottom: px(51)}),
		caution.Slider(0, 3, 1).Tip("Spin speed, sent to the shader as the u_speed uniform").
			OnSlide(func(v float64) {
				events++
				torus.SetUniform("u_speed", v)
				speedBar.SetValue(v / 3)
			}).
			Anchor(caution.A{Left: px(16), Bottom: px(14), Right: px(96)}),
		speedBar,
	)

	sidebar := caution.Panel().Bg("$panelAlt").Clips().Kids(
		caution.VStack().Gap(22).
			Anchor(caution.A{Left: px(16), Top: px(18), Right: px(16)}).
			Kids(
				section("Counter", counterCard),
				section("Text field", inputCard),
				section("Shader", shaderCard),
			),
	)

	rowStack := caution.VStack().Gap(10).
		Anchor(caution.A{Left: px(18), Top: px(16), Right: px(18)})
	emptyHint := dim("Rows the server adds appear here. Right-click for the row menu.")
	rowStack.Add(emptyHint)
	var rows []caution.Node
	rowsChip := newChip("0 rows")

	composer := caution.TextArea("").Rows(2).
		Placeholder("Write a note. Enter starts a new line.").
		OnCommit(func(string) { events++ }).
		Anchor(caution.A{Left: px(12), Top: px(12), Right: px(96), Bottom: px(12)})

	bump := func(delta int) func() {
		return func() {
			events++
			count += delta
			counter.SetText(strconv.Itoa(count))
		}
	}

	emps := makeEmployees(10000)
	selection := dim("Click a header to sort on the server, or a row to select it").Selectable()
	var table *caution.TableNode
	table = caution.Table([]caution.Col{
		{Key: "id", Title: "ID", Width: 84},
		{Key: "name", Title: "Name", Weight: 1.6},
		{Key: "title", Title: "Title", Weight: 2},
		{Key: "dept", Title: "Department", Weight: 1.4},
		{Key: "location", Title: "Location", Weight: 1.1},
		{Key: "started", Title: "Started", Width: 104},
	}, len(emps)).
		RowKey(0).
		RowsFunc(func(start, end int) [][]string {
			if start < 0 {
				start = 0
			}
			if end >= len(emps) {
				end = len(emps) - 1
			}
			rows := make([][]string, 0, end-start+1)
			for i := start; i <= end; i++ {
				rows = append(rows, emps[i].row())
			}
			return rows
		}).
		OnSort(func(key string, asc bool) {
			events++
			sort.SliceStable(emps, func(a, b int) bool {
				if asc {
					return emps[a].field(key) < emps[b].field(key)
				}
				return emps[a].field(key) > emps[b].field(key)
			})
			table.RefreshRows()
		}).
		OnColResize(func(string, float64) { events++ }).
		OnRowSelectKey(func(row int, key string) {
			events++
			if row >= 0 && row < len(emps) {
				e := emps[row]
				selection.SetText(fmt.Sprintf("%s · %s · %s · row %d", e.name, e.title, e.email, row+1))
			}
		}).
		Anchor(caution.A{Left: px(8), Top: px(4), Right: px(8), Bottom: px(8)})

	root := caution.Panel().Bg("$bg").Kids()
	shell := caution.Dock().Anchor(caution.Edges(0))
	root.Add(shell)

	var confirm *caution.DialogNode
	closeConfirm := func() {
		if confirm != nil {
			confirm.Remove()
			confirm = nil
		}
	}
	setRowCount := func() {
		rowsStat.SetText(strconv.Itoa(len(rows)))
		if len(rows) == 1 {
			rowsChip.set("1 row")
		} else {
			rowsChip.set(fmt.Sprintf("%d rows", len(rows)))
		}
		emptyHint.Hidden(len(rows) > 0)
	}
	openConfirm := func() {
		if confirm != nil {
			return
		}
		confirm = caution.Dialog("Clear all rows?").CardSize(420, 164).OnDismiss(func() { events++; closeConfirm() })
		confirm.Kids(
			caution.Label("This removes every row the server added, notes included.").
				FontSize(13).Color("$inkDim").Wrap().
				Anchor(caution.A{Left: px(20), Top: px(16), Right: px(20)}),
			caution.HStack().Gap(8).Anchor(caution.A{Right: px(20), Bottom: px(20)}).Kids(
				caution.Button("Cancel").OnClick(func() { events++; closeConfirm() }),
				caution.Button("Clear rows").Primary().OnClick(func() {
					events++
					for _, r := range rows {
						r.Remove()
					}
					rows = nil
					rowN = 0
					setRowCount()
					closeConfirm()
				}),
			),
		)
		root.Add(confirm)
	}

	dec.Tip("Decrement, a full server round trip").OnClick(bump(-1))
	inc.Tip("Increment, a full server round trip").OnClick(bump(+1))
	autoBox.OnToggle(func(b bool) { events++; auto = b })
	prefix := "row"
	prefixField.
		OnInput(func(v string) {
			events++
			mirror.SetText(fmt.Sprintf("server sees %q (typing)", v))
		}).
		OnCommit(func(v string) {
			events++
			if v == "panic" {
				panic("intentional demo panic - dismiss this dialog and keep going")
			}
			prefix = v
			mirror.SetText(fmt.Sprintf("server sees %q (committed)", v))
		})

	themeSelect := caution.Select(themeNames, 0).Width(132).Tip("Themes are token maps the server pushes")
	applyTheme := func(i int) {
		events++
		if i >= 0 && i < len(themeNames) {
			s.SetTheme(themes[themeNames[i]])
			for k, v := range shaderBg(themes[themeNames[i]], nil) {
				torus.SetUniform(k, v)
			}
			themeSelect.SetSelected(i)
		}
	}
	addRow := func() {
		events++
		rowN++
		row := caution.Label(fmt.Sprintf("%s %02d, added by the server at %s",
			prefix, rowN, time.Now().Format("15:04:05"))).FontSize(13).Selectable().Wrap()
		rows = append(rows, rowStack.Add(row))
		setRowCount()
		s.Play(ding)
	}
	postNote := func() {
		events++
		v := composer.Value()
		if strings.TrimSpace(v) == "" {
			return
		}
		rowN++
		rows = append(rows, rowStack.Add(caution.Label(v).FontSize(13).Selectable().Wrap()))
		setRowCount()
		composer.ClearValue()
		s.Play(ding)
	}
	themeSelect.OnSelect(applyTheme)

	s.OnShortcut("cmd+j", addRow)

	installMenu = func() {
		soundItem := "Turn Sounds On"
		if soundsOn {
			soundItem = "Turn Sounds Off"
		}
		s.SetMenu(
			caution.Menu{Title: "Rows", Items: []caution.MenuItem{
				{Title: "Add Row", Shortcut: "n", OnPick: addRow},
				{Sep: true},
				{Title: "Clear Rows…", Shortcut: "shift+cmd+k", OnPick: func() { events++; openConfirm() }},
			}},
			caution.Menu{Title: "Theme", Items: []caution.MenuItem{
				{Title: "Midnight", OnPick: func() { applyTheme(0) }},
				{Title: "Violet", OnPick: func() { applyTheme(1) }},
				{Title: "Light", OnPick: func() { applyTheme(2) }},
			}},
			caution.Menu{Title: "Sound", Items: []caution.MenuItem{
				{Title: soundItem, Shortcut: "shift+cmd+m", OnPick: func() { setSounds(!soundsOn) }},
			}},
		)
	}
	installMenu()

	soundsBox = caution.Checkbox("Sounds", false).Tip("The gesture sound table, patched live").
		OnToggle(setSounds)

	header := caution.Panel().Dock("top").Height(60).Bg("$titlebar").Kids(
		caution.Panel().Width(26).Height(26).Radius(7).Bg("$accent").
			Anchor(caution.A{Left: px(20), CenterY: px(0)}).
			Kids(icon(icLayers, 15, "#ffffff").Anchor(caution.A{CenterX: px(0), CenterY: px(0)})),
		caution.Label("Demo").FontSize(15).Weight(650).
			Anchor(caution.A{Left: px(56), CenterY: px(0)}),
		caution.HStack().Gap(32).Anchor(caution.A{Left: px(148), CenterY: px(0)}).Kids(
			stat(rowsStat, "Rows"),
			stat(eventsStat, "Events"),
			stat(uptimeStat, "Session"),
		),
		caution.HStack().Gap(14).Align(caution.AlignCenter).
			Anchor(caution.A{Right: px(18), CenterY: px(0)}).Kids(
			soundsBox,
			themeSelect,
			caution.Image("/assets/avatar.png").Fit(caution.FitCover).Radius(15).Alt("avatar for "+who).
				Width(30).Height(30).Tip("Signed in as "+who),
		),
	)

	status := caution.Label("connected").FontSize(12).Color("$inkFaint")
	footer := caution.Panel().Dock("bottom").Height(30).Bg("$titlebar").Kids(
		caution.HStack().Gap(8).Align(caution.AlignCenter).
			Anchor(caution.A{Left: px(20), CenterY: px(0)}).Kids(
			caution.Panel().Width(7).Height(7).Radius(3.5).Bg("$good"),
			status,
		),
		caution.HStack().Gap(6).Align(caution.AlignCenter).
			Anchor(caution.A{Right: px(18), CenterY: px(0)}).Kids(
			kbd("Cmd J"), dim("add row"),
			caution.Panel().Width(10).Height(1),
			kbd("Shift Cmd K"), dim("clear rows"),
		),
	)

	addRowBtn := caution.Button("Add row").Tip("Insert a row from the server (Cmd+J)").OnClick(addRow)
	clearRowsBtn := caution.Button("Clear…").Tip("Ask before removing every row").OnClick(func() {
		events++
		openConfirm()
	})
	activity := card().Kids(
		caution.Dock().Anchor(caution.Edges(0)).Kids(
			cardHeader(icZap, "Activity", rowsChip.box, addRowBtn, clearRowsBtn),
			rule("top"),
			caution.Panel().Dock("bottom").Height(64).Kids(
				composer,
				caution.Button("Post").OnClick(postNote).
					Tip("Post the note as a wrapped row").
					Anchor(caution.A{Right: px(12), CenterY: px(0)}),
			),
			rule("bottom"),
			caution.Panel().Dock("fill").
				Effect(caution.FX{Frag: fadeFrag}).
				Context(
					caution.ContextItem{Title: "Add row", OnPick: addRow},
					caution.ContextItem{Sep: true},
					caution.ContextItem{Title: "Clear rows…", OnPick: func() { events++; openConfirm() }},
				).Kids(
				caution.Scroll().InsetBottom(16).Anchor(caution.Edges(0)).Kids(rowStack),
			),
		),
	)

	directory := card().Kids(
		caution.Dock().Anchor(caution.Edges(0)).Kids(
			cardHeader(icFolder, "Directory", newChip("10,000 people").box, selection),
			rule("top"),
			caution.Panel().Dock("fill").Clips().Kids(table),
		),
	)

	shell.Kids(
		header,
		rule("top").Bg("$edge"),
		footer,
		rule("bottom").Bg("$edge"),
		caution.HSplit().Pos(300).Min(260, 560).Dock("fill").
			OnResize(func(float64) { events++ }).Kids(
			sidebar,
			caution.Panel().Kids(
				caution.VSplit().Pos(270).Min(200, 220).
					Anchor(caution.Edges(16)).
					OnResize(func(float64) { events++ }).
					Kids(activity, directory),
			),
		),
	)

	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.Done():
				return
			case <-t.C:
				s.Update(func() {
					if auto {
						count++
						counter.SetText(strconv.Itoa(count))
					}
					up := int(time.Since(start).Seconds())
					uptimeStat.SetText(fmt.Sprintf("%d:%02d", up/60, up%60))
					eventsStat.SetText(strconv.Itoa(events))
					status.SetText(fmt.Sprintf("Connected · server time %s · signed in as %s (change at /login?u=name)",
						time.Now().Format("15:04:05"), who))
				})
			}
		}
	}()

	return root
}
