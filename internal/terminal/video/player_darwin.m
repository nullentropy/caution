//go:build cgo

#import <AVFoundation/AVFoundation.h>
#import <CoreVideo/CoreVideo.h>
#import <Metal/Metal.h>
#import <QuartzCore/QuartzCore.h>
#include <math.h>
#include <stdatomic.h>
#include "player_darwin.h"
#include "_cgo_export.h"

static void *statusKey = &statusKey;
static void *controlKey = &controlKey;

@interface CautionVideo : NSObject {
@public
	AVPlayer *player;
	AVPlayerItem *item;
	AVPlayerItemVideoOutput *output;
	id timeObserver, endObserver;
	CVMetalTextureCacheRef cache;
	void *cacheDevice;
	uintptr_t ident;
	BOOL loop, ended, primed, seekPending;
	double seekTo;
	atomic_int fresh, closed;
	CFTimeInterval freshAt;
}
@end

@implementation CautionVideo

- (void)poke {
	if (!atomic_load(&closed))
		videoNotify(ident);
}

- (void)markFresh {
	freshAt = CACurrentMediaTime();
	atomic_store(&fresh, 1);
}

- (void)seek:(double)t {
	ended = NO;
	__weak CautionVideo *weak = self;
	[player seekToTime:CMTimeMakeWithSeconds(t, 600) toleranceBefore:kCMTimeZero toleranceAfter:kCMTimeZero
		completionHandler:^(BOOL done) {
			CautionVideo *v = weak;
			if (!v)
				return;
			[v markFresh];
			[v poke];
		}];
}

// the video output won't hand out a pixel buffer until the player has seeked or played once
- (void)prime {
	if (primed || item.status != AVPlayerItemStatusReadyToPlay)
		return;
	primed = YES;
	if (seekPending || player.rate == 0) {
		[self seek:seekPending ? seekTo : CMTimeGetSeconds(player.currentTime)];
		seekPending = NO;
	}
}

- (void)observeValueForKeyPath:(NSString *)path ofObject:(id)obj change:(NSDictionary *)change context:(void *)ctx {
	if (ctx == statusKey) {
		__weak CautionVideo *weak = self;
		dispatch_async(dispatch_get_main_queue(), ^{ [weak prime]; });
		[self poke];
	} else if (ctx == controlKey) {
		[self poke];
	} else {
		[super observeValueForKeyPath:path ofObject:obj change:change context:ctx];
	}
}

@end

void *vp_open(const char *url, const char **keys, const char **vals, int n, uintptr_t ident) {
	@autoreleasepool {
		NSURL *u = [NSURL URLWithString:[NSString stringWithUTF8String:url]];
		if (!u)
			return NULL;
		NSMutableDictionary *opts = [NSMutableDictionary dictionary];
		if (n > 0) {
			NSMutableDictionary *h = [NSMutableDictionary dictionaryWithCapacity:n];
			for (int i = 0; i < n; i++)
				h[[NSString stringWithUTF8String:keys[i]]] = [NSString stringWithUTF8String:vals[i]];
			// the sdk doesn't declare this key but avfoundation still reads it
			opts[@"AVURLAssetHTTPHeaderFieldsKey"] = h;
		}
		CautionVideo *v = [CautionVideo new];
		v->ident = ident;
		AVURLAsset *asset = [AVURLAsset URLAssetWithURL:u options:opts];
		v->item = [AVPlayerItem playerItemWithAsset:asset];
		v->output = [[AVPlayerItemVideoOutput alloc] initWithPixelBufferAttributes:@{
			(id)kCVPixelBufferPixelFormatTypeKey: @(kCVPixelFormatType_32BGRA),
			(id)kCVPixelBufferMetalCompatibilityKey: @YES,
		}];
		[v->item addOutput:v->output];
		v->player = [AVPlayer playerWithPlayerItem:v->item];
		v->player.actionAtItemEnd = AVPlayerActionAtItemEndPause;
		[v->item addObserver:v forKeyPath:@"status" options:0 context:statusKey];
		[v->player addObserver:v forKeyPath:@"timeControlStatus" options:0 context:controlKey];
		__weak CautionVideo *weak = v;
		v->timeObserver = [v->player addPeriodicTimeObserverForInterval:CMTimeMakeWithSeconds(0.25, 600)
			queue:dispatch_get_main_queue() usingBlock:^(CMTime t) { [weak poke]; }];
		v->endObserver = [[NSNotificationCenter defaultCenter] addObserverForName:AVPlayerItemDidPlayToEndTimeNotification
			object:v->item queue:[NSOperationQueue mainQueue] usingBlock:^(NSNotification *note) {
				CautionVideo *s = weak;
				if (!s)
					return;
				if (s->loop) {
					[s seek:0];
					[s->player play];
				} else {
					s->ended = YES;
				}
				[s poke];
			}];
		return (__bridge_retained void *)v;
	}
}

