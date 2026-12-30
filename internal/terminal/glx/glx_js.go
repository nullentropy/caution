//go:build js && wasm

package glx

import (
	"errors"
	"syscall/js"
	"unsafe"
)

const ES = true

var (
	gl js.Value
	// GL hands out integer names and WebGL hands out JS objects, so a handle
	// table maps one to the other. name 0 is null, the default target
	objects    = map[uint32]js.Value{}
	uniforms   = map[uint32][]uint32{}
	nextID     uint32
	scratch    js.Value
	scratchLen int
	fn         = map[string]js.Value{}
	st         glState
)

const scratchMax = 1 << 20

type glState struct {
	program  uint32
	vao      uint32
	unit     uint32
	buffers  map[uint32]uint32
	textures map[uint32]uint32
	values   map[int32][4]float32
	valid    bool
}

func (s *glState) reset() {
	*s = glState{buffers: map[uint32]uint32{}, textures: map[uint32]uint32{}, values: map[int32][4]float32{}, valid: true}
}

func call(name string, args ...any) js.Value {
	f, ok := fn[name]
	if !ok {
		f = gl.Get(name).Call("bind", gl)
		fn[name] = f
	}
	return f.Invoke(args...)
}

func SetContext(ctx js.Value) {
	gl = ctx
	clear(fn)
	st.reset()
}

func Canvas() js.Value { return gl.Get("canvas") }

func IsContextLost() bool { return call("isContextLost").Bool() }

func ResetNames() {
	clear(objects)
	clear(uniforms)
	st.reset()
}

func Init() error {
	if gl.IsUndefined() || gl.IsNull() {
		return errors.New("glx: no WebGL2 context")
	}
	scratch, scratchLen = js.Global().Get("Uint8Array").New(0), 0
	st.reset()
	return nil
}

const (
	ARRAY_BUFFER        = 0x8892
	BLEND               = 0x0BE2
	CLAMP_TO_EDGE       = 0x812F
	COLOR_ATTACHMENT0   = 0x8CE0
	COLOR_BUFFER_BIT    = 0x00004000
	COMPILE_STATUS      = 0x8B81
	DEPTH_TEST          = 0x0B71
	DRAW_FRAMEBUFFER    = 0x8CA9
	DYNAMIC_DRAW        = 0x88E8
	FALSE               = 0
	FLOAT               = 0x1406
	FRAGMENT_SHADER     = 0x8B30
	FRAMEBUFFER         = 0x8D40
	INFO_LOG_LENGTH     = 0x8B84
	LINEAR              = 0x2601
	LINK_STATUS         = 0x8B82
	MAX_TEXTURE_SIZE    = 0x0D33
	NEAREST             = 0x2600
	ONE                 = 1
	ONE_MINUS_SRC_ALPHA = 0x0303
	R8                  = 0x8229
	READ_FRAMEBUFFER    = 0x8CA8
	RED                 = 0x1903
	RGBA                = 0x1908
	SCISSOR_TEST        = 0x0C11
	STATIC_DRAW         = 0x88E4
	TEXTURE0            = 0x84C0
	TEXTURE_2D          = 0x0DE1
	TEXTURE_MAG_FILTER  = 0x2800
	TEXTURE_MIN_FILTER  = 0x2801
	TEXTURE_WRAP_S      = 0x2802
	TEXTURE_WRAP_T      = 0x2803
	TRIANGLE_STRIP      = 0x0005
	UNPACK_ALIGNMENT    = 0x0CF5
	UNSIGNED_BYTE       = 0x1401
	VERTEX_SHADER       = 0x8B31
)

func alloc(v js.Value) uint32 {
	nextID++
	objects[nextID] = v
	return nextID
}

func obj(name uint32) js.Value {
	if name == 0 {
		return js.Null()
	}
	return objects[name]
}

func release(name uint32) { delete(objects, name) }

