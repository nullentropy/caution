#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

int cautionShapeHit(void *nswindow, double x, double y);

static NSPoint lastMouse;
static BOOL shapeStale;
static CGFloat shapeTop;

static NSRect constrainShaped(id self, SEL cmd, NSRect frame, NSScreen *screen) {
	NSScreen *s = screen ? screen : [(NSWindow *)self screen];
	if (!s)
		return frame;
	CGFloat limit = NSMaxY(s.visibleFrame) + shapeTop;
	if (NSMaxY(frame) > limit)
		frame.origin.y = limit - frame.size.height;
	return frame;
}

static void hitTest(void *nswindow) {
	NSWindow *w = (__bridge NSWindow *)nswindow;
	NSPoint p = [NSEvent mouseLocation];
	if (!shapeStale && NSEqualPoints(p, lastMouse))
		return;
	if ([NSEvent pressedMouseButtons] != 0)
		return;
	lastMouse = p;
	shapeStale = NO;
	NSRect f = [w contentRectForFrameRect:w.frame];
	BOOL hit = cautionShapeHit(nswindow, p.x - f.origin.x, NSMaxY(f) - p.y) != 0;
	if (w.ignoresMouseEvents == hit)
		w.ignoresMouseEvents = !hit;
}

void caution_track_shape(void *nswindow) {
	NSWindow *w = (__bridge NSWindow *)nswindow;
	Class shaped = objc_getClass("CautionShapedWindow");
	if (!shaped) {
		shaped = objc_allocateClassPair([w class], "CautionShapedWindow", 0);
		Method m = class_getInstanceMethod([NSWindow class], @selector(constrainFrameRect:toScreen:));
		class_addMethod(shaped, @selector(constrainFrameRect:toScreen:), (IMP)constrainShaped, method_getTypeEncoding(m));
		objc_registerClassPair(shaped);
	}
	object_setClass(w, shaped);
	NSTimer *t = [NSTimer timerWithTimeInterval:1.0 / 60
	                                    repeats:YES
	                                      block:^(NSTimer *timer) {
		                                      hitTest(nswindow);
	                                      }];
	[NSRunLoop.mainRunLoop addTimer:t forMode:NSRunLoopCommonModes];
}

void caution_shape_changed(void *nswindow, double top) {
	shapeTop = top;
	shapeStale = YES;
	hitTest(nswindow);
}
