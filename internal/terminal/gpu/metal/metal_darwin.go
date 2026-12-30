package metal

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -fmodules
#cgo LDFLAGS: -framework Metal -framework QuartzCore -framework Cocoa
#include <stdlib.h>
#include <pthread.h>
static uintptr_t current_thread(void) { return (uintptr_t)pthread_self(); }

#import <Metal/Metal.h>
#import <QuartzCore/CAMetalLayer.h>
#import <Cocoa/Cocoa.h>
#include <stdatomic.h>
#include <stdio.h>
#include <string.h>
#include "metal_darwin.h"

#define IN_FLIGHT 3

static NSString *const blitSrc =
	@"#include <metal_stdlib>\n"
	 "using namespace metal;\n"
	 "struct V { float4 pos [[position]]; float2 uv; };\n"
	 "vertex V blit_v(uint vid [[vertex_id]]) {\n"
	 "  float2 p = float2(vid & 1, vid >> 1);\n"
	 "  V o; o.pos = float4(p.x * 2.0 - 1.0, 1.0 - p.y * 2.0, 0.0, 1.0); o.uv = p; return o;\n"
	 "}\n"
	 "fragment float4 blit_f(V in [[stage_in]], texture2d<float> t [[texture(0)]]) {\n"
	 "  constexpr sampler s(filter::nearest, address::clamp_to_edge);\n"
	 "  return t.sample(s, in.uv);\n"
	 "}\n"
	 "fragment float4 erase_f() { return float4(0.0); }\n";

@interface Ctx : NSObject {
@public
	id<MTLDevice> dev;
	id<MTLCommandQueue> queue;
	CAMetalLayer *layer;
	id<MTLCommandBuffer> cb;
	id<MTLRenderCommandEncoder> enc;
	id<CAMetalDrawable> drawable;
	id<MTLTexture> encTarget;
	id<MTLBuffer> quad;
	id<MTLBuffer> arena[IN_FLIGHT];
	NSUInteger arenaUsed;
	// buffers are released on this thread when the frame's slot is reused,
	// because if the command buffer released them last they would be freed on
	// Metal's completion thread, which has no autorelease pool
	NSMutableArray *keep[IN_FLIGHT];
	int frame;
	dispatch_semaphore_t inflight;
	atomic_int *lost;
	id<MTLSamplerState> linear, nearest;
	id<MTLRenderPipelineState> blitRGBA, blitBGRA;
	id<MTLRenderPipelineState> eraseRGBA, eraseBGRA;
}
@end
@implementation Ctx
@end

static char *errdup(NSError *e, const char *what) {
	NSString *s = [NSString stringWithFormat:@"%s: %@", what, e ? e.localizedDescription : @"unknown error"];
	return strdup(s.UTF8String);
}

static id<MTLRenderPipelineState> blitPipeline(Ctx *c, id<MTLLibrary> lib, NSString *frag, MTLPixelFormat f, NSError **e) {
	MTLRenderPipelineDescriptor *d = [MTLRenderPipelineDescriptor new];
	d.vertexFunction = [lib newFunctionWithName:@"blit_v"];
	d.fragmentFunction = [lib newFunctionWithName:frag];
	d.colorAttachments[0].pixelFormat = f;
	return [c->dev newRenderPipelineStateWithDescriptor:d error:e];
}

