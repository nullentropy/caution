#import <Carbon/Carbon.h>
#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include "cocoa_darwin.h"

extern void cautionPfEvent(uintptr_t id, pf_event *e);

static int background;

static void emit(uintptr_t id, pf_event e) { cautionPfEvent(id, &e); }

static void emitOn(uintptr_t id, int kind, BOOL on) { emit(id, (pf_event){.kind = kind, .on = on}); }

// top-down from the primary display, like the rest of caution
static CGFloat flipY(CGFloat y) { return CGDisplayBounds(CGMainDisplayID()).size.height - y; }

@interface CautionView : NSView <NSTextInputClient> {
  @public
	uintptr_t gid;
	NSTrackingArea *tracking;
	NSMutableAttributedString *marked;
	NSCursor *cursor;
	BOOL hideCursor;
	uint8_t down[256];
}
@end

@interface CautionWindow : NSWindow {
  @public
	uintptr_t gid;
	CautionView *view;
	id delegateRef;
	BOOL shaped, shapeStale, monitorFull, zoomed;
	int *rects, nrects;
	CGFloat shapeTop;
	NSPoint lastMouse;
	NSTimer *shapeTimer;
	int chrome;
	NSSize windowed;
}
@end

static NSCursor *blankCursor(void) {
	static NSCursor *c;
	if (!c) {
		NSImage *img = [[NSImage alloc] initWithSize:NSMakeSize(16, 16)];
		c = [[NSCursor alloc] initWithImage:img hotSpot:NSZeroPoint];
		[img release];
	}
	return c;
}

static NSCursor *cursorFor(int c) {
	switch (c) {
	case 1:
		return NSCursor.pointingHandCursor;
	case 2:
		return NSCursor.IBeamCursor;
	case 3:
		return NSCursor.resizeLeftRightCursor;
	case 4:
		return NSCursor.resizeUpDownCursor;
	}
	return NSCursor.arrowCursor;
}

// another app's window over ours must keep its own cursor
static BOOL pointerOver(CautionWindow *w) {
	if (!w.isKeyWindow || !NSApp.isActive)
		return NO;
	NSPoint p = NSEvent.mouseLocation;
	if ([NSWindow windowNumberAtPoint:p belowWindowWithWindowNumber:0] != w.windowNumber)
		return NO;
	NSPoint q = [w->view convertPoint:[w convertPointFromScreen:p] fromView:nil];
	return NSPointInRect(q, w->view.bounds);
}

static void layoutName(unsigned short code, char *out, size_t n) {
	out[0] = 0;
	TISInputSourceRef src = TISCopyCurrentKeyboardLayoutInputSource();
	if (!src)
		return;
	CFDataRef data = TISGetInputSourceProperty(src, kTISPropertyUnicodeKeyLayoutData);
	UniChar chars[4];
	UniCharCount len = 0;
	UInt32 dead = 0;
	if (data && UCKeyTranslate((const UCKeyboardLayout *)CFDataGetBytePtr(data), code, kUCKeyActionDisplay, 0, LMGetKbdType(),
	                           kUCKeyTranslateNoDeadKeysBit, &dead, 4, &len, chars) == noErr &&
	    len > 0 && chars[0] >= 0x20 && chars[0] != 0x7f && (chars[0] < 0xf700 || chars[0] > 0xf8ff)) {
		NSString *s = [[NSString alloc] initWithCharacters:chars length:len];
		strlcpy(out, s.UTF8String, n);
		[s release];
	}
	CFRelease(src);
}

static NSEventModifierFlags modifierFlag(unsigned short code) {
	switch (code) {
	case kVK_Shift:
	case kVK_RightShift:
		return NSEventModifierFlagShift;
	case kVK_Control:
	case kVK_RightControl:
		return NSEventModifierFlagControl;
	case kVK_Option:
	case kVK_RightOption:
		return NSEventModifierFlagOption;
	case kVK_Command:
	case kVK_RightCommand:
		return NSEventModifierFlagCommand;
	case kVK_CapsLock:
		return NSEventModifierFlagCapsLock;
	}
	return 0;
}

