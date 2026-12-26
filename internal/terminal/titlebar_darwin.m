#import <Cocoa/Cocoa.h>

void cautionFullscreenChanged(void *nswindow, int on);

static int toolbarStyle;
static void *toolbarWindow;

static void applyToolbar(NSWindow *w, int style) {
	if (style <= 0) {
		return;
	}
	w.toolbar = [[NSToolbar alloc] initWithIdentifier:@"caution-chrome"];
	if (@available(macOS 11.0, *)) {
		w.toolbarStyle = style == 2 ? NSWindowToolbarStyleUnified : NSWindowToolbarStyleUnifiedCompact;
		w.titlebarSeparatorStyle = NSTitlebarSeparatorStyleNone;
	}
}

void caution_custom_titlebar(void *nswindow, int style, double width, double height) {
	NSWindow *w = (__bridge NSWindow *)nswindow;
	w.styleMask |= NSWindowStyleMaskFullSizeContentView;
	w.titlebarAppearsTransparent = YES;
	w.titleVisibility = NSWindowTitleHidden;
	toolbarStyle = style;
	toolbarWindow = nswindow;
	applyToolbar(w, style);

	NSScreen *screen = w.screen ? w.screen : NSScreen.mainScreen;
	NSRect vis = screen.visibleFrame;
	NSRect f = w.frame;
	CGFloat fw = MIN(width, vis.size.width), fh = MIN(height, vis.size.height);
	CGFloat top = MIN(NSMaxY(f), NSMaxY(vis));
	NSRect nf = NSMakeRect(f.origin.x, top - fh, fw, fh);
	if (nf.origin.y < vis.origin.y) nf.origin.y = vis.origin.y;
	if (NSMaxX(nf) > NSMaxX(vis)) nf.origin.x = NSMaxX(vis) - fw;
	if (nf.origin.x < vis.origin.x) nf.origin.x = vis.origin.x;
	[w setFrame:nf display:NO];
}

void caution_watch_fullscreen(void *nswindow) {
	NSWindow *w = (__bridge NSWindow *)nswindow;
	NSNotificationCenter *nc = NSNotificationCenter.defaultCenter;
	[nc addObserverForName:NSWindowWillEnterFullScreenNotification
	                object:w
	                 queue:nil
	            usingBlock:^(NSNotification *note) {
		// fullscreen has no traffic lights to center and AppKit would park
		// the toolbar over our titlebar
		w.toolbar = nil;
		cautionFullscreenChanged(nswindow, 1);
	}];
	[nc addObserverForName:NSWindowDidExitFullScreenNotification
	                object:w
	                 queue:nil
	            usingBlock:^(NSNotification *note) {
		if (nswindow == toolbarWindow) applyToolbar(w, toolbarStyle);
		cautionFullscreenChanged(nswindow, 0);
	}];
}

void caution_set_fullscreen(void *nswindow, int on) {
	NSWindow *w = (__bridge NSWindow *)nswindow;
	BOOL full = (w.styleMask & NSWindowStyleMaskFullScreen) != 0;
	if (full != (on != 0)) [w toggleFullScreen:nil];
}
