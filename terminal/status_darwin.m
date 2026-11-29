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

void *caution_status_set(const char *title, double size) {
	if (!cautionStatus) {
		cautionStatus = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength] retain];
	}
	cautionStatusSize = size > 0 ? size : [NSFont menuBarFontOfSize:0].pointSize;
	cautionStatus.button.font = [NSFont monospacedDigitSystemFontOfSize:cautionStatusSize weight:NSFontWeightRegular];
	cautionStatus.button.title = [NSString stringWithUTF8String:title];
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

void caution_status_add_item(void *menuPtr, const char *title, long tag) {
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
}

void caution_window_hide(void *nswindow) {
	[(NSWindow *)nswindow orderOut:nil];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
}

void caution_window_show(void *nswindow) {
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	[NSApp activateIgnoringOtherApps:YES];
	[(NSWindow *)nswindow makeKeyAndOrderFront:nil];
}