@implementation CautionView

- (instancetype)initWithFrame:(NSRect)frame {
	self = [super initWithFrame:frame];
	if (self) {
		marked = [[NSMutableAttributedString alloc] init];
		cursor = NSCursor.arrowCursor;
		[self updateTrackingAreas];
		[self registerForDraggedTypes:@[ NSPasteboardTypeFileURL ]];
	}
	return self;
}

- (void)dealloc {
	[tracking release];
	[marked release];
	[super dealloc];
}

- (BOOL)acceptsFirstResponder {
	return YES;
}
- (BOOL)canBecomeKeyView {
	return YES;
}
- (BOOL)acceptsFirstMouse:(NSEvent *)e {
	return YES;
}
- (BOOL)wantsUpdateLayer {
	return YES;
}
- (void)updateLayer {
	emit(gid, (pf_event){.kind = CP_REFRESH});
}

- (void)viewDidChangeBackingProperties {
	[super viewDidChangeBackingProperties];
	if (self.window)
		self.layer.contentsScale = self.window.backingScaleFactor;
	emit(gid, (pf_event){.kind = CP_RESIZE});
}

- (void)updateTrackingAreas {
	if (tracking) {
		[self removeTrackingArea:tracking];
		[tracking release];
	}
	NSTrackingAreaOptions opts = NSTrackingMouseEnteredAndExited | NSTrackingActiveInKeyWindow | NSTrackingEnabledDuringMouseDrag |
	                             NSTrackingCursorUpdate | NSTrackingInVisibleRect | NSTrackingAssumeInside;
	tracking = [[NSTrackingArea alloc] initWithRect:self.bounds options:opts owner:self userInfo:nil];
	[self addTrackingArea:tracking];
	[super updateTrackingAreas];
}

- (NSCursor *)current {
	return hideCursor ? blankCursor() : cursor;
}

- (void)cursorUpdate:(NSEvent *)e {
	[[self current] set];
}

- (NSPoint)local:(NSPoint)inWindow {
	NSPoint p = [self convertPoint:inWindow fromView:nil];
	return NSMakePoint(p.x, self.bounds.size.height - p.y);
}

- (void)button:(NSEvent *)e number:(int)b action:(int)a {
	emit(gid, (pf_event){.kind = CP_BUTTON, .button = b, .action = a, .flags = e.modifierFlags});
}

- (void)moved:(NSEvent *)e {
	NSPoint p = [self local:e.locationInWindow];
	emit(gid, (pf_event){.kind = CP_MOVE, .x = p.x, .y = p.y});
}

- (void)mouseDown:(NSEvent *)e {
	[self button:e number:1 action:CP_PRESS];
}
- (void)mouseUp:(NSEvent *)e {
	[self button:e number:1 action:CP_RELEASE];
}
- (void)rightMouseDown:(NSEvent *)e {
	[self button:e number:3 action:CP_PRESS];
}
- (void)rightMouseUp:(NSEvent *)e {
	[self button:e number:3 action:CP_RELEASE];
}
- (void)otherMouseDown:(NSEvent *)e {
	[self button:e number:e.buttonNumber == 2 ? 2 : (int)e.buttonNumber + 1 action:CP_PRESS];
}
- (void)otherMouseUp:(NSEvent *)e {
	[self button:e number:e.buttonNumber == 2 ? 2 : (int)e.buttonNumber + 1 action:CP_RELEASE];
}
- (void)mouseMoved:(NSEvent *)e {
	[self moved:e];
}
- (void)mouseDragged:(NSEvent *)e {
	[self moved:e];
}
- (void)rightMouseDragged:(NSEvent *)e {
	[self moved:e];
}
- (void)otherMouseDragged:(NSEvent *)e {
	[self moved:e];
}

