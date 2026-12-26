#import <Cocoa/Cocoa.h>

static id cautionCaptureMonitor = nil;
static NSMutableSet<NSValue *> *cautionCapturing = nil;

// AppKit gives key equivalents like cmd+q to the menu before the window sees them
void caution_capture_keys(void *nswindow, int on) {
	if (!cautionCapturing) cautionCapturing = [NSMutableSet new];
	NSValue *w = [NSValue valueWithPointer:nswindow];
	if (on) {
		[cautionCapturing addObject:w];
	} else {
		[cautionCapturing removeObject:w];
	}
	if (cautionCapturing.count == 0 && cautionCaptureMonitor) {
		[NSEvent removeMonitor:cautionCaptureMonitor];
		cautionCaptureMonitor = nil;
	}
	if (cautionCapturing.count == 0 || cautionCaptureMonitor) return;
	NSEventModifierFlags chord = NSEventModifierFlagCommand | NSEventModifierFlagControl | NSEventModifierFlagOption;
	cautionCaptureMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown
	                                                              handler:^NSEvent *(NSEvent *e) {
		NSWindow *target = e.window;
		if (!target || !(e.modifierFlags & chord) ||
		    ![cautionCapturing containsObject:[NSValue valueWithPointer:(__bridge void *)target]]) {
			return e;
		}
		[target sendEvent:e];
		return nil;
	}];
}

void caution_beep(void) { NSBeep(); }