void *mtl_new(void *nswindow, char **err) {
	@autoreleasepool {
		Ctx *c = [Ctx new];
		c->dev = MTLCreateSystemDefaultDevice();
		if (!c->dev) {
			*err = strdup("metal: no device");
			return NULL;
		}
		c->queue = [c->dev newCommandQueue];
		c->inflight = dispatch_semaphore_create(IN_FLIGHT);
		c->lost = calloc(1, sizeof *c->lost);
		float unit[] = {0, 0, 1, 0, 0, 1, 1, 1};
		c->quad = [c->dev newBufferWithBytes:unit length:sizeof unit options:MTLResourceStorageModeShared];
		for (int i = 0; i < IN_FLIGHT; i++) {
			c->arena[i] = [c->dev newBufferWithLength:1 << 20 options:MTLResourceStorageModeShared];
			c->keep[i] = [NSMutableArray new];
			if (!c->arena[i]) {
				*err = strdup("metal: buffer allocation failed");
				return NULL;
			}
		}
		MTLSamplerDescriptor *sd = [MTLSamplerDescriptor new];
		sd.sAddressMode = sd.tAddressMode = MTLSamplerAddressModeClampToEdge;
		sd.minFilter = sd.magFilter = MTLSamplerMinMagFilterLinear;
		c->linear = [c->dev newSamplerStateWithDescriptor:sd];
		sd.minFilter = sd.magFilter = MTLSamplerMinMagFilterNearest;
		c->nearest = [c->dev newSamplerStateWithDescriptor:sd];

		NSError *e = nil;
		id<MTLLibrary> lib = [c->dev newLibraryWithSource:blitSrc options:nil error:&e];
		if (!lib) {
			*err = errdup(e, "metal: blit library");
			return NULL;
		}
		c->blitRGBA = blitPipeline(c, lib, @"blit_f", MTLPixelFormatRGBA8Unorm, &e);
		c->blitBGRA = blitPipeline(c, lib, @"blit_f", MTLPixelFormatBGRA8Unorm, &e);
		c->eraseRGBA = blitPipeline(c, lib, @"erase_f", MTLPixelFormatRGBA8Unorm, &e);
		c->eraseBGRA = blitPipeline(c, lib, @"erase_f", MTLPixelFormatBGRA8Unorm, &e);
		if (!c->blitRGBA || !c->blitBGRA || !c->eraseRGBA || !c->eraseBGRA) {
			*err = errdup(e, "metal: blit pipeline");
			return NULL;
		}

		if (nswindow) {
			NSWindow *win = (__bridge NSWindow *)nswindow;
			CAMetalLayer *l = [CAMetalLayer layer];
			l.device = c->dev;
			l.pixelFormat = MTLPixelFormatBGRA8Unorm;
			l.framebufferOnly = YES;
			l.maximumDrawableCount = 3;
			l.displaySyncEnabled = YES;
			l.contentsScale = win.backingScaleFactor;
			l.opaque = win.isOpaque;
			NSView *v = win.contentView;
			v.wantsLayer = YES;
			v.layer = l;
			c->layer = l;
		}
		return (__bridge_retained void *)c;
	}
}

void mtl_release(void *obj) {
	@autoreleasepool {
		if (obj)
			CFRelease(obj);
	}
}

void mtl_release_later(void *ctx, void *obj) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		if (obj)
			[c->keep[c->frame] addObject:(__bridge_transfer id)obj];
	}
}

// the SDK deprecates this because Apple silicon can't lose its GPU, an Intel
// Mac still loses an unplugged eGPU
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
static const NSInteger deviceRemoved = MTLCommandBufferErrorDeviceRemoved;
#pragma clang diagnostic pop

static void ensureCB(Ctx *c) {
	if (c->cb)
		return;
	dispatch_semaphore_wait(c->inflight, DISPATCH_TIME_FOREVER);
	c->frame = (c->frame + 1) % IN_FLIGHT;
	[c->keep[c->frame] removeAllObjects];
	c->arenaUsed = 0;
	c->cb = [c->queue commandBuffer];
	dispatch_semaphore_t s = c->inflight;
	atomic_int *lost = c->lost;
	[c->cb addCompletedHandler:^(id<MTLCommandBuffer> done) {
		if (done.status == MTLCommandBufferStatusError && done.error.code == deviceRemoved && !atomic_exchange(lost, 1))
			fprintf(stderr, "metal: GPU removed, drawing stopped\n");
		dispatch_semaphore_signal(s);
	}];
}

static void stop(Ctx *c, const char *what) {
	if (!atomic_exchange(c->lost, 1))
		fprintf(stderr, "metal: %s failed, drawing stopped\n", what);
}