- (void)scrollWheel:(NSEvent *)e {
	// a wheel line is 12, a trackpad point a tenth of that
	double k = e.hasPreciseScrollingDeltas ? 1.2 : 12;
	double dx = e.scrollingDeltaX * k, dy = e.scrollingDeltaY * k;
	if (dx != 0 || dy != 0)
		emit(gid, (pf_event){.kind = CP_SCROLL, .x = -dx, .y = -dy});
}

- (void)key:(NSEvent *)e action:(int)a {
	down[e.keyCode & 0xff] = a != CP_RELEASE;
	char name[32] = {0};
	if (a != CP_RELEASE)
		layoutName(e.keyCode, name, sizeof name);
	emit(gid, (pf_event){.kind = CP_KEY, .key = e.keyCode, .action = a, .flags = e.modifierFlags, .name = name});
}

- (void)keyDown:(NSEvent *)e {
	if (![self hasMarkedText])
		[self key:e action:e.isARepeat ? CP_REPEAT : CP_PRESS];
	[self interpretKeyEvents:@[ e ]];
}

- (void)keyUp:(NSEvent *)e {
	[self key:e action:CP_RELEASE];
}

- (void)flagsChanged:(NSEvent *)e {
	NSEventModifierFlags flag = modifierFlag(e.keyCode);
	if (!flag)
		return;
	BOOL pressed = (e.modifierFlags & flag) && !down[e.keyCode & 0xff];
	[self key:e action:pressed ? CP_PRESS : CP_RELEASE];
}

- (BOOL)hasMarkedText {
	return marked.length > 0;
}
- (NSRange)markedRange {
	return marked.length > 0 ? NSMakeRange(0, marked.length) : NSMakeRange(NSNotFound, 0);
}
- (NSRange)selectedRange {
	return NSMakeRange(NSNotFound, 0);
}
- (void)setMarkedText:(id)s selectedRange:(NSRange)sel replacementRange:(NSRange)rep {
	[marked release];
	if ([s isKindOfClass:NSAttributedString.class])
		marked = [[NSMutableAttributedString alloc] initWithAttributedString:s];
	else
		marked = [[NSMutableAttributedString alloc] initWithString:s];
}
- (void)unmarkText {
	[marked.mutableString setString:@""];
}
- (NSArray<NSAttributedStringKey> *)validAttributesForMarkedText {
	return @[];
}
- (NSAttributedString *)attributedSubstringForProposedRange:(NSRange)r actualRange:(NSRangePointer)actual {
	return nil;
}
- (NSUInteger)characterIndexForPoint:(NSPoint)p {
	return 0;
}
- (NSRect)firstRectForCharacterRange:(NSRange)r actualRange:(NSRangePointer)actual {
	NSRect f = [self.window convertRectToScreen:[self convertRect:self.bounds toView:nil]];
	return NSMakeRect(f.origin.x, f.origin.y, 0, 0);
}

- (void)insertText:(id)s replacementRange:(NSRange)rep {
	NSString *str = [s isKindOfClass:NSAttributedString.class] ? [s string] : s;
	[self unmarkText];
	if (NSApp.currentEvent.modifierFlags & NSEventModifierFlagCommand)
		return;
	NSData *d = [str dataUsingEncoding:NSUTF32LittleEndianStringEncoding];
	const uint32_t *cs = d.bytes;
	for (NSUInteger i = 0; i < d.length / 4; i++) {
		uint32_t c = cs[i];
		if (c < 32 || (c > 126 && c < 160) || (c >= 0xf700 && c <= 0xf8ff))
			continue;
		emit(gid, (pf_event){.kind = CP_CHAR, .ch = c});
	}
}

- (void)doCommandBySelector:(SEL)sel {
}

- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)info {
	emitOn(gid, CP_DRAGOVER, YES);
	return NSDragOperationGeneric;
}

- (void)draggingExited:(id<NSDraggingInfo>)info {
	emitOn(gid, CP_DRAGOVER, NO);
}

