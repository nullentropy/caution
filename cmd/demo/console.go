package main

import (
	caution "github.com/nullentropy/caution"
)

const dotsFrag = `
vec4 effect(vec2 uv) {
  vec2 p = uv * u_res;
  vec2 g = fract(p / 28.0) - 0.5;
  float dot = 1.0 - smoothstep(0.03, 0.08, length(g));
  float glow = 0.35 + 0.65 * smoothstep(1.2, 0.0, length(uv - vec2(0.35, 0.45)));
  vec3 col = vec3(0.012, 0.024, 0.035) + vec3(0.06, 0.32, 0.4) * dot * glow * 0.6;
  return vec4(col, 1.0);
}`

const bloomFrag = `
vec4 effect(vec2 uv) {
  return src(uv) + blurred(uv) * u_glow;
}`

const screenFrag = `
vec4 effect(vec2 uv) {
  vec2 c = uv - 0.5;
  vec2 shift = c * 0.004;
  vec4 col = src(uv);
  col.r = src(uv + shift).r;
  col.b = src(uv - shift).b;
  col.rgb += blurred(uv).rgb * 0.35;
  float scan = 0.82 + 0.18 * sin(uv.y * u_res.y * 3.14159);
  col.rgb *= scan * (1.0 - 0.9 * dot(c, c));
  return col;
}`

func consoleMount(s *caution.Session) caution.Node {
	s.SetTheme(map[string]string{
		"bg": "#02060a", "ink": "#bff6ff", "inkDim": "#5fb8c8", "inkFaint": "#2f6f7a",
		"panel": "#04121a", "panelAlt": "#061a24", "panelInset": "#03101a",
		"edge": "#1f8fa3", "edgeSoft": "#14505c", "titlebar": "#04121a",
		"control": "#06202b", "controlEdge": "#2fd8f0", "accent": "#36e0ff",
	})
	s.SetEffect(caution.FX{Frag: screenFrag, Blur: 4})

	cyan := "#36e0ff"
	line := func(text string, top float64) caution.Node {
		return caution.Label(text).Mono().FontSize(14).Color(cyan).
			Anchor(caution.A{Left: caution.Px(28), Top: caution.Px(top)})
	}
	core := caution.Panel().Bg("#04121add").Radius(12).Border(cyan, 2).
		Effect(caution.FX{Frag: bloomFrag, Bleed: 40, Blur: 10, Uniforms: map[string]float64{"u_glow": 1.8}}).
		Anchor(caution.A{Left: caution.Px(60), Top: caution.Px(60), Right: caution.Px(420), Bottom: caution.Px(60)}).
		Kids(
			caution.Label("BUILD AGENT 04").Mono().FontSize(22).Weight(700).Color(cyan).
				Anchor(caution.A{Left: caution.Px(28), Top: caution.Px(24)}),
			caution.Label("effect: bloom with bleed and blur").Mono().FontSize(12).Color("$inkDim").
				Anchor(caution.A{Left: caution.Px(28), Top: caution.Px(58)}),
			line("> checkout ........ ok", 96),
			line("> dependencies .... 214 cached", 122),
			line("> unit tests ...... 1,184 passed", 148),
			line("> integration ..... running", 174),
		)

	queued := func(text string, top float64) caution.Node {
		return caution.Label(text).Mono().FontSize(13).Color("$inkDim").
			Anchor(caution.A{Left: caution.Px(20), Top: caution.Px(top)})
	}
	side := caution.Panel().Bg("#04121a").Radius(12).Border("#14505c", 1).
		Anchor(caution.A{Right: caution.Px(60), Top: caution.Px(60), Bottom: caution.Px(60)}).Width(300).
		Kids(
			caution.Label("QUEUE").Mono().FontSize(13).Weight(700).Color("$ink").
				Anchor(caution.A{Left: caution.Px(20), Top: caution.Px(22)}),
			caution.Label("no effect on this panel").Mono().FontSize(12).Color("$inkFaint").
				Anchor(caution.A{Left: caution.Px(20), Top: caution.Px(46)}),
			queued("release-2026.12   waiting", 84),
			queued("nightly           waiting", 108),
			queued("docs-preview      waiting", 132),
		)

	root := caution.Panel().Bg("#02060a")
	dialog := caution.Dialog("Restart agent?").CardSize(400, 160)
	dialog.OnDismiss(func() { dialog.Remove() }).Kids(
		caution.Label("The agent picked up a new configuration. Restart it to apply the change.").FontSize(13).Color("$inkDim").Wrap().
			Anchor(caution.A{Left: caution.Px(20), Top: caution.Px(16), Right: caution.Px(20)}),
		caution.HStack().Gap(8).Anchor(caution.A{Right: caution.Px(20), Bottom: caution.Px(20)}).Kids(
			caution.Button("Later").OnClick(func() { dialog.Remove() }),
			caution.Button("Restart").Primary().OnClick(func() { dialog.Remove() }),
		),
	)
	return root.Kids(
		caution.Shader(caution.FX{Frag: dotsFrag}).Anchor(caution.Edges(0)),
		core,
		side,
		dialog,
	)
}