static id<MTLBuffer> arenaAlloc(Ctx *c, const void *p, NSUInteger n, NSUInteger *off) {
	NSUInteger o = (c->arenaUsed + 255) & ~(NSUInteger)255;
	id<MTLBuffer> b = c->arena[c->frame];
	if (o + n > b.length) {
		NSUInteger sz = b.length * 2;
		while (sz < n)
			sz *= 2;
		b = [c->dev newBufferWithLength:sz options:MTLResourceStorageModeShared];
		if (!b) {
			stop(c, "buffer allocation");
			return nil;
		}
		[c->keep[c->frame] addObject:c->arena[c->frame]];
		c->arena[c->frame] = b;
		o = 0;
	}
	memcpy((char *)b.contents + o, p, n);
	c->arenaUsed = o + n;
	*off = o;
	return b;
}

void *mtl_texture(void *ctx, int w, int h, int bpp) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		MTLTextureDescriptor *d = [MTLTextureDescriptor texture2DDescriptorWithPixelFormat:bpp == 1 ? MTLPixelFormatR8Unorm : MTLPixelFormatRGBA8Unorm
		                                                                             width:w
		                                                                            height:h
		                                                                         mipmapped:NO];
		d.usage = MTLTextureUsageShaderRead | MTLTextureUsageRenderTarget;
		d.storageMode = MTLStorageModePrivate;
		id<MTLTexture> t = [c->dev newTextureWithDescriptor:d];
		return t ? (__bridge_retained void *)t : NULL;
	}
}

void mtl_end(void *ctx) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		if (c->enc) {
			[c->enc endEncoding];
			c->enc = nil;
			c->encTarget = nil;
		}
	}
}

int mtl_write(void *ctx, void *tex, const void *pix, int w, int y0, int h, int bpp) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		mtl_end(ctx);
		ensureCB(c);
		id<MTLBuffer> staging = [c->dev newBufferWithBytes:pix length:(NSUInteger)w * h * bpp options:MTLResourceStorageModeShared];
		if (!staging)
			return 0;
		[c->keep[c->frame] addObject:staging];
		id<MTLBlitCommandEncoder> b = [c->cb blitCommandEncoder];
		[b copyFromBuffer:staging
		           sourceOffset:0
		      sourceBytesPerRow:(NSUInteger)w * bpp
		    sourceBytesPerImage:(NSUInteger)w * h * bpp
		             sourceSize:MTLSizeMake(w, h, 1)
		              toTexture:(__bridge id<MTLTexture>)tex
		       destinationSlice:0
		       destinationLevel:0
		      destinationOrigin:MTLOriginMake(0, y0, 0)];
		[b endEncoding];
		return 1;
	}
}

void *mtl_pipeline(void *ctx, const char *vsrc, const char *ventry, const char *fsrc, const char *fentry,
                   int instanced, char **err) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		NSError *e = nil;
		id<MTLLibrary> vl = [c->dev newLibraryWithSource:@(vsrc) options:nil error:&e];
		if (!vl) {
			*err = errdup(e, "metal vertex");
			return NULL;
		}
		id<MTLLibrary> fl = [c->dev newLibraryWithSource:@(fsrc) options:nil error:&e];
		if (!fl) {
			*err = errdup(e, "metal fragment");
			return NULL;
		}
		MTLVertexDescriptor *vd = [MTLVertexDescriptor vertexDescriptor];
		vd.attributes[0].format = MTLVertexFormatFloat2;
		vd.attributes[0].bufferIndex = 1;
		vd.layouts[1].stride = 8;
		if (instanced) {
			for (int i = 0; i < 7; i++) {
				vd.attributes[1 + i].format = MTLVertexFormatFloat4;
				vd.attributes[1 + i].offset = i * 16;
				vd.attributes[1 + i].bufferIndex = 2;
			}
			vd.layouts[2].stride = 7 * 16;
			vd.layouts[2].stepFunction = MTLVertexStepFunctionPerInstance;
		}
		MTLRenderPipelineDescriptor *d = [MTLRenderPipelineDescriptor new];
		d.vertexFunction = [vl newFunctionWithName:@(ventry)];
		d.fragmentFunction = [fl newFunctionWithName:@(fentry)];
		d.vertexDescriptor = vd;
		MTLRenderPipelineColorAttachmentDescriptor *a = d.colorAttachments[0];
		a.pixelFormat = MTLPixelFormatRGBA8Unorm;
		a.blendingEnabled = YES;
		a.sourceRGBBlendFactor = a.sourceAlphaBlendFactor = MTLBlendFactorOne;
		a.destinationRGBBlendFactor = a.destinationAlphaBlendFactor = MTLBlendFactorOneMinusSourceAlpha;
		id<MTLRenderPipelineState> p = [c->dev newRenderPipelineStateWithDescriptor:d error:&e];
		if (!p) {
			*err = errdup(e, "metal pipeline");
			return NULL;
		}
		return (__bridge_retained void *)p;
	}
}

