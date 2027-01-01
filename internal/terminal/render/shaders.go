package render

import (
	"strconv"
	"strings"
)

const vertSrc = `
layout(location=0) in vec2 a_unit;
layout(location=1) in vec4 i_rect;
layout(location=2) in vec4 i_radii;
layout(location=3) in vec4 i_color;
layout(location=4) in vec4 i_border;
layout(location=5) in vec4 i_params;
layout(location=6) in vec4 i_uv;
layout(location=7) in vec4 i_clip;

uniform vec2 u_view;
uniform vec2 u_origin;
uniform float u_flipY;

out vec2 v_pos;
out vec2 v_uv;
out vec4 v_rect;
out vec4 v_radii;
out vec4 v_color;
out vec4 v_border;
out vec4 v_params;
out vec4 v_clip;

void main() {
  int mode = int(i_params.y + 0.5);
  float margin = mode == 1 ? i_params.z * 2.5 + 1.0 : (mode >= 2 ? 0.0 : 1.0);
  vec2 pos = i_rect.xy - vec2(margin) + a_unit * (i_rect.zw + vec2(margin * 2.0));

  v_pos = pos;
  v_uv = mix(i_uv.xy, i_uv.zw, a_unit);
  v_rect = i_rect;
  v_radii = i_radii;
  v_color = i_color;
  v_border = i_border;
  v_params = i_params;
  v_clip = i_clip;

  vec2 ndc = (pos - u_origin) / u_view * 2.0 - 1.0;
  gl_Position = vec4(ndc.x, u_flipY * ndc.y, 0.0, 1.0);
}`

const fragSrc = `
uniform sampler2D u_tex;

in vec2 v_pos;
in vec2 v_uv;
in vec4 v_rect;
in vec4 v_radii;
in vec4 v_color;
in vec4 v_border;
in vec4 v_params;
in vec4 v_clip;

out vec4 o_color;

float sdRoundRect(vec2 p, vec2 hs, vec4 r) {
  float rad = p.x >= 0.0 ? (p.y >= 0.0 ? r.z : r.y) : (p.y >= 0.0 ? r.w : r.x);
  rad = min(rad, min(hs.x, hs.y));
  vec2 q = abs(p) - hs + rad;
  return min(max(q.x, q.y), 0.0) + length(max(q, vec2(0.0))) - rad;
}

vec4 premul(vec4 c) { return vec4(c.rgb * c.a, c.a); }

void main() {
  int mode = int(v_params.y + 0.5);

  vec2 cmax = v_clip.xy + v_clip.zw;
  vec2 cc = clamp(min(v_pos - v_clip.xy, cmax - v_pos) + 0.5, 0.0, 1.0);
  float clipCov = cc.x * cc.y;
  if (v_params.w > 0.0) {
    vec2 chs = v_clip.zw * 0.5;
    clipCov = clamp(0.5 - sdRoundRect(v_pos - (v_clip.xy + chs), chs, vec4(v_params.w)), 0.0, 1.0);
  }

  vec4 result;
  if (mode == 3) {
    result = premul(v_color);
  } else if (mode == 4) {
    result = premul(v_color) * texture(u_tex, v_uv).r;
  } else if (mode == 2) {
    result = texture(u_tex, v_uv) * premul(v_color);
    if (v_radii.x + v_radii.y + v_radii.z + v_radii.w > 0.0) {
      vec2 hs = v_rect.zw * 0.5;
      float d = sdRoundRect(v_pos - (v_rect.xy + hs), hs, v_radii);
      result *= clamp(0.5 - d, 0.0, 1.0);
    }
  } else {
    vec2 hs = v_rect.zw * 0.5;
    float d = sdRoundRect(v_pos - (v_rect.xy + hs), hs, v_radii);
    if (mode == 1) {
      float blur = max(v_params.z, 0.01);
      float t = 1.0 - smoothstep(-blur, blur, d);
      result = premul(v_color) * (t * t);
    } else {
      float cov = clamp(0.5 - d, 0.0, 1.0);
      float bw = v_params.x;
      if (bw > 0.0) {
        float inner = clamp(0.5 - (d + bw), 0.0, 1.0);
        result = premul(v_color) * inner + premul(v_border) * (cov - inner);
      } else {
        result = premul(v_color) * cov;
      }
    }
  }

  o_color = result * clipCov;
}`