func gen(n int32, names *uint32, method string) {
	out := unsafe.Slice(names, int(n))
	for i := range out {
		out[i] = alloc(call(method))
	}
}

func del(n int32, names *uint32, method string) {
	in := unsafe.Slice(names, int(n))
	for _, name := range in {
		call(method, obj(name))
		release(name)
		forget(name)
	}
}

func forget(name uint32) {
	for k, v := range st.textures {
		if v == name {
			delete(st.textures, k)
		}
	}
	for k, v := range st.buffers {
		if v == name {
			delete(st.buffers, k)
		}
	}
	if st.vao == name {
		st.vao = 0
	}
}

func bytesAt(data unsafe.Pointer, size int) []byte {
	return unsafe.Slice((*byte)(data), size)
}

func upload(b []byte) js.Value {
	if len(b) > scratchMax {
		big := js.Global().Get("Uint8Array").New(len(b))
		js.CopyBytesToJS(big, b)
		return big
	}
	if scratchLen < len(b) {
		scratchLen = max(len(b), min(scratchMax, 2*scratchLen))
		scratch = js.Global().Get("Uint8Array").New(scratchLen)
	}
	js.CopyBytesToJS(scratch, b)
	return scratch
}

func cstring(p *uint8) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

func writeLog(s string, bufSize int32, length *int32, out *uint8) {
	if out == nil || bufSize <= 0 {
		return
	}
	buf := unsafe.Slice((*byte)(out), int(bufSize))
	n := copy(buf[:len(buf)-1], s)
	buf[n] = 0
	if length != nil {
		*length = int32(n)
	}
}

func ActiveTexture(texture uint32) {
	if st.unit != texture {
		st.unit = texture
		call("activeTexture", texture)
	}
}
func AttachShader(program, shader uint32) { call("attachShader", obj(program), obj(shader)) }
func BindBuffer(target, buffer uint32) {
	if cur, ok := st.buffers[target]; ok && cur == buffer {
		return
	}
	st.buffers[target] = buffer
	call("bindBuffer", target, obj(buffer))
}
func BindFramebuffer(target, framebuffer uint32) {
	call("bindFramebuffer", target, obj(framebuffer))
}
func BindTexture(target, texture uint32) {
	key := st.unit<<16 | target
	if cur, ok := st.textures[key]; ok && cur == texture {
		return
	}
	st.textures[key] = texture
	call("bindTexture", target, obj(texture))
}
func BindVertexArray(array uint32) {
	if st.vao == array {
		return
	}
	st.vao = array
	call("bindVertexArray", obj(array))
}
func BlendFunc(sfactor, dfactor uint32)           { call("blendFunc", sfactor, dfactor) }
func Clear(mask uint32)                           { call("clear", mask) }
func ClearColor(r, g, b, a float32)               { call("clearColor", r, g, b, a) }
func CompileShader(shader uint32)                 { call("compileShader", obj(shader)) }
func CreateProgram() uint32                       { return alloc(call("createProgram")) }
func CreateShader(xtype uint32) uint32            { return alloc(call("createShader", xtype)) }
func DeleteFramebuffers(n int32, fbs *uint32)     { del(n, fbs, "deleteFramebuffer") }
func DeleteTextures(n int32, textures *uint32)    { del(n, textures, "deleteTexture") }
func Disable(cap uint32)                          { call("disable", cap) }
func DrawArrays(mode uint32, first, count int32)  { call("drawArrays", mode, first, count) }
func Enable(cap uint32)                           { call("enable", cap) }
func EnableVertexAttribArray(index uint32)        { call("enableVertexAttribArray", index) }
func GenBuffers(n int32, buffers *uint32)         { gen(n, buffers, "createBuffer") }
func GenFramebuffers(n int32, fbs *uint32)        { gen(n, fbs, "createFramebuffer") }
func GenTextures(n int32, textures *uint32)       { gen(n, textures, "createTexture") }
func GenVertexArrays(n int32, arrays *uint32)     { gen(n, arrays, "createVertexArray") }
func LinkProgram(program uint32)                  { call("linkProgram", obj(program)) }
func Scissor(x, y, width, height int32)           { call("scissor", x, y, width, height) }
func TexParameteri(target, pname uint32, p int32) { call("texParameteri", target, pname, p) }
func PixelStorei(pname uint32, param int32)       { call("pixelStorei", pname, param) }
func Uniform1i(location int32, v0 int32)          { call("uniform1i", obj(uint32(location)), v0) }
func VertexAttribDivisor(index, divisor uint32)   { call("vertexAttribDivisor", index, divisor) }
func Viewport(x, y, width, height int32)          { call("viewport", x, y, width, height) }