- (BOOL)performDragOperation:(id<NSDraggingInfo>)info {
	emitOn(gid, CP_DRAGOVER, NO);
	NSArray<NSURL *> *urls = [info.draggingPasteboard readObjectsForClasses:@[ NSURL.class ]
	                                                                options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}];
	if (urls.count == 0)
		return NO;
	const char **paths = malloc(urls.count * sizeof *paths);
	for (NSUInteger i = 0; i < urls.count; i++)
		paths[i] = urls[i].fileSystemRepresentation;
	NSPoint p = [self local:info.draggingLocation];
	emit(gid, (pf_event){.kind = CP_DROP, .x = p.x, .y = p.y, .paths = paths, .npaths = (int)urls.count});
	free(paths);
	return YES;
}

@end

static void applyToolbar(CautionWindow *w) {
	if (w->chrome <= 0)
		return;
	NSToolbar *t = [[NSToolbar alloc] initWithIdentifier:@"caution-chrome"];
	w.toolbar = t;
	[t release];
	if (@available(macOS 11.0, *)) {
		w.toolbarStyle = w->chrome == 2 ? NSWindowToolbarStyleUnified : NSWindowToolbarStyleUnifiedCompact;
		w.titlebarSeparatorStyle = NSTitlebarSeparatorStyleNone;
	}
}

@implementation CautionWindow

- (BOOL)canBecomeKeyWindow {
	return YES;
}
- (BOOL)canBecomeMainWindow {
	return YES;
}

// a shaped window may sit its transparent top under the menu bar
- (NSRect)constrainFrameRect:(NSRect)frame toScreen:(NSScreen *)screen {
	if (!shaped)
		return [super constrainFrameRect:frame toScreen:screen];
	NSScreen *s = screen ? screen : self.screen;
	if (!s)
		return frame;
	CGFloat limit = NSMaxY(s.visibleFrame) + shapeTop;
	if (NSMaxY(frame) > limit)
		frame.origin.y = limit - frame.size.height;
	return frame;
}

- (void)shapeTick {
	NSPoint p = NSEvent.mouseLocation;
	if (!shapeStale && NSEqualPoints(p, lastMouse))
		return;
	if (NSEvent.pressedMouseButtons != 0)
		return;
	lastMouse = p;
	shapeStale = NO;
	NSRect f = [self contentRectForFrameRect:self.frame];
	int x = (int)(p.x - f.origin.x), y = (int)(NSMaxY(f) - p.y);
	BOOL hit = NO;
	for (int i = 0; i < nrects && !hit; i++) {
		int *r = rects + 4 * i;
		hit = x >= r[0] && y >= r[1] && x < r[2] && y < r[3];
	}
	if (self.ignoresMouseEvents == hit)
		self.ignoresMouseEvents = !hit;
}

- (void)dealloc {
	free(rects);
	[super dealloc];
}

@end

@interface CautionDelegate : NSObject <NSWindowDelegate> {
  @public
	CautionWindow *win;
}
@end

@implementation CautionDelegate

- (BOOL)windowShouldClose:(NSWindow *)sender {
	emit(win->gid, (pf_event){.kind = CP_CLOSE});
	return NO;
}

- (void)windowDidResize:(NSNotification *)n {
	emit(win->gid, (pf_event){.kind = CP_RESIZE});
	BOOL z = win.isZoomed;
	if (z != win->zoomed) {
		win->zoomed = z;
		emitOn(win->gid, CP_MAXIMIZE, z);
	}
}

- (void)windowDidMove:(NSNotification *)n {
	emit(win->gid, (pf_event){.kind = CP_POS});
}

- (void)windowDidMiniaturize:(NSNotification *)n {
	emitOn(win->gid, CP_ICONIFY, YES);
}

- (void)windowDidDeminiaturize:(NSNotification *)n {
	emitOn(win->gid, CP_ICONIFY, NO);
}