int mtl_begin(void *ctx, void *tex, int w, int h, int load, float r, float g, float b, float a) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		mtl_end(ctx);
		ensureCB(c);
		id<MTLTexture> t;
		if (tex) {
			t = (__bridge id<MTLTexture>)tex;
		} else {
			if (!c->layer)
				return 0;
			if (!c->drawable) {
				CGSize want = CGSizeMake(w, h);
				if (!CGSizeEqualToSize(c->layer.drawableSize, want))
					c->layer.drawableSize = want;
				c->drawable = [c->layer nextDrawable];
				if (!c->drawable)
					return 0;
			}
			t = c->drawable.texture;
		}
		MTLRenderPassDescriptor *pd = [MTLRenderPassDescriptor renderPassDescriptor];
		pd.colorAttachments[0].texture = t;
		pd.colorAttachments[0].loadAction = load == 1 ? MTLLoadActionClear : (load == 2 ? MTLLoadActionDontCare : MTLLoadActionLoad);
		pd.colorAttachments[0].clearColor = MTLClearColorMake(r, g, b, a);
		pd.colorAttachments[0].storeAction = MTLStoreActionStore;
		c->enc = [c->cb renderCommandEncoderWithDescriptor:pd];
		c->encTarget = t;
		[c->enc setVertexBuffer:c->quad offset:0 atIndex:1];
		return 1;
	}
}

void mtl_scissor(void *ctx, int on, int x, int y, int w, int h) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		if (!c->enc)
			return;
		int tw = (int)c->encTarget.width, th = (int)c->encTarget.height;
		if (!on) {
			x = 0, y = 0, w = tw, h = th;
		}
		int x1 = x + w, y1 = y + h;
		x = x < 0 ? 0 : (x > tw ? tw : x);
		y = y < 0 ? 0 : (y > th ? th : y);
		x1 = x1 < x ? x : (x1 > tw ? tw : x1);
		y1 = y1 < y ? y : (y1 > th ? th : y1);
		[c->enc setScissorRect:(MTLScissorRect){(NSUInteger)x, (NSUInteger)y, (NSUInteger)(x1 - x), (NSUInteger)(y1 - y)}];
	}
}

void mtl_draw(void *ctx, void *pipe, void **tex, const int *nearest, int ntex, const void *vub, int vlen,
              const void *fub, int flen, const void *inst, int instBytes, int count, int instanced) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		id<MTLRenderCommandEncoder> e = c->enc;
		[e setRenderPipelineState:(__bridge id<MTLRenderPipelineState>)pipe];
		if (vlen > 0)
			[e setVertexBytes:vub length:vlen atIndex:0];
		if (flen > 0)
			[e setFragmentBytes:fub length:flen atIndex:0];
		for (int i = 0; i < ntex; i++) {
			if (!tex[i])
				continue;
			[e setFragmentTexture:(__bridge id<MTLTexture>)tex[i] atIndex:i];
			[e setFragmentSamplerState:nearest[i] ? c->nearest : c->linear atIndex:i];
		}
		if (instanced) {
			if (instBytes <= 4096) {
				[e setVertexBytes:inst length:instBytes atIndex:2];
			} else {
				NSUInteger off;
				id<MTLBuffer> b = arenaAlloc(c, inst, instBytes, &off);
				if (!b)
					return;
				[e setVertexBuffer:b offset:off atIndex:2];
			}
			[e drawPrimitives:MTLPrimitiveTypeTriangleStrip vertexStart:0 vertexCount:4 instanceCount:count];
		} else {
			[e drawPrimitives:MTLPrimitiveTypeTriangleStrip vertexStart:0 vertexCount:4];
		}
	}
}