void vp_play(void *h) {
	CautionVideo *v = (__bridge CautionVideo *)h;
	if (v->ended)
		[v seek:0];
	[v->player play];
}

void vp_pause(void *h) { [((__bridge CautionVideo *)h)->player pause]; }

void vp_seek(void *h, double t) {
	CautionVideo *v = (__bridge CautionVideo *)h;
	if (!v->primed) {
		v->seekPending = YES, v->seekTo = t;
		return;
	}
	[v seek:t];
}

void vp_set_muted(void *h, int on) { ((__bridge CautionVideo *)h)->player.muted = on != 0; }
void vp_set_volume(void *h, double vol) { ((__bridge CautionVideo *)h)->player.volume = (float)vol; }
void vp_set_loop(void *h, int on) { ((__bridge CautionVideo *)h)->loop = on != 0; }

static double seconds(CMTime t) {
	if (!CMTIME_IS_NUMERIC(t))
		return 0;
	double s = CMTimeGetSeconds(t);
	return isfinite(s) ? s : 0;
}

void vp_state(void *h, vp_status *s) {
	@autoreleasepool {
		CautionVideo *v = (__bridge CautionVideo *)h;
		AVPlayerItem *item = v->item;
		memset(s, 0, sizeof *s);
		s->ready = item.status == AVPlayerItemStatusReadyToPlay;
		NSError *e = item.status == AVPlayerItemStatusFailed ? item.error : v->player.status == AVPlayerStatusFailed ? v->player.error : nil;
		if (e) {
			NSString *msg = e.localizedDescription;
			if (e.localizedFailureReason)
				msg = [NSString stringWithFormat:@"%@ %@", msg, e.localizedFailureReason];
			strlcpy(s->err, msg.UTF8String ? msg.UTF8String : "playback failed", sizeof s->err);
		}
		s->duration = seconds(item.duration);
		s->time = seconds(v->player.currentTime);
		CGSize size = item.presentationSize;
		s->width = (int)size.width, s->height = (int)size.height;
		s->playing = v->player.timeControlStatus != AVPlayerTimeControlStatusPaused;
		s->ended = v->ended;
		s->fresh = atomic_load(&v->fresh);
	}
}

int vp_frame(void *h, void *device, void **tex, void **ct, void **pb, int *w, int *ht) {
	CautionVideo *v = (__bridge CautionVideo *)h;
	CMTime t = [v->output itemTimeForHostTime:CACurrentMediaTime()];
	if (![v->output hasNewPixelBufferForItemTime:t]) {
		if (atomic_load(&v->fresh) && CACurrentMediaTime() - v->freshAt > 2) {
			atomic_store(&v->fresh, 0);
			return 2;
		}
		return 0;
	}
	CVPixelBufferRef buf = [v->output copyPixelBufferForItemTime:t itemTimeForDisplay:NULL];
	if (!buf)
		return 0;
	if (!v->cache || v->cacheDevice != device) {
		if (v->cache)
			CFRelease(v->cache);
		v->cache = NULL;
		if (CVMetalTextureCacheCreate(NULL, NULL, (__bridge id<MTLDevice>)device, NULL, &v->cache) != kCVReturnSuccess) {
			CVPixelBufferRelease(buf);
			return 0;
		}
		v->cacheDevice = device;
	}
	size_t bw = CVPixelBufferGetWidth(buf), bh = CVPixelBufferGetHeight(buf);
	CVMetalTextureRef mt = NULL;
	if (CVMetalTextureCacheCreateTextureFromImage(NULL, v->cache, buf, NULL, MTLPixelFormatBGRA8Unorm, bw, bh, 0, &mt) != kCVReturnSuccess || !mt) {
		CVPixelBufferRelease(buf);
		return 0;
	}
	*tex = (__bridge_retained void *)CVMetalTextureGetTexture(mt);
	*ct = (void *)mt, *pb = (void *)buf;
	*w = (int)bw, *ht = (int)bh;
	CVMetalTextureCacheFlush(v->cache, 0);
	return atomic_exchange(&v->fresh, 0) ? 3 : 1;
}

void vp_close(void *h) {
	@autoreleasepool {
		CautionVideo *v = (__bridge_transfer CautionVideo *)h;
		atomic_store(&v->closed, 1);
		[v->player pause];
		[v->player removeTimeObserver:v->timeObserver];
		[[NSNotificationCenter defaultCenter] removeObserver:v->endObserver];
		[v->item removeObserver:v forKeyPath:@"status" context:statusKey];
		[v->player removeObserver:v forKeyPath:@"timeControlStatus" context:controlKey];
		[v->item removeOutput:v->output];
		[v->player replaceCurrentItemWithPlayerItem:nil];
		if (v->cache)
			CFRelease(v->cache);
		v->cache = NULL;
	}
}