- (void)windowDidBecomeKey:(NSNotification *)n {
	emitOn(win->gid, CP_FOCUS, YES);
	// cocoa sends no moves while unfocused
	NSPoint p = [win->view local:win.mouseLocationOutsideOfEventStream];
	emit(win->gid, (pf_event){.kind = CP_MOVE, .x = p.x, .y = p.y});
	if (pointerOver(win))
		[[win->view current] set];
}

- (void)windowDidResignKey:(NSNotification *)n {
	emitOn(win->gid, CP_FOCUS, NO);
}

- (void)windowDidChangeOcclusionState:(NSNotification *)n {
	emitOn(win->gid, CP_VISIBLE, (win.occlusionState & NSWindowOcclusionStateVisible) != 0);
}

- (void)windowWillEnterFullScreen:(NSNotification *)n {
	// fullscreen has no traffic lights to center and AppKit would park
	// the toolbar over our titlebar
	win.toolbar = nil;
	emitOn(win->gid, CP_FULLSCREEN, YES);
}

- (void)windowDidExitFullScreen:(NSNotification *)n {
	applyToolbar(win);
	emitOn(win->gid, CP_FULLSCREEN, NO);
}

@end

@interface CautionApp : NSObject <NSApplicationDelegate>
@end

@implementation CautionApp

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
	for (NSWindow *w in NSApp.windows)
		if ([w isKindOfClass:CautionWindow.class])
			emit(((CautionWindow *)w)->gid, (pf_event){.kind = CP_CLOSE});
	return NSTerminateCancel;
}

- (void)applicationDidFinishLaunching:(NSNotification *)n {
	pf_wake();
	[NSApp stop:nil];
}

@end

