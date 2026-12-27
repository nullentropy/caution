package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	caution "github.com/nullentropy/caution"
	"github.com/nullentropy/caution/native"
)

const size = 380

const disc = 300

var tracks = []struct {
	title, artist string
	seconds       int
}{
	{"Tidal Lock", "Perihelion", 214},
	{"Low Orbit", "Perihelion", 187},
	{"Roche Limit", "The Apsides", 242},
	{"Lagrange Point", "The Apsides", 199},
}

const rings = `
vec4 effect(vec2 uv) {
  vec2 p = (uv - 0.5) * 2.0 * vec2(u_res.x / u_res.y, 1.0);
  float r = length(p);
  float px = 2.0 / u_res.y;
  float t = u_time * u_play;
  float wave = 0.0;
  for (int i = 0; i < 5; i++) {
    float ring = 0.34 + 0.11 * (float(i) + fract(t * 0.15));
    float fade = smoothstep(0.34, 0.42, ring) * smoothstep(0.86, 0.74, ring);
    wave += fade * 0.35 * (1.0 - smoothstep(0.0, 2.5 * px, abs(r - ring)));
  }
  float turn = atan(p.x, -p.y) / 6.2831853;
  turn = turn < 0.0 ? turn + 1.0 : turn;
  float track = 1.0 - smoothstep(1.5 * px, 3.0 * px, abs(r - 0.93));
  float done = track * step(turn, u_pos);
  float rest = track * 0.25 * (1.0 - step(turn, u_pos));
  float a = u_pos * 6.2831853;
  float head = 1.0 - smoothstep(3.0 * px, 7.0 * px, length(p - 0.93 * vec2(sin(a), -cos(a))));
  vec3 cool = vec3(0.30, 0.62, 0.95);
  vec3 warm = vec3(0.98, 0.58, 0.32);
  float alpha = clamp(wave + done + rest + head, 0.0, 1.0);
  vec3 c = cool * wave + warm * min(done + head, 1.0) + vec3(0.35, 0.4, 0.5) * rest;
  return vec4(min(c, vec3(alpha)), alpha);
}`

const (
	iconPlay = iota
	iconPause
	iconNext
	iconPrev
	iconClose
)

const icons = `
float tri(vec2 p, vec2 p0, vec2 p1, vec2 p2) {
  vec2 e0 = p1 - p0, e1 = p2 - p1, e2 = p0 - p2;
  vec2 v0 = p - p0, v1 = p - p1, v2 = p - p2;
  vec2 q0 = v0 - e0 * clamp(dot(v0, e0) / dot(e0, e0), 0.0, 1.0);
  vec2 q1 = v1 - e1 * clamp(dot(v1, e1) / dot(e1, e1), 0.0, 1.0);
  vec2 q2 = v2 - e2 * clamp(dot(v2, e2) / dot(e2, e2), 0.0, 1.0);
  float s = sign(e0.x * e2.y - e0.y * e2.x);
  vec2 d = min(min(vec2(dot(q0, q0), s * (v0.x * e0.y - v0.y * e0.x)),
                   vec2(dot(q1, q1), s * (v1.x * e1.y - v1.y * e1.x))),
                   vec2(dot(q2, q2), s * (v2.x * e2.y - v2.y * e2.x)));
  return -sqrt(d.x) * sign(d.y);
}
float box(vec2 p, vec2 h) {
  vec2 d = abs(p) - h;
  return length(max(d, 0.0)) + min(max(d.x, d.y), 0.0);
}
float seg(vec2 p, vec2 a, vec2 b) {
  vec2 pa = p - a, ba = b - a;
  return length(pa - ba * clamp(dot(pa, ba) / dot(ba, ba), 0.0, 1.0));
}
vec4 effect(vec2 uv) {
  float s = min(u_res.x, u_res.y);
  vec2 p = (uv - 0.5) * u_res / s;
  float d;
  if (u_icon < 0.5) {
    d = tri(p, vec2(-0.11, -0.15), vec2(-0.11, 0.15), vec2(0.16, 0.0)) - 0.02;
  } else if (u_icon < 1.5) {
    d = min(box(p - vec2(-0.08, 0.0), vec2(0.035, 0.14)), box(p - vec2(0.08, 0.0), vec2(0.035, 0.14))) - 0.01;
  } else if (u_icon < 3.5) {
    if (u_icon > 2.5) p.x = -p.x;
    d = min(tri(p, vec2(-0.17, -0.12), vec2(-0.17, 0.12), vec2(0.0, 0.0)),
            tri(p, vec2(0.0, -0.12), vec2(0.0, 0.12), vec2(0.17, 0.0))) - 0.015;
  } else {
    d = min(seg(p, vec2(-0.13), vec2(0.13)), seg(p, vec2(0.13, -0.13), vec2(-0.13, 0.13))) - 0.035;
  }
  float a = 1.0 - smoothstep(-0.5, 0.5, d * s);
  return vec4(u_r, u_g, u_b, 1.0) * a;
}`