void mtl_copy(void *ctx, void *src) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		id<MTLRenderCommandEncoder> e = c->enc;
		BOOL bgra = c->encTarget.pixelFormat == MTLPixelFormatBGRA8Unorm;
		[e setRenderPipelineState:bgra ? c->blitBGRA : c->blitRGBA];
		[e setFragmentTexture:(__bridge id<MTLTexture>)src atIndex:0];
		[e drawPrimitives:MTLPrimitiveTypeTriangleStrip vertexStart:0 vertexCount:4];
	}
}

void mtl_erase(void *ctx) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		id<MTLRenderCommandEncoder> e = c->enc;
		BOOL bgra = c->encTarget.pixelFormat == MTLPixelFormatBGRA8Unorm;
		[e setRenderPipelineState:bgra ? c->eraseBGRA : c->eraseRGBA];
		[e drawPrimitives:MTLPrimitiveTypeTriangleStrip vertexStart:0 vertexCount:4];
	}
}

static id<MTLCommandBuffer> submit(Ctx *c, BOOL wait, BOOL *presented) {
	if (!c->cb)
		return nil;
	if (c->drawable) {
		[c->cb presentDrawable:c->drawable];
		c->drawable = nil;
		if (presented)
			*presented = YES;
	}
	id<MTLCommandBuffer> cb = c->cb;
	c->cb = nil;
	[cb commit];
	if (wait)
		[cb waitUntilCompleted];
	return cb;
}

int mtl_read(void *ctx, void *tex, void *out, int w, int h, int bpp) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		mtl_end(ctx);
		ensureCB(c);
		NSUInteger n = (NSUInteger)w * h * bpp;
		id<MTLBuffer> buf = [c->dev newBufferWithLength:n options:MTLResourceStorageModeShared];
		if (!buf)
			return 0;
		[c->keep[c->frame] addObject:buf];
		id<MTLBlitCommandEncoder> b = [c->cb blitCommandEncoder];
		[b copyFromTexture:(__bridge id<MTLTexture>)tex
		                 sourceSlice:0
		                 sourceLevel:0
		                sourceOrigin:MTLOriginMake(0, 0, 0)
		                  sourceSize:MTLSizeMake(w, h, 1)
		                    toBuffer:buf
		           destinationOffset:0
		      destinationBytesPerRow:(NSUInteger)w * bpp
		    destinationBytesPerImage:n];
		[b endEncoding];
		if (submit(c, YES, NULL).status != MTLCommandBufferStatusCompleted)
			return 0;
		memcpy(out, buf.contents, n);
		return 1;
	}
}

int mtl_present(void *ctx) {
	@autoreleasepool {
		Ctx *c = (__bridge Ctx *)ctx;
		mtl_end(ctx);
		BOOL presented = NO;
		submit(c, NO, &presented);
		return presented;
	}
}

int mtl_is_lost(void *ctx) {
	Ctx *c = (__bridge Ctx *)ctx;
	return atomic_load(c->lost);
}

void *mtl_device(void *ctx) {
	Ctx *c = (__bridge Ctx *)ctx;
	return (__bridge void *)c->dev;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/shaderx"
)

type texture struct {
	handle  unsafe.Pointer
	w, h    int
	nearest bool
	format  gpu.Format
}

func (t *texture) Size() (int, int) { return t.w, t.h }

type pipeline struct {
	handle    unsafe.Pointer
	u         *shaderx.Uniforms
	instanced bool
}

func (p *pipeline) Set(name string, v ...float32) { p.u.Set(name, v...) }

type Device struct {
	ctx          unsafe.Pointer
	target       *texture
	tw, th       int
	open         bool
	pendingClear *[4]float32
	overwrite    bool
	scissor      *[4]int32
	// on the device so Draw's cgo call does not allocate
	drawTex     [gpu.MaxTextures]unsafe.Pointer
	drawNearest [gpu.MaxTextures]C.int
}

func New(nswindow unsafe.Pointer) (*Device, error) {
	var cerr *C.char
	ctx := C.mtl_new(nswindow, &cerr)
	if ctx == nil {
		defer C.free(unsafe.Pointer(cerr))
		return nil, errors.New(C.GoString(cerr))
	}
	return &Device{ctx: ctx}, nil
}