func UseProgram(program uint32) {
	if st.program == program {
		return
	}
	st.program = program
	call("useProgram", obj(program))
}

func uniformSame(location int32, v [4]float32) bool {
	if cur, ok := st.values[location]; ok && cur == v {
		return true
	}
	st.values[location] = v
	return false
}

func Uniform1f(location int32, v0 float32) {
	if !uniformSame(location, [4]float32{v0}) {
		call("uniform1f", obj(uint32(location)), v0)
	}
}

func Uniform2f(location int32, v0, v1 float32) {
	if !uniformSame(location, [4]float32{v0, v1}) {
		call("uniform2f", obj(uint32(location)), v0, v1)
	}
}

func DeleteProgram(program uint32) {
	call("deleteProgram", obj(program))
	release(program)
	for _, loc := range uniforms[program] {
		release(loc)
		delete(st.values, int32(loc))
	}
	delete(uniforms, program)
	if st.program == program {
		st.program = 0
	}
}

func DeleteShader(shader uint32) {
	call("deleteShader", obj(shader))
	release(shader)
}

func Uniform4f(location int32, v0, v1, v2, v3 float32) {
	if !uniformSame(location, [4]float32{v0, v1, v2, v3}) {
		call("uniform4f", obj(uint32(location)), v0, v1, v2, v3)
	}
}

func DrawArraysInstanced(mode uint32, first, count, instancecount int32) {
	call("drawArraysInstanced", mode, first, count, instancecount)
}

var colorOf = map[bool]js.Value{}

func InvalidateColor(target uint32, canvas bool) {
	list, ok := colorOf[canvas]
	if !ok {
		name := 0x8CE0
		if canvas {
			name = 0x1800
		}
		list = js.ValueOf([]any{name})
		colorOf[canvas] = list
	}
	call("invalidateFramebuffer", target, list)
}

func BlitFramebuffer(srcX0, srcY0, srcX1, srcY1, dstX0, dstY0, dstX1, dstY1 int32, mask, filter uint32) {
	call("blitFramebuffer", srcX0, srcY0, srcX1, srcY1, dstX0, dstY0, dstX1, dstY1, mask, filter)
}

func FramebufferTexture2D(target, attachment, textarget, texture uint32, level int32) {
	call("framebufferTexture2D", target, attachment, textarget, obj(texture), level)
}

func VertexAttribPointerWithOffset(index uint32, size int32, xtype uint32, normalized bool, stride int32, offset uintptr) {
	call("vertexAttribPointer", index, size, xtype, normalized, stride, int(offset))
}

func BufferData(target uint32, size int, data unsafe.Pointer, usage uint32) {
	if data == nil {
		call("bufferData", target, size, usage)
		return
	}
	call("bufferData", target, upload(bytesAt(data, size)), usage, 0, size)
}

func BufferSubData(target uint32, offset, size int, data unsafe.Pointer) {
	call("bufferSubData", target, offset, upload(bytesAt(data, size)), 0, size)
}

