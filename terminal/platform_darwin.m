#import <Cocoa/Cocoa.h>
#import <UserNotifications/UserNotifications.h>
#include <stdint.h>

extern void cautionDialogPath(uintptr_t id, char *path);
extern void cautionDialogDone(uintptr_t id, int ok);
extern void cautionSystemChanged(void);

void caution_notify(const char *title, const char *body) {
	// the notification center aborts the process when there is no app bundle, as with go run
	if ([[NSBundle mainBundle] bundleIdentifier] == nil) {
		return;
	}
	NSString *t = [NSString stringWithUTF8String:title];
	NSString *b = [NSString stringWithUTF8String:body];
	UNUserNotificationCenter *c = [UNUserNotificationCenter currentNotificationCenter];
	[c requestAuthorizationWithOptions:UNAuthorizationOptionAlert completionHandler:^(BOOL granted, NSError *err) {
		if (!granted) {
			return;
		}
		UNMutableNotificationContent *n = [[UNMutableNotificationContent alloc] init];
		n.title = t;
		n.body = b;
		UNNotificationRequest *r = [UNNotificationRequest requestWithIdentifier:[[NSUUID UUID] UUIDString] content:n trigger:nil];
		[c addNotificationRequest:r withCompletionHandler:nil];
		[n release];
	}];
}

void caution_set_badge(const char *text) {
	NSString *s = [NSString stringWithUTF8String:text];
	[[NSApp dockTile] setBadgeLabel:s.length > 0 ? s : nil];
}

int caution_dark(void) {
	return [[[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"] isEqualToString:@"Dark"] ? 1 : 0;
}

void caution_watch_system(void) {
	NSOperationQueue *main = [NSOperationQueue mainQueue];
	[[NSDistributedNotificationCenter defaultCenter] addObserverForName:@"AppleInterfaceThemeChangedNotification"
	                                                             object:nil
	                                                              queue:main
	                                                         usingBlock:^(NSNotification *note) {
		cautionSystemChanged();
	}];
	[[[NSWorkspace sharedWorkspace] notificationCenter] addObserverForName:NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification
	                                                                object:nil
	                                                                 queue:main
	                                                            usingBlock:^(NSNotification *note) {
		cautionSystemChanged();
	}];
}

void caution_file_dialog(void *nswindow, uintptr_t id, int save, const char *title, const char *name, const char *types, int folders, int multiple) {
	NSWindow *w = (__bridge NSWindow *)nswindow;
	NSSavePanel *p;
	if (save) {
		p = [NSSavePanel savePanel];
		if (*name) {
			[p setNameFieldStringValue:[NSString stringWithUTF8String:name]];
		}
	} else {
		NSOpenPanel *o = [NSOpenPanel openPanel];
		[o setCanChooseFiles:!folders];
		[o setCanChooseDirectories:folders != 0];
		[o setCanCreateDirectories:folders != 0];
		[o setAllowsMultipleSelection:multiple != 0];
		p = o;
	}
	if (*title) {
		[p setMessage:[NSString stringWithUTF8String:title]];
	}
	if (*types && !folders) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
		[p setAllowedFileTypes:[[NSString stringWithUTF8String:types] componentsSeparatedByString:@"\n"]];
#pragma clang diagnostic pop
	}
	void (^done)(NSModalResponse) = ^(NSModalResponse r) {
		if (r == NSModalResponseOK) {
			NSArray<NSURL *> *urls = save ? @[[p URL]] : [(NSOpenPanel *)p URLs];
			for (NSURL *u in urls) {
				cautionDialogPath(id, (char *)[[u path] UTF8String]);
			}
		}
		cautionDialogDone(id, r == NSModalResponseOK);
	};
	[NSApp activateIgnoringOtherApps:YES];
	// a sheet on a hidden window never shows
	if ([w isVisible]) {
		[p beginSheetModalForWindow:w completionHandler:done];
	} else {
		[p beginWithCompletionHandler:done];
	}
}