// every Apple silicon GPU family supports 16384
func (d *Device) MaxTextureSize() int { return 16384 }

func (d *Device) NewTexture(w, h int, f gpu.Filter, fm gpu.Format) (gpu.Texture, error) {
	if d.Lost() {
		return nil, errLost
	}
	t := C.mtl_texture(d.ctx, C.int(w), C.int(h), C.int(fm.Bytes()))
	if t == nil {
		return nil, fmt.Errorf("metal: allocating a %dx%d texture failed", w, h)
	}
	return &texture{handle: t, w: w, h: h, nearest: f == gpu.Nearest, format: fm}, nil
}

func (d *Device) WriteTexture(t gpu.Texture, y0 int, rows []byte) error {
	if d.Lost() {
		return errLost
	}
	tt := t.(*texture)
	n := len(rows) / (tt.w * tt.format.Bytes())
	if n == 0 {
		return nil
	}
	if y0 < 0 || y0+n > tt.h {
		panic("metal: WriteTexture rows outside the texture")
	}
	d.open = false
	if C.mtl_write(d.ctx, tt.handle, unsafe.Pointer(&rows[0]), C.int(tt.w), C.int(y0), C.int(n), C.int(tt.format.Bytes())) == 0 {
		return fmt.Errorf("metal: uploading %d rows failed", n)
	}
	return nil
}

func (d *Device) DeleteTexture(t gpu.Texture) { C.mtl_release_later(d.ctx, t.(*texture).handle) }

func (d *Device) Native() unsafe.Pointer { return C.mtl_device(d.ctx) }

func (d *Device) WrapTexture(handle unsafe.Pointer, w, h int) (gpu.Texture, error) {
	if d.Lost() {
		return nil, errLost
	}
	return &texture{handle: handle, w: w, h: h}, nil
}

func (d *Device) Retire(obj unsafe.Pointer) { C.mtl_release_later(d.ctx, obj) }

func (d *Device) NewPipeline(vert, frag string, instanced bool) (gpu.Pipeline, error) {
	if d.Lost() {
		return nil, errLost
	}
	vm, err := shaderx.Compile(shaderx.Vertex, vert, shaderx.MSL)
	if err != nil {
		return nil, err
	}
	fm, err := shaderx.Compile(shaderx.Fragment, frag, shaderx.MSL)
	if err != nil {
		return nil, err
	}
	vs, ve, fs, fe := C.CString(vm.MSL), C.CString(vm.MSLEntry), C.CString(fm.MSL), C.CString(fm.MSLEntry)
	defer func() {
		C.free(unsafe.Pointer(vs))
		C.free(unsafe.Pointer(ve))
		C.free(unsafe.Pointer(fs))
		C.free(unsafe.Pointer(fe))
	}()
	inst := C.int(0)
	if instanced {
		inst = 1
	}
	var cerr *C.char
	h := C.mtl_pipeline(d.ctx, vs, ve, fs, fe, inst, &cerr)
	if h == nil {
		defer C.free(unsafe.Pointer(cerr))
		return nil, errors.New(C.GoString(cerr))
	}
	return &pipeline{handle: h, u: shaderx.NewUniforms(vm, fm), instanced: instanced}, nil
}

func (d *Device) DeletePipeline(p gpu.Pipeline) { C.mtl_release_later(d.ctx, p.(*pipeline).handle) }

func (d *Device) flushPending() {
	if d.pendingClear != nil {
		d.ensureOpen()
	}
	C.mtl_end(d.ctx)
	d.open = false
}

func (d *Device) ensureOpen() bool {
	if d.open {
		return true
	}
	var ptr unsafe.Pointer
	if d.target != nil {
		ptr = d.target.handle
	}
	load, c := C.int(0), [4]float32{}
	switch {
	case d.pendingClear != nil:
		load, c = 1, *d.pendingClear
	case d.overwrite:
		load = 2
	}
	if C.mtl_begin(d.ctx, ptr, C.int(d.tw), C.int(d.th), load,
		C.float(c[0]), C.float(c[1]), C.float(c[2]), C.float(c[3])) == 0 {
		return false
	}
	d.pendingClear = nil
	d.open = true
	d.applyScissor()
	return true
}

