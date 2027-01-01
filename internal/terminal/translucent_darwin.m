#import <Cocoa/Cocoa.h>

void caution_translucent(void *nswindow, int blur) {
	NSWindow *w = (__bridge NSWindow *)nswindow;
	// glfw drops the shadow for any transparent framebuffer
	w.hasShadow = YES;
	if (!blur)
		return;
	NSView *view = [w.contentView retain];
	NSVisualEffectView *fx = [[NSVisualEffectView alloc] initWithFrame:view.frame];
	fx.blendingMode = NSVisualEffectBlendingModeBehindWindow;
	fx.material = NSVisualEffectMaterialUnderWindowBackground;
	fx.state = NSVisualEffectStateActive;
	w.contentView = fx;
	[fx release];
	view.frame = fx.bounds;
	view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	[fx addSubview:view];
	[view release];
	[w makeFirstResponder:view];
}
