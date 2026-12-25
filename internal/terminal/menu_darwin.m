#import <Cocoa/Cocoa.h>

extern void cautionMenuPicked(long tag);
extern void caution_mark_quitting(void);

@interface CautionMenuTarget : NSObject
- (void)cautionPick:(NSMenuItem *)sender;
- (void)cautionQuit:(id)sender;
@end

@implementation CautionMenuTarget
- (void)cautionPick:(NSMenuItem *)sender {
	cautionMenuPicked(sender.tag);
}
- (void)cautionQuit:(id)sender {
	caution_mark_quitting();
	[NSApp terminate:sender];
}
@end

static CautionMenuTarget *cautionTarget(void) {
	static CautionMenuTarget *t = nil;
	if (!t) t = [[CautionMenuTarget alloc] init];
	return t;
}

void *caution_menu_new(void **appMenu) {
	NSString *app = [[NSProcessInfo processInfo] processName];
	NSMenu *root = [[NSMenu alloc] init];
	NSMenuItem *appItem = [root addItemWithTitle:app action:nil keyEquivalent:@""];
	NSMenu *menu = [[NSMenu alloc] initWithTitle:app];
	[menu addItemWithTitle:[@"About " stringByAppendingString:app]
	                action:@selector(orderFrontStandardAboutPanel:)
	         keyEquivalent:@""];
	[menu addItem:[NSMenuItem separatorItem]];
	[appItem setSubmenu:menu];
	*appMenu = menu;
	return root;
}

void caution_menu_app_tail(void *appMenuPtr) {
	NSMenu *appMenu = (NSMenu *)appMenuPtr;
	NSString *app = [[NSProcessInfo processInfo] processName];
	[appMenu addItemWithTitle:[@"Hide " stringByAppendingString:app]
	                   action:@selector(hide:)
	            keyEquivalent:@"h"];
	NSMenuItem *hideOthers = [appMenu addItemWithTitle:@"Hide Others"
	                                            action:@selector(hideOtherApplications:)
	                                     keyEquivalent:@"h"];
	hideOthers.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagOption;
	[appMenu addItemWithTitle:@"Show All"
	                   action:@selector(unhideAllApplications:)
	            keyEquivalent:@""];
	[appMenu addItem:[NSMenuItem separatorItem]];
	NSMenuItem *quit = [appMenu addItemWithTitle:[@"Quit " stringByAppendingString:app]
	                                      action:@selector(cautionQuit:)
	                               keyEquivalent:@"q"];
	quit.target = cautionTarget();
}

void *caution_menu_add_submenu(void *menuPtr, const char *title) {
	NSMenu *menu = (NSMenu *)menuPtr;
	NSString *t = [NSString stringWithUTF8String:title];
	NSMenuItem *item = [menu addItemWithTitle:t action:nil keyEquivalent:@""];
	// the menu bar shows the submenu's title, not the item's
	NSMenu *sub = [[NSMenu alloc] initWithTitle:t];
	[item setSubmenu:sub];
	[sub release];
	return sub;
}

void caution_menu_add_item(void *menuPtr, const char *title, const char *key,
                           unsigned long mods, long tag, int checked, int disabled) {
	NSMenu *menu = (NSMenu *)menuPtr;
	// autoenabling greys out an item with no action
	NSMenuItem *item = [menu addItemWithTitle:[NSString stringWithUTF8String:title]
	                                   action:disabled ? nil : @selector(cautionPick:)
	                            keyEquivalent:[NSString stringWithUTF8String:key]];
	if (!disabled) item.target = cautionTarget();
	item.keyEquivalentModifierMask = mods;
	item.tag = tag;
	if (checked) item.state = NSControlStateValueOn;
}

void caution_menu_add_sep(void *menuPtr) {
	[(NSMenu *)menuPtr addItem:[NSMenuItem separatorItem]];
}

void caution_menu_install(void *rootPtr) {
	[NSApp setMainMenu:(NSMenu *)rootPtr];
}

static NSMenuItem *cautionFindTag(NSMenu *menu, long tag) {
	for (NSMenuItem *item in menu.itemArray) {
		if (item.tag == tag && item.action == @selector(cautionPick:)) return item;
		if (item.submenu) {
			NSMenuItem *found = cautionFindTag(item.submenu, tag);
			if (found) return found;
		}
	}
	return nil;
}

int caution_menu_perform(long tag) {
	NSMenuItem *item = cautionFindTag([NSApp mainMenu], tag);
	if (!item) return 0;
	[item.menu performActionForItemAtIndex:[item.menu indexOfItem:item]];
	return 1;
}