func (d *Device) applyScissor() {
	if s := d.scissor; s != nil {
		C.mtl_scissor(d.ctx, 1, C.int(s[0]), C.int(s[1]), C.int(s[2]), C.int(s[3]))
	} else {
		C.mtl_scissor(d.ctx, 0, 0, 0, 0, 0)
	}
}

func (d *Device) SetTarget(t gpu.Texture, devW, devH int) {
	if d.Lost() {
		return
	}
	d.flushPending()
	d.target = nil
	d.tw, d.th = devW, devH
	if t != nil {
		d.target = t.(*texture)
		d.tw, d.th = d.target.w, d.target.h
	}
}

func (d *Device) Clear(r, g, b, a float32) {
	if d.Lost() {
		return
	}
	C.mtl_end(d.ctx)
	d.open = false
	d.pendingClear = &[4]float32{r, g, b, a}
}

func (d *Device) SetScissor(r *[4]int32) {
	if d.Lost() {
		return
	}
	d.scissor = r
	if d.open {
		d.applyScissor()
	}
}

func (d *Device) Draw(p gpu.Pipeline, tex gpu.Textures, inst []float32, count int) {
	if d.Lost() {
		return
	}
	if !d.ensureOpen() {
		return
	}
	pp := p.(*pipeline)
	ptrs, nearest := &d.drawTex, &d.drawNearest
	for i, t := range tex {
		ptrs[i], nearest[i] = nil, 0
		if t == nil {
			continue
		}
		tt := t.(*texture)
		ptrs[i] = tt.handle
		if tt.nearest {
			nearest[i] = 1
		}
	}
	var vub, fub, ip unsafe.Pointer
	if len(pp.u.Vert) > 0 {
		vub = unsafe.Pointer(&pp.u.Vert[0])
	}
	if len(pp.u.Frag) > 0 {
		fub = unsafe.Pointer(&pp.u.Frag[0])
	}
	instanced := C.int(0)
	if pp.instanced {
		instanced = 1
		ip = unsafe.Pointer(&inst[0])
	}
	C.mtl_draw(d.ctx, pp.handle, &ptrs[0], &nearest[0], gpu.MaxTextures, vub, C.int(len(pp.u.Vert)), fub, C.int(len(pp.u.Frag)),
		ip, C.int(len(inst)*4), C.int(count), instanced)
	runtime.KeepAlive(inst)
}

func (d *Device) Copy(src gpu.Texture) {
	if d.Lost() {
		return
	}
	d.overwrite = true
	ok := d.ensureOpen()
	d.overwrite = false
	if !ok {
		return
	}
	C.mtl_scissor(d.ctx, 0, 0, 0, 0, 0)
	C.mtl_copy(d.ctx, src.(*texture).handle)
	d.applyScissor()
}

func (d *Device) Erase() bool {
	if d.Lost() || !d.ensureOpen() {
		return false
	}
	C.mtl_erase(d.ctx)
	return true
}

// Metal's clip space is y-up with row 0 at the top, so every target draws
// top-down the same way
func (d *Device) FlipY(layer bool) float32 { return -1 }

func (d *Device) ReadPixels(t gpu.Texture) ([]byte, error) {
	if d.Lost() {
		return nil, errLost
	}
	d.flushPending()
	tt := t.(*texture)
	out := make([]byte, tt.w*tt.h*tt.format.Bytes())
	if C.mtl_read(d.ctx, tt.handle, unsafe.Pointer(&out[0]), C.int(tt.w), C.int(tt.h), C.int(tt.format.Bytes())) == 0 {
		return nil, errors.New("metal: readback command buffer failed")
	}
	return out, nil
}

func (d *Device) Lost() bool { return C.mtl_is_lost(d.ctx) != 0 }

func (d *Device) Present() bool {
	if d.Lost() {
		return false
	}
	d.flushPending()
	return C.mtl_present(d.ctx) != 0
}

func currentThread() uintptr { return uintptr(C.current_thread()) }

var errLost = errors.New("metal: drawing stopped after a device error")