func icon(kind int, color [3]float64) *caution.ShaderNode {
	return caution.Shader(caution.FX{Frag: icons, Uniforms: map[string]float64{
		"u_icon": float64(kind), "u_r": color[0], "u_g": color[1], "u_b": color[2],
	}}).Anchor(caution.Edges(0))
}

var ink = [3]float64{0.91, 0.93, 0.96}

func clock(s int) string { return fmt.Sprintf("%d:%02d", s/60, s%60) }

func roundButton(glyph *caution.ShaderNode, d float64, fn func()) *caution.PanelNode {
	return caution.Panel().Bg("#1d2330").Radius(d/2).Border("#3a4458", 1).
		Width(d).Height(d).MouseCursor(caution.MousePointer).OnClick(fn).Kids(glyph)
}

func mount(s *caution.Session) caution.Node {
	track, pos, playing := 0, 0, true

	title := caution.Label(tracks[0].title).FontSize(17).Weight(600).Color("#f2f4f8").
		Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(-34)})
	artist := caution.Label(tracks[0].artist).FontSize(12).Color("#8d97ab").
		Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(-12)})
	elapsed := caution.Label("0:00").FontSize(12).Mono().Color("#c6cddb").
		Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(70)})
	fx := caution.Shader(caution.FX{Frag: rings, Animate: true, Uniforms: map[string]float64{"u_play": 1, "u_pos": 0}}).
		Anchor(caution.Edges(0))

	show := func() {
		t := tracks[track]
		title.SetText(t.title)
		artist.SetText(t.artist)
		elapsed.SetText(clock(pos) + " / " + clock(t.seconds))
		fx.SetUniform("u_pos", float64(pos)/float64(t.seconds))
	}
	skip := func(d int) func() {
		return func() {
			track = (track + d + len(tracks)) % len(tracks)
			pos = 0
			show()
		}
	}
	playIcon := icon(iconPause, ink)
	play := roundButton(playIcon, 46, func() {
		playing = !playing
		if playing {
			playIcon.SetUniform("u_icon", iconPause)
			fx.SetUniform("u_play", 1)
		} else {
			playIcon.SetUniform("u_icon", iconPlay)
			fx.SetUniform("u_play", 0)
		}
	})
	show()

	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-s.Done():
				return
			case <-tick.C:
				s.Update(func() {
					if !playing {
						return
					}
					if pos++; pos >= tracks[track].seconds {
						track, pos = (track+1)%len(tracks), 0
					}
					show()
				})
			}
		}
	}()

	transport := caution.HStack().Gap(14).
		Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(30)}).
		Kids(
			roundButton(icon(iconPrev, ink), 34, skip(-1)),
			play,
			roundButton(icon(iconNext, ink), 34, skip(1)),
		)

	face := caution.Panel().Bg("#121620").Radius(disc/2).Border("#2b3344", 1.5).Clips().
		Width(disc).Height(disc).WindowDrag().
		Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(0)}).
		Kids(fx, title, artist, transport, elapsed)

	closeTab := caution.Panel().Bg("#121620").Radius(19).Border("#2b3344", 1.5).
		Width(38).Height(38).MouseCursor(caution.MousePointer).OnClick(s.Quit).
		Anchor(caution.A{Left: caution.Px(size/2 + disc*0.33), Top: caution.Px(size/2 - disc*0.5 - 4)}).
		Kids(icon(iconClose, [3]float64{0.94, 0.54, 0.42}))

	halo := caution.Panel().Radius(disc/2+10).Shadow(28, 0, 10, "#000000a0").
		Width(disc).Height(disc).
		Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(0)})

	return caution.Panel().Kids(halo, face, closeTab)
}

func main() {
	addr := flag.String("serve", "", "serve the browser terminal on this address instead of opening a window (e.g. :8791)")
	shot := flag.String("shot", "", "render offscreen to this PNG and exit")
	settle := flag.Float64("settle", 0, "shot mode: ms to run before capturing")
	flag.Parse()

	caution.ServeClient()
	if *addr != "" {
		log.Fatal(caution.Serve(*addr, mount))
	}
	o := native.Options{Title: "Orbit", W: size, H: size, Shaped: true, Shot: *shot, SettleMs: *settle}
	if err := native.Run(mount, o); err != nil {
		log.Fatal(err)
	}
}