static void defaultMenu(void) {
	NSString *app = NSProcessInfo.processInfo.processName;
	NSMenu *bar = [[NSMenu alloc] init];
	NSMenu *menu = [[NSMenu alloc] initWithTitle:app];
	[[bar addItemWithTitle:@"" action:nil keyEquivalent:@""] setSubmenu:menu];
	[menu addItemWithTitle:[@"About " stringByAppendingString:app] action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
	[menu addItem:NSMenuItem.separatorItem];
	NSMenu *services = [[NSMenu alloc] init];
	[[menu addItemWithTitle:@"Services" action:nil keyEquivalent:@""] setSubmenu:services];
	NSApp.servicesMenu = services;
	[services release];
	[menu addItem:NSMenuItem.separatorItem];
	[menu addItemWithTitle:[@"Hide " stringByAppendingString:app] action:@selector(hide:) keyEquivalent:@"h"];
	[[menu addItemWithTitle:@"Hide Others" action:@selector(hideOtherApplications:) keyEquivalent:@"h"]
	    setKeyEquivalentModifierMask:NSEventModifierFlagOption | NSEventModifierFlagCommand];
	[menu addItemWithTitle:@"Show All" action:@selector(unhideAllApplications:) keyEquivalent:@""];
	[menu addItem:NSMenuItem.separatorItem];
	[menu addItemWithTitle:[@"Quit " stringByAppendingString:app] action:@selector(terminate:) keyEquivalent:@"q"];
	[menu release];

	NSMenu *win = [[NSMenu alloc] initWithTitle:@"Window"];
	[[bar addItemWithTitle:@"" action:nil keyEquivalent:@""] setSubmenu:win];
	[win addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
	[win addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
	[win addItem:NSMenuItem.separatorItem];
	[win addItemWithTitle:@"Bring All to Front" action:@selector(arrangeInFront:) keyEquivalent:@""];
	NSApp.windowsMenu = win;
	[win release];
	NSApp.mainMenu = bar;
	[bar release];
}

int pf_init(int bg) {
	@autoreleasepool {
		background = bg;
		[NSApplication sharedApplication];
		static CautionApp *delegate;
		if (!delegate)
			delegate = [[CautionApp alloc] init];
		NSApp.delegate = delegate;
		// holding a key repeats it instead of offering accents
		[NSUserDefaults.standardUserDefaults registerDefaults:@{@"ApplePressAndHoldEnabled" : @NO}];
		// appkit eats key ups while cmd is down
		[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyUp
		                                      handler:^NSEvent *(NSEvent *e) {
			                                      if (e.modifierFlags & NSEventModifierFlagCommand)
				                                      [NSApp.keyWindow sendEvent:e];
			                                      return e;
		                                      }];
		// bundled apps read files relative to Resources
		NSString *res = NSBundle.mainBundle.resourcePath;
		if (NSBundle.mainBundle.bundleIdentifier && res)
			chdir(res.fileSystemRepresentation);
		if (bg) {
			NSApp.activationPolicy = NSApplicationActivationPolicyProhibited;
		} else {
			NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
			defaultMenu();
		}
		if (!NSRunningApplication.currentApplication.isFinishedLaunching)
			[NSApp run];
		return 1;
	}
}

void pf_terminate(void) {
	@autoreleasepool {
		for (NSWindow *w in NSApp.windows)
			if ([w isKindOfClass:CautionWindow.class])
				[w orderOut:nil];
	}
}

void pf_poll(void) {
	for (;;) {
		@autoreleasepool {
			NSEvent *e = [NSApp nextEventMatchingMask:NSEventMaskAny untilDate:NSDate.distantPast inMode:NSDefaultRunLoopMode dequeue:YES];
			if (!e)
				return;
			[NSApp sendEvent:e];
		}
	}
}

void pf_wait(double timeout) {
	@autoreleasepool {
		NSDate *until = timeout < 0 ? NSDate.distantFuture : [NSDate dateWithTimeIntervalSinceNow:timeout];
		NSEvent *e = [NSApp nextEventMatchingMask:NSEventMaskAny untilDate:until inMode:NSDefaultRunLoopMode dequeue:YES];
		if (e)
			[NSApp sendEvent:e];
	}
	pf_poll();
}

void pf_wake(void) {
	if (!NSApp)
		return;
	@autoreleasepool {
		NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
		                                location:NSZeroPoint
		                           modifierFlags:0
		                               timestamp:0
		                            windowNumber:0
		                                 context:nil
		                                 subtype:0
		                                   data1:0
		                                   data2:0];
		[NSApp postEvent:e atStart:YES];
	}
}

char *pf_clipboard(void) {
	@autoreleasepool {
		NSString *s = [NSPasteboard.generalPasteboard stringForType:NSPasteboardTypeString];
		return s ? strdup(s.UTF8String) : NULL;
	}
}

void pf_set_clipboard(const char *s) {
	@autoreleasepool {
		NSPasteboard *pb = NSPasteboard.generalPasteboard;
		[pb declareTypes:@[ NSPasteboardTypeString ] owner:nil];
		[pb setString:[NSString stringWithUTF8String:s] forType:NSPasteboardTypeString];
	}
}

void *pf_window_new(uintptr_t id, pf_options *o, void **viewOut) {
	@autoreleasepool {
		NSScreen *primary = NSScreen.screens.firstObject;
		NSRect content = NSMakeRect(0, 0, o->w, o->h);
		NSWindowStyleMask style = NSWindowStyleMaskMiniaturizable;
		if (o->fullscreen && primary)
			content = primary.frame;
		else if (!o->shaped)
			style |= NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskResizable;
		if (o->titlebar)
			style |= NSWindowStyleMaskFullSizeContentView;

		CautionWindow *w = [[CautionWindow alloc] initWithContentRect:content
		                                                    styleMask:style
		                                                      backing:NSBackingStoreBuffered
		                                                        defer:NO];
		w->gid = id;
		w->windowed = NSMakeSize(o->w, o->h);
		w.releasedWhenClosed = NO;
		w.restorable = NO;
		w.tabbingMode = NSWindowTabbingModeDisallowed;
		w.acceptsMouseMovedEvents = YES;
		w.collectionBehavior = NSWindowCollectionBehaviorFullScreenPrimary | NSWindowCollectionBehaviorManaged;
		w.title = [NSString stringWithUTF8String:o->title];

		CautionView *v = [[CautionView alloc] initWithFrame:NSMakeRect(0, 0, content.size.width, content.size.height)];
		v->gid = id;
		v->hideCursor = o->hideCursor != 0;
		w->view = v;
		if (o->blur) {
			NSVisualEffectView *fx = [[NSVisualEffectView alloc] initWithFrame:v.frame];
			fx.blendingMode = NSVisualEffectBlendingModeBehindWindow;
			fx.material = NSVisualEffectMaterialUnderWindowBackground;
			fx.state = NSVisualEffectStateActive;
			v.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
			[fx addSubview:v];
			w.contentView = fx;
			[fx release];
		} else {
			w.contentView = v;
		}
		[v release];
		[w makeFirstResponder:v];

		CautionDelegate *d = [[CautionDelegate alloc] init];
		d->win = w;
		w->delegateRef = d;
		w.delegate = d;

		if (o->shaped || o->translucent) {
			w.opaque = NO;
			w.backgroundColor = NSColor.clearColor;
			w.hasShadow = o->translucent != 0;
		}
		if (o->titlebar) {
			w.titlebarAppearsTransparent = YES;
			w.titleVisibility = NSWindowTitleHidden;
			w->chrome = o->titlebar - 1;
			applyToolbar(w);
			NSRect vis = (w.screen ? w.screen : NSScreen.mainScreen).visibleFrame;
			[w setContentSize:NSMakeSize(MIN(o->w, vis.size.width), MIN(o->h, vis.size.height))];
		}
		if (o->fullscreen && primary) {
			w->monitorFull = YES;
			w.level = NSMainMenuWindowLevel + 1;
		} else {
			[w center];
		}
		if (o->shaped) {
			w->shaped = YES;
			w->shapeStale = YES;
			w->shapeTimer = [NSTimer timerWithTimeInterval:1.0 / 60 target:w selector:@selector(shapeTick) userInfo:nil repeats:YES];
			[NSRunLoop.mainRunLoop addTimer:w->shapeTimer forMode:NSRunLoopCommonModes];
		}
		w->zoomed = w.isZoomed;
		if (!o->hidden)
			pf_show(w);
		*viewOut = v;
		return w;
	}
}

void pf_window_destroy(void *p) {
	@autoreleasepool {
		CautionWindow *w = p;
		[w->shapeTimer invalidate];
		w->shapeTimer = nil;
		[w orderOut:nil];
		w.delegate = nil;
		[w->delegateRef release];
		w->delegateRef = nil;
		[w close];
		[w release];
	}
}

void pf_size(void *p, int *width, int *height) {
	NSRect r = ((CautionWindow *)p)->view.frame;
	*width = (int)r.size.width;
	*height = (int)r.size.height;
}

void pf_framebuffer(void *p, int *width, int *height) {
	CautionView *v = ((CautionWindow *)p)->view;
	NSRect r = [v convertRectToBacking:v.frame];
	*width = (int)r.size.width;
	*height = (int)r.size.height;
}

double pf_scale(void *p) { return ((CautionWindow *)p).backingScaleFactor; }

void pf_pos(void *p, int *x, int *y) {
	CautionWindow *w = p;
	NSRect r = [w contentRectForFrameRect:w.frame];
	*x = (int)r.origin.x;
	*y = (int)flipY(r.origin.y + r.size.height);
}

void pf_set_pos(void *p, int x, int y) {
	CautionWindow *w = p;
	NSRect r = [w frameRectForContentRect:NSMakeRect(x, flipY(y + w->view.frame.size.height), 0, 0)];
	[w setFrameOrigin:r.origin];
}

void pf_set_size(void *p, int width, int height) {
	CautionWindow *w = p;
	if (w.isZoomed)
		[w zoom:nil];
	NSRect r = [w contentRectForFrameRect:w.frame];
	r.origin.y += r.size.height - height;
	r.size = NSMakeSize(width, height);
	[w setFrame:[w frameRectForContentRect:r] display:YES];
}

void pf_set_title(void *p, const char *title) {
	@autoreleasepool {
		((CautionWindow *)p).title = [NSString stringWithUTF8String:title];
	}
}

void pf_show(void *p) {
	[NSApp activateIgnoringOtherApps:YES];
	[(CautionWindow *)p makeKeyAndOrderFront:nil];
}

void pf_hide(void *p) { [(CautionWindow *)p orderOut:nil]; }

void pf_maximize(void *p) {
	CautionWindow *w = p;
	if (!w.isZoomed)
		[w zoom:nil];
}

void pf_restore(void *p) {
	CautionWindow *w = p;
	if (w.isMiniaturized)
		[w deminiaturize:nil];
	else if (w.isZoomed)
		[w zoom:nil];
}

int pf_maximized(void *p) { return ((CautionWindow *)p).isZoomed; }

int pf_occluded(void *p) { return (((CautionWindow *)p).occlusionState & NSWindowOcclusionStateVisible) == 0; }

void pf_set_fullscreen(void *p, int on) {
	CautionWindow *w = p;
	if (w->monitorFull) {
		if (on)
			return;
		w->monitorFull = NO;
		w.level = NSNormalWindowLevel;
		w.styleMask = NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable;
		[w setContentSize:w->windowed];
		[w center];
		[w makeFirstResponder:w->view];
		emitOn(w->gid, CP_FULLSCREEN, NO);
		return;
	}
	BOOL full = (w.styleMask & NSWindowStyleMaskFullScreen) != 0;
	if (full != (on != 0))
		[w toggleFullScreen:nil];
}

void pf_set_cursor(void *p, int c) {
	CautionWindow *w = p;
	w->view->cursor = cursorFor(c);
	if (pointerOver(w))
		[[w->view current] set];
}

void pf_set_shape(void *p, const int *r, int n) {
	CautionWindow *w = p;
	free(w->rects);
	w->rects = NULL;
	w->nrects = n;
	if (n > 0) {
		w->rects = malloc(n * 4 * sizeof *r);
		memcpy(w->rects, r, n * 4 * sizeof *r);
	}
	w->shapeTop = n > 0 ? r[1] : 0;
	w->shapeStale = YES;
	[w shapeTick];
}

void pf_start_move(void *p) {
	NSEvent *e = NSApp.currentEvent;
	if (e.type == NSEventTypeLeftMouseDown)
		[(CautionWindow *)p performWindowDragWithEvent:e];
}

void pf_start_resize(void *p, int edge) {
	CautionWindow *w = p;
	if (NSApp.currentEvent.type != NSEventTypeLeftMouseDown)
		return;
	NSRect start = w.frame;
	NSPoint from = NSEvent.mouseLocation;
	for (;;) {
		@autoreleasepool {
			NSEvent *e = [w nextEventMatchingMask:NSEventMaskLeftMouseDragged | NSEventMaskLeftMouseUp];
			if (e.type == NSEventTypeLeftMouseUp)
				return;
			NSPoint at = NSEvent.mouseLocation;
			CGFloat dx = at.x - from.x, dy = at.y - from.y;
			NSRect f = start;
			if (edge & 8)
				f.size.width += dx;
			if (edge & 4) {
				f.origin.x += dx;
				f.size.width -= dx;
			}
			if (edge & 1)
				f.size.height += dy;
			if (edge & 2) {
				f.origin.y += dy;
				f.size.height -= dy;
			}
			if (f.size.width < w.minSize.width || f.size.height < w.minSize.height)
				continue;
			[w setFrame:f display:YES];
		}
	}
}
