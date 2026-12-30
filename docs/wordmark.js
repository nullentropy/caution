(() => {
  "use strict";

  const brand = document.querySelector(".brand");
  if (!brand || !window.WebGLRenderingContext) return;

  const root = document.documentElement;
  const canvas = document.createElement("canvas");
  canvas.setAttribute("aria-hidden", "true");
  const gl = canvas.getContext("webgl", { alpha: true, antialias: false, depth: false, stencil: false, premultipliedAlpha: true, powerPreference: "low-power" });
  if (!gl) return;

  const vert = `
attribute vec2 a;
void main() { gl_Position = vec4(a, 0.0, 1.0); }
`;

  const frag = `
#ifdef GL_FRAGMENT_PRECISION_HIGH
precision highp float;
#else
precision mediump float;
#endif
uniform sampler2D u_mask;
uniform vec2 u_size;
uniform float u_dpr;
uniform float u_time;
uniform float u_energy;
uniform vec3 u_a;
uniform vec3 u_b;
uniform vec3 u_c;
uniform vec3 u_shine;
uniform vec3 u_glow;
uniform float u_glowAmt;

vec2 hash2(vec2 p) {
  p = vec2(dot(p, vec2(127.1, 311.7)), dot(p, vec2(269.5, 183.3)));
  return fract(sin(p) * 43758.5453);
}

float cells(vec2 p, float t) {
  vec2 i = floor(p);
  vec2 f = fract(p);
  float d1 = 8.0;
  float d2 = 8.0;
  for (int y = -1; y <= 1; y++) {
    for (int x = -1; x <= 1; x++) {
      vec2 g = vec2(float(x), float(y));
      vec2 h = hash2(i + g);
      vec2 o = g + 0.5 + 0.42 * sin(t + 6.2831 * h) - f;
      float d = dot(o, o);
      if (d < d1) { d2 = d1; d1 = d; } else if (d < d2) { d2 = d; }
    }
  }
  return sqrt(d2) - sqrt(d1);
}

float caustic(vec2 p, float t, float w) {
  p += 0.35 * vec2(sin(p.y * 0.7 + t * 0.6), cos(p.x * 0.6 - t * 0.5));
  float a = 1.0 - smoothstep(0.0, w, cells(p, t));
  float b = 1.0 - smoothstep(0.0, w, cells(p * 1.7 + 3.1, t * 1.3));
  return clamp(a * 0.7 + a * b * 0.8, 0.0, 1.0);
}

void main() {
  vec2 uv = gl_FragCoord.xy / u_size;
  vec2 px = 1.0 / u_size;
  vec4 m = texture2D(u_mask, uv);
  float gx = texture2D(u_mask, uv + vec2(px.x, 0.0)).g - texture2D(u_mask, uv - vec2(px.x, 0.0)).g;
  float gy = texture2D(u_mask, uv + vec2(0.0, px.y)).g - texture2D(u_mask, uv - vec2(0.0, px.y)).g;
  vec2 css = gl_FragCoord.xy / u_dpr;
  vec2 bend = vec2(gx, gy) * u_dpr * 9.0;

  float h = fract(css.x / 90.0 - u_time * 0.09 + 0.06 * sin(css.y / 5.0 + u_time * 0.9));
  float k = 4.0 * abs(h - 0.5);
  vec3 ink = mix(mix(u_a, u_b, smoothstep(0.0, 1.0, k)), u_c, smoothstep(1.0, 2.0, k));

  float d = css.x - 0.45 * css.y - mod(u_time * 110.0, 660.0) + 40.0;
  ink = mix(ink, u_shine, 0.8 * exp(-d * d / 10.0));

  float f = caustic(css / 13.0 - bend * 2.0, u_time * 0.6, 0.5);
  float a = m.r;
  float g = m.g * (1.0 - a) * u_glowAmt * (0.35 + 0.4 * u_energy + 1.1 * f);
  gl_FragColor = vec4(ink * a + u_glow * g, a + g);
}
`;

  const palettes = {
    dark: { a: [0.52, 0.70, 1.0], b: [0.80, 0.62, 1.0], c: [1.0, 0.84, 0.50], shine: [1.0, 1.0, 1.0], glow: [0.43, 0.61, 1.0], glowAmt: 0.42 },
    light: { a: [0.14, 0.32, 0.86], b: [0.46, 0.20, 0.76], c: [0.66, 0.38, 0.0], shine: [0.36, 0.62, 1.0], glow: [0.18, 0.37, 0.82], glowAmt: 0.16 },
  };

  let prog, tex, loc;
  const setup = () => {
    const shader = (type, src) => {
      const s = gl.createShader(type);
      gl.shaderSource(s, src);
      gl.compileShader(s);
      return s;
    };
    prog = gl.createProgram();
    gl.attachShader(prog, shader(gl.VERTEX_SHADER, vert));
    gl.attachShader(prog, shader(gl.FRAGMENT_SHADER, frag));
    gl.bindAttribLocation(prog, 0, "a");
    gl.linkProgram(prog);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) return false;
    gl.useProgram(prog);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
    tex = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, tex);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, true);
    loc = {};
    for (const n of ["u_mask", "u_size", "u_dpr", "u_time", "u_energy", "u_a", "u_b", "u_c", "u_shine", "u_glow", "u_glowAmt"]) {
      loc[n] = gl.getUniformLocation(prog, n);
    }
    gl.uniform1i(loc.u_mask, 0);
    return true;
  };
  if (!setup()) return;

  const text = brand.textContent;
  let ready = false;
  let dpr = 1;
  let dprQuery = null;

  const raster = () => {
    const b = brand.getBoundingClientRect();
    if (!b.width || !b.height) return false;
    const cs = getComputedStyle(brand);
    const em = parseFloat(cs.fontSize);
    if (dpr !== (window.devicePixelRatio || 1) || !dprQuery) {
      dpr = window.devicePixelRatio || 1;
      if (dprQuery) dprQuery.removeEventListener("change", schedule);
      dprQuery = matchMedia(`(resolution: ${dpr}dppx)`);
      dprQuery.addEventListener("change", schedule);
    }
    const x0 = Math.round((b.left - 0.6 * em) * dpr);
    const y0 = Math.round((b.top - 0.5 * em) * dpr);
    const w = Math.round((b.right + 0.6 * em) * dpr) - x0;
    const h = Math.round((b.bottom + 0.5 * em) * dpr) - y0;
    const left = x0 / dpr;
    const top = y0 / dpr;
    Object.assign(canvas.style, { left: `${left - b.left}px`, top: `${top - b.top}px`, width: `${w / dpr}px`, height: `${h / dpr}px` });
    if (canvas.width !== w) canvas.width = w;
    if (canvas.height !== h) canvas.height = h;

    const range = document.createRange();
    range.selectNodeContents(brand.firstChild);
    const r = range.getBoundingClientRect();
    const c2 = document.createElement("canvas");
    c2.width = w;
    c2.height = h;
    const x = c2.getContext("2d", { willReadFrequently: true });
    const setFont = () => {
      x.font = `${cs.fontStyle} ${cs.fontWeight} ${em * dpr}px ${cs.fontFamily}`;
      if ("letterSpacing" in x) x.letterSpacing = `${(parseFloat(cs.letterSpacing) || 0) * dpr}px`;
      x.textBaseline = "alphabetic";
      x.fillStyle = "#fff";
    };
    setFont();
    const fm = x.measureText(text);
    const ascent = fm.fontBoundingBoxAscent ?? fm.actualBoundingBoxAscent;
    const tx = (r.left - left) * dpr;
    const ty = (r.top - top) * dpr + ascent;
    x.fillText(text, tx, ty);
    const sharp = x.getImageData(0, 0, w, h).data;
    x.clearRect(0, 0, w, h);
    setFont();
    x.shadowColor = "#fff";
    x.shadowBlur = 5 * dpr;
    x.shadowOffsetX = w * 2;
    x.fillText(text, tx - w * 2, ty);
    const soft = x.getImageData(0, 0, w, h).data;

    const mask = new Uint8Array(w * h * 4);
    for (let i = 3; i < mask.length; i += 4) {
      mask[i - 3] = sharp[i];
      mask[i - 2] = soft[i];
      mask[i] = 255;
    }
    gl.bindTexture(gl.TEXTURE_2D, tex);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, w, h, 0, gl.RGBA, gl.UNSIGNED_BYTE, mask);
    gl.viewport(0, 0, w, h);
    return true;
  };

  let time = 3.0;
  let energy = 0;
  let target = 0;

  const draw = () => {
    if (!ready || gl.isContextLost()) return;
    const p = palettes[root.dataset.theme === "light" ? "light" : "dark"];
    gl.uniform2f(loc.u_size, canvas.width, canvas.height);
    gl.uniform1f(loc.u_dpr, dpr);
    gl.uniform1f(loc.u_time, time);
    gl.uniform1f(loc.u_energy, energy);
    gl.uniform3fv(loc.u_a, p.a);
    gl.uniform3fv(loc.u_b, p.b);
    gl.uniform3fv(loc.u_c, p.c);
    gl.uniform3fv(loc.u_shine, p.shine);
    gl.uniform3fv(loc.u_glow, p.glow);
    gl.uniform1f(loc.u_glowAmt, p.glowAmt);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  };

  const still = matchMedia("(prefers-reduced-motion: reduce)");
  let onScreen = true;
  let raf = 0;
  let last = 0;

  const frame = (now) => {
    raf = requestAnimationFrame(frame);
    if (now - last < 32) return;
    const dt = Math.min((now - last) / 1000, 0.1);
    last = now;
    energy += (target - energy) * Math.min(1, dt * 5);
    time += dt * (1 + 1.5 * energy);
    if (time > 3600) time = 0;
    draw();
  };

  const sync = () => {
    const run = ready && !still.matches && onScreen && !document.hidden;
    if (run && !raf) {
      last = performance.now();
      raf = requestAnimationFrame(frame);
    } else if (!run && raf) {
      cancelAnimationFrame(raf);
      raf = 0;
    }
    if (!raf) draw();
  };

  const rebuild = () => {
    if (gl.isContextLost()) return;
    if (!raster()) return;
    ready = true;
    draw();
    brand.classList.add("gl");
    sync();
  };

  let queued = 0;
  const schedule = () => {
    if (!queued) queued = requestAnimationFrame(() => { queued = 0; rebuild(); });
  };

  brand.append(canvas);

  new ResizeObserver(schedule).observe(brand);
  addEventListener("resize", schedule);

  new IntersectionObserver((entries) => {
    onScreen = entries[entries.length - 1].isIntersecting;
    sync();
  }).observe(canvas);
  document.addEventListener("visibilitychange", sync);
  still.addEventListener("change", sync);
  new MutationObserver(() => { if (!raf) draw(); }).observe(root, { attributes: true, attributeFilter: ["data-theme"] });

  const hot = () => { target = 1; };
  const cold = () => { target = 0; };
  brand.addEventListener("pointerenter", hot);
  brand.addEventListener("pointerleave", cold);
  brand.addEventListener("focus", hot);
  brand.addEventListener("blur", cold);

  canvas.addEventListener("webglcontextlost", (e) => {
    e.preventDefault();
    ready = false;
    brand.classList.remove("gl");
    sync();
  });
  canvas.addEventListener("webglcontextrestored", () => {
    if (setup()) rebuild();
  });

  if (document.fonts) {
    document.fonts.ready.then(schedule);
    document.fonts.addEventListener("loadingdone", schedule);
  } else {
    schedule();
  }
})();