// formats here are always RGBA with UNSIGNED_BYTE, which gives the byte
// count that go-gl's pointer signature leaves out
func TexImage2D(target uint32, level, internalformat, width, height, border int32, format, xtype uint32, pixels unsafe.Pointer) {
	if pixels == nil {
		call("texImage2D", target, level, internalformat, width, height, border, format, xtype, js.Null())
		return
	}
	call("texImage2D", target, level, internalformat, width, height, border, format, xtype,
		upload(bytesAt(pixels, int(width)*int(height)*texelBytes(format))), 0)
}

func GetInteger(pname uint32) int { return call("getParameter", pname).Int() }

func TexSubImage2D(target uint32, level, xoffset, yoffset, width, height int32, format, xtype uint32, pixels unsafe.Pointer) {
	call("texSubImage2D", target, level, xoffset, yoffset, width, height, format, xtype,
		upload(bytesAt(pixels, int(width)*int(height)*texelBytes(format))), 0)
}

func texelBytes(format uint32) int {
	if format == RED {
		return 1
	}
	return 4
}

func TexSubImageSource(target uint32, level, xoffset, yoffset int32, format, xtype uint32, source js.Value) {
	call("texSubImage2D", target, level, xoffset, yoffset, format, xtype, source)
}

func ReadPixels(x, y, width, height int32, format, xtype uint32, pixels unsafe.Pointer) {
	n := int(width) * int(height) * 4
	dst := js.Global().Get("Uint8Array").New(n)
	call("readPixels", x, y, width, height, format, xtype, dst)
	js.CopyBytesToGo(bytesAt(pixels, n), dst)
}

func ShaderSource(shader uint32, count int32, xstring **uint8, length *int32) {
	src := ""
	ptrs := unsafe.Slice(xstring, int(count))
	for _, p := range ptrs {
		src += cstring(p)
	}
	call("shaderSource", obj(shader), src)
}

func GetShaderiv(shader, pname uint32, params *int32) {
	switch pname {
	case COMPILE_STATUS:
		*params = FALSE
		if call("getShaderParameter", obj(shader), pname).Bool() {
			*params = 1
		}
	case INFO_LOG_LENGTH:
		*params = int32(len(call("getShaderInfoLog", obj(shader)).String())) + 1
	}
}

func GetProgramiv(program, pname uint32, params *int32) {
	switch pname {
	case LINK_STATUS:
		*params = FALSE
		if call("getProgramParameter", obj(program), pname).Bool() {
			*params = 1
		}
	case INFO_LOG_LENGTH:
		*params = int32(len(call("getProgramInfoLog", obj(program)).String())) + 1
	}
}

func GetShaderInfoLog(shader uint32, bufSize int32, length *int32, infoLog *uint8) {
	writeLog(call("getShaderInfoLog", obj(shader)).String(), bufSize, length, infoLog)
}

func GetProgramInfoLog(program uint32, bufSize int32, length *int32, infoLog *uint8) {
	writeLog(call("getProgramInfoLog", obj(program)).String(), bufSize, length, infoLog)
}

func GetUniformLocation(program uint32, name *uint8) int32 {
	loc := call("getUniformLocation", obj(program), cstring(name))
	if loc.IsNull() {
		return -1
	}
	id := alloc(loc)
	uniforms[program] = append(uniforms[program], id)
	return int32(id)
}

func Ptr(data any) unsafe.Pointer {
	switch v := data.(type) {
	case nil:
		return nil
	case []float32:
		if len(v) == 0 {
			return nil
		}
		return unsafe.Pointer(&v[0])
	case []byte:
		if len(v) == 0 {
			return nil
		}
		return unsafe.Pointer(&v[0])
	}
	panic("glx: unsupported Ptr type")
}

func Str(s string) *uint8 {
	if len(s) == 0 || s[len(s)-1] != 0 {
		panic("glx: Str needs a NUL-terminated string")
	}
	return unsafe.StringData(s)
}

func Strs(strs ...string) (**uint8, func()) {
	ptrs := make([]*uint8, len(strs))
	for i, s := range strs {
		ptrs[i] = Str(s)
	}
	return &ptrs[0], func() {}
}