const quadVertSrc = `
layout(location=0) in vec2 a_unit;
uniform vec4 u_rect;
uniform vec4 u_uvrect;
uniform vec2 u_view;
uniform vec2 u_origin;
uniform float u_flipY;
out vec2 v_uv;

void main() {
  vec2 pos = u_rect.xy + a_unit * u_rect.zw;
  v_uv = mix(u_uvrect.xy, u_uvrect.zw, a_unit);
  vec2 ndc = (pos - u_origin) / u_view * 2.0 - 1.0;
  gl_Position = vec4(ndc.x, u_flipY * ndc.y, 0.0, 1.0);
}`

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

func wrapUserFrag(frag string, uniformNames, arrays []string, withContent, blur bool) string {
	var decls strings.Builder
	for _, n := range uniformNames {
		if isIdent(n) {
			decls.WriteString("uniform float " + n + ";\n")
		}
	}
	src := ""
	switch {
	case withContent:
		src = `uniform sampler2D u_tex;
uniform float u_fxBleed;
vec4 src(vec2 uv) {
  if (uv.x < 0.0 || uv.y < 0.0 || uv.x > 1.0 || uv.y > 1.0) return vec4(0.0);
  return texture(u_tex, uv);
}`
		if blur {
			src += `
uniform sampler2D u_tex1;
// the sampler clamps to the edge, so a window's blur does not fade at its border
vec4 blurred(vec2 uv) { return texture(u_tex1, uv); }`
		}
	case len(arrays) > 0:
		src = dataFrag
		for _, n := range arrays {
			if isIdent(n) {
				decls.WriteString("uniform float " + n + "_n;\nuniform float " + n + "_r;\n" +
					"float " + n + "(int i) { return _data(" + n + "_r, " + n + "_n, i); }\n")
			}
		}
	}
	return "uniform vec2 u_res;\n" +
		"uniform float u_time;\n" +
		"uniform float u_clock;\n" +
		"in vec2 v_uv;\n" +
		"out vec4 o_color;\n" +
		src + "\n" +
		decls.String() +
		frag + "\n" +
		"void main() { o_color = effect(v_uv); }"
}

var dataFrag = `precision highp int;
precision highp sampler2D;
uniform sampler2D u_tex;
float _data(float row, float n, int i) {
  if (i < 0 || float(i) >= n) return 0.0;
  ivec2 at = ivec2(i % ` + strconv.Itoa(DataWidth) + `, int(row) + i / ` + strconv.Itoa(DataWidth) + `);
  uvec4 b = uvec4(texelFetch(u_tex, at, 0) * 255.0 + 0.5);
  return uintBitsToFloat(b.r | (b.g << 8) | (b.b << 16) | (b.a << 24));
}`

const passthroughFrag = `vec4 effect(vec2 uv) { return src(uv); }`

// four taps so a nearest-filtered scene still averages 2x2
const halveFrag = `uniform vec2 u_texel;
vec4 effect(vec2 uv) {
  vec2 d = u_texel * 0.5;
  return (src(uv - d) + src(uv + d) + src(uv + vec2(d.x, -d.y)) + src(uv + vec2(-d.x, d.y))) * 0.25;
}`

// past this many device px a blur halves the layer first: full-resolution
// taps over a whole window cost several ms a frame
const blurLevelSigma = 2

const maxBlurTaps = 3 * blurLevelSigma

var blurFrag = `uniform vec2 u_step;
uniform float u_sigma;
vec4 effect(vec2 uv) {
  float reach = ceil(u_sigma * 3.0);
  vec4 sum = vec4(0.0);
  float total = 0.0;
  for (int i = -` + strconv.Itoa(maxBlurTaps) + `; i <= ` + strconv.Itoa(maxBlurTaps) + `; i++) {
    float t = float(i);
    if (abs(t) > reach) continue;
    float w = exp(-0.5 * t * t / (u_sigma * u_sigma));
    sum += texture(u_tex, uv + u_step * t) * w;
    total += w;
  }
  return sum / total;
}`
