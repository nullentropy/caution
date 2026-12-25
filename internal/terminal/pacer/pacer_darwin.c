#include <CoreFoundation/CoreFoundation.h>
#include <stdatomic.h>

extern void cautionPacerFire(int nested);

static CFRunLoopTimerRef pacerTimer;
static atomic_bool kickQueued;

static void pacerFire(void) {
	CFRunLoopMode mode = CFRunLoopCopyCurrentMode(CFRunLoopGetMain());
	int nested = mode && !CFEqual(mode, kCFRunLoopDefaultMode);
	if (mode) CFRelease(mode);
	cautionPacerFire(nested);
}

static void pacerCallout(CFRunLoopTimerRef t, void *info) { pacerFire(); }

void caution_pacer_install(void) {
	if (pacerTimer) return;
	pacerTimer = CFRunLoopTimerCreate(NULL, CFAbsoluteTimeGetCurrent() + 1e9,
		1e9, 0, 0, pacerCallout, NULL);
	CFRunLoopTimerSetTolerance(pacerTimer, 0.004);
	CFRunLoopAddTimer(CFRunLoopGetMain(), pacerTimer, kCFRunLoopCommonModes);
}

void caution_pacer_arm(double interval) {
	if (!pacerTimer) return;
	CFRunLoopTimerSetNextFireDate(pacerTimer, CFAbsoluteTimeGetCurrent() + interval);
}

void caution_pacer_idle(void) {
	if (!pacerTimer) return;
	CFRunLoopTimerSetNextFireDate(pacerTimer, CFAbsoluteTimeGetCurrent() + 1e9);
}

void caution_pacer_kick(void) {
	if (atomic_exchange(&kickQueued, true)) return;
	CFRunLoopRef main = CFRunLoopGetMain();
	CFRunLoopPerformBlock(main, kCFRunLoopCommonModes, ^{
		atomic_store(&kickQueued, false);
		pacerFire();
	});
	CFRunLoopWakeUp(main);
}
