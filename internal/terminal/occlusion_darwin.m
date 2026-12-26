#import <Cocoa/Cocoa.h>

extern void cautionOcclusionChanged(void *nswindow, int visible);

static int visibleNow(NSWindow *w) {
	return (w.occlusionState & NSWindowOcclusionStateVisible) != 0;
}

int caution_watch_occlusion(void *nswindow, int observe) {
	NSWindow *w = (__bridge NSWindow *)nswindow;
	if (observe) {
		[NSNotificationCenter.defaultCenter addObserverForName:NSWindowDidChangeOcclusionStateNotification
		                                                object:w
		                                                 queue:nil
		                                            usingBlock:^(NSNotification *note) {
			cautionOcclusionChanged(nswindow, visibleNow(w));
		}];
	}
	return visibleNow(w);
}
