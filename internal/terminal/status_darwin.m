#import <Cocoa/Cocoa.h>

extern void cautionStatusPicked(long tag);

@interface CautionStatusTarget : NSObject
- (void)cautionStatusPick:(NSMenuItem *)sender;
@end

@implementation CautionStatusTarget
- (void)cautionStatusPick:(NSMenuItem *)sender {
	cautionStatusPicked(sender.tag);
}
@end

static NSStatusItem *cautionStatus = nil;

void caution_status_remove(void) {
	if (!cautionStatus) return;
	[[NSStatusBar systemStatusBar] removeStatusItem:cautionStatus];
	[cautionStatus release];
	cautionStatus = nil;
}

static CGFloat cautionStatusSize = 0;
static NSMutableAttributedString *cautionSpans = nil;

static NSImage *cautionStatusImageCreate(const void *bytes, long len, int isTemplate) {
	if (!bytes || len <= 0) return nil;
	NSData *data = [NSData dataWithBytes:bytes length:len];
	NSImage *image = [[NSImage alloc] initWithData:data];
	if (!image) return nil;
	if (image.size.height <= 0) {
		[image release];
		return nil;
	}
	// setting the point size leaves the bitmap's pixels alone, which is what
	// keeps @2x data sharp
	CGFloat height = 18;
	image.size = NSMakeSize(image.size.width * height / image.size.height, height);
	image.template = isTemplate != 0;
	return image;
}

void *caution_status_set(const char *title, double size, const void *imageBytes, long imageLen, int imageTemplate) {
	if (!cautionStatus) {
		cautionStatus = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength] retain];
	}
	cautionStatusSize = size > 0 ? size : [NSFont menuBarFontOfSize:0].pointSize;
	cautionStatus.button.font = [NSFont monospacedDigitSystemFontOfSize:cautionStatusSize weight:NSFontWeightRegular];
	cautionStatus.button.title = [NSString stringWithUTF8String:title];
	NSImage *image = cautionStatusImageCreate(imageBytes, imageLen, imageTemplate);
	cautionStatus.button.image = image;
	if (image) cautionStatus.button.imagePosition = NSImageLeft;
	[image release];
	NSMenu *menu = [[NSMenu alloc] init];
	cautionStatus.menu = menu;
	[menu release];
	return menu;
}

void caution_status_add_span(const char *text, int tone) {
	if (!cautionSpans) cautionSpans = [[NSMutableAttributedString alloc] init];
	NSColor *color = NSColor.labelColor;
	NSFontWeight weight = NSFontWeightMedium;
	switch (tone) {
	case 1: color = NSColor.secondaryLabelColor; weight = NSFontWeightRegular; break;
	case 2: color = NSColor.systemOrangeColor; break;
	case 3: color = NSColor.systemRedColor; break;
	}
	NSDictionary *attrs = @{
		NSFontAttributeName: [NSFont monospacedDigitSystemFontOfSize:cautionStatusSize weight:weight],
		NSForegroundColorAttributeName: color,
	};
	NSAttributedString *part = [[NSAttributedString alloc] initWithString:[NSString stringWithUTF8String:text]
	                                                            attributes:attrs];
	[cautionSpans appendAttributedString:part];
	[part release];
}

void caution_status_commit_spans(void) {
	if (!cautionSpans || !cautionStatus) return;
	cautionStatus.button.attributedTitle = cautionSpans;
	[cautionSpans release];
	cautionSpans = nil;
}

void caution_status_add_item(void *menuPtr, const char *title, long tag, int checked) {
	static CautionStatusTarget *target = nil;
	if (!target) target = [[CautionStatusTarget alloc] init];
	NSMenu *menu = (NSMenu *)menuPtr;
	SEL action = tag > 0 ? @selector(cautionStatusPick:) : nil;
	NSMenuItem *item = [menu addItemWithTitle:[NSString stringWithUTF8String:title]
	                                   action:action
	                            keyEquivalent:@""];
	if (tag > 0) {
		item.target = target;
		item.tag = tag;
	}
	if (checked) item.state = NSControlStateValueOn;
}

extern void cautionAppResigned(void);

void caution_window_order_out(void *nswindow) {
	[(NSWindow *)nswindow orderOut:nil];
}

int caution_app_active(void) {
	return NSApp.isActive;
}

void caution_app_hide(void) {
	static id observer = nil;
	if (!observer) {
		observer = [[NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidResignActiveNotification
		                                                            object:NSApp
		                                                             queue:nil
		                                                        usingBlock:^(NSNotification *note) {
			cautionAppResigned();
		}] retain];
	}
	[NSApp hide:nil];
}

void caution_app_set_accessory(int on) {
	[NSApp setActivationPolicy:on ? NSApplicationActivationPolicyAccessory : NSApplicationActivationPolicyRegular];
}

void caution_app_background(void) {
	[[NSApplication sharedApplication] setActivationPolicy:NSApplicationActivationPolicyProhibited];
}

void caution_window_show(void *nswindow) {
	// macOS may refuse the activation, and the window must still come back
	[NSApp unhideWithoutActivation];
	[NSApp activateIgnoringOtherApps:YES];
	[(NSWindow *)nswindow makeKeyAndOrderFront:nil];
}
