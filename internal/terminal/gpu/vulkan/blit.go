package vulkan

// gl_FragCoord starts at the top left in Vulkan
const BlitVert = `
layout(location=0) in vec2 a_unit;
void main() { gl_Position = vec4(a_unit * 2.0 - 1.0, 0.0, 1.0); }`

const BlitFrag = `
uniform sampler2D u_tex;
out vec4 o_color;
void main() {
  ivec2 s = textureSize(u_tex, 0);
  o_color = texelFetch(u_tex, min(ivec2(gl_FragCoord.xy), s - 1), 0);
}`
