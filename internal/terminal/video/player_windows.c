//go:build cgo

#define COBJMACROS
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <initguid.h>
#include <d3d11.h>
#include <d3d10.h>
#include <mfapi.h>
#include <mfmediaengine.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "player_windows.h"
#include "_cgo_export.h"

struct mf_player {
	IMFMediaEngineNotify notify;
	volatile LONG refs, ready, fresh, failed, closed;
	uintptr_t id;
	WCHAR *url;
	IMFMediaEngine *engine;
	IMFDXGIDeviceManager *mgr;
	ID3D11Device *dev;
	ID3D11Texture2D *target;
	int tw, th;
	int play, muted, loop, seekSet;
	double volume, seekTo;
	ULONGLONG freshAt;
	char err[256];
};

static ULONG STDMETHODCALLTYPE n_addref(IMFMediaEngineNotify *n) { return InterlockedIncrement(&((mf_player *)n)->refs); }

static ULONG STDMETHODCALLTYPE n_release(IMFMediaEngineNotify *n) {
	mf_player *p = (mf_player *)n;
	LONG r = InterlockedDecrement(&p->refs);
	if (r == 0) {
		free(p->url);
		free(p);
	}
	return r;
}

static HRESULT STDMETHODCALLTYPE n_query(IMFMediaEngineNotify *n, REFIID riid, void **out) {
	if (IsEqualIID(riid, &IID_IUnknown) || IsEqualIID(riid, &IID_IMFMediaEngineNotify)) {
		*out = n;
		n_addref(n);
		return S_OK;
	}
	*out = NULL;
	return E_NOINTERFACE;
}

static const char *media_error(DWORD code) {
	switch (code) {
	case MF_MEDIA_ENGINE_ERR_ABORTED: return "loading was aborted";
	case MF_MEDIA_ENGINE_ERR_NETWORK: return "network error";
	case MF_MEDIA_ENGINE_ERR_DECODE: return "the video could not be decoded";
	case MF_MEDIA_ENGINE_ERR_SRC_NOT_SUPPORTED: return "unsupported video source";
	case MF_MEDIA_ENGINE_ERR_ENCRYPTED: return "the video is encrypted";
	}
	return "playback failed";
}

static HRESULT STDMETHODCALLTYPE n_event(IMFMediaEngineNotify *n, DWORD ev, DWORD_PTR a, DWORD b) {
	mf_player *p = (mf_player *)n;
	switch (ev) {
	case MF_MEDIA_ENGINE_EVENT_LOADEDMETADATA:
		InterlockedExchange(&p->ready, 1);
		break;
	case MF_MEDIA_ENGINE_EVENT_SEEKED:
	case MF_MEDIA_ENGINE_EVENT_FIRSTFRAMEREADY:
		p->freshAt = GetTickCount64();
		InterlockedExchange(&p->fresh, 1);
		break;
	case MF_MEDIA_ENGINE_EVENT_ERROR:
		snprintf(p->err, sizeof p->err, "%s (0x%08lx)", media_error((DWORD)a), (unsigned long)b);
		InterlockedExchange(&p->failed, 1);
		break;
	case MF_MEDIA_ENGINE_EVENT_PLAYING:
	case MF_MEDIA_ENGINE_EVENT_PAUSE:
	case MF_MEDIA_ENGINE_EVENT_ENDED:
	case MF_MEDIA_ENGINE_EVENT_TIMEUPDATE:
	case MF_MEDIA_ENGINE_EVENT_DURATIONCHANGE:
		break;
	default:
		return S_OK;
	}
	if (!InterlockedCompareExchange(&p->closed, 0, 0))
		videoNotify(p->id);
	return S_OK;
}

static IMFMediaEngineNotifyVtbl notify_vtbl = {n_query, n_addref, n_release, n_event};

mf_player *mf_new(const char *url, uintptr_t id) {
	int n = MultiByteToWideChar(CP_UTF8, 0, url, -1, NULL, 0);
	if (n <= 0)
		return NULL;
	mf_player *p = calloc(1, sizeof *p);
	p->notify.lpVtbl = &notify_vtbl;
	p->refs = 1, p->id = id, p->volume = 1;
	p->url = calloc(n, sizeof(WCHAR));
	MultiByteToWideChar(CP_UTF8, 0, url, -1, p->url, n);
	return p;
}

static HRESULT start(mf_player *p, ID3D11Device *dev) {
	static int up;
	if (!up) {
		CoInitializeEx(NULL, COINIT_MULTITHREADED);
		if (FAILED(MFStartup(MF_VERSION, MFSTARTUP_FULL)))
			return E_FAIL;
		up = 1;
	}
	// the engine decodes into the renderer's device from its own threads
	ID3D10Multithread *mt = NULL;
	if (SUCCEEDED(ID3D11Device_QueryInterface(dev, &IID_ID3D10Multithread, (void **)&mt))) {
		ID3D10Multithread_SetMultithreadProtected(mt, TRUE);
		ID3D10Multithread_Release(mt);
	}
	UINT token = 0;
	HRESULT hr = MFCreateDXGIDeviceManager(&token, &p->mgr);
	if (SUCCEEDED(hr))
		hr = IMFDXGIDeviceManager_ResetDevice(p->mgr, (IUnknown *)dev, token);
	IMFAttributes *attr = NULL;
	if (SUCCEEDED(hr))
		hr = MFCreateAttributes(&attr, 3);
	if (SUCCEEDED(hr)) {
		IMFAttributes_SetUnknown(attr, &MF_MEDIA_ENGINE_DXGI_MANAGER, (IUnknown *)p->mgr);
		IMFAttributes_SetUnknown(attr, &MF_MEDIA_ENGINE_CALLBACK, (IUnknown *)&p->notify);
		IMFAttributes_SetUINT32(attr, &MF_MEDIA_ENGINE_VIDEO_OUTPUT_FORMAT, DXGI_FORMAT_B8G8R8A8_UNORM);
	}
	IMFMediaEngineClassFactory *f = NULL;
	if (SUCCEEDED(hr))
		hr = CoCreateInstance(&CLSID_MFMediaEngineClassFactory, NULL, CLSCTX_INPROC_SERVER, &IID_IMFMediaEngineClassFactory, (void **)&f);
	if (SUCCEEDED(hr))
		hr = IMFMediaEngineClassFactory_CreateInstance(f, 0, attr, &p->engine);
	if (f)
		IMFMediaEngineClassFactory_Release(f);
	if (attr)
		IMFAttributes_Release(attr);
	if (FAILED(hr))
		return hr;
	p->dev = dev;
	ID3D11Device_AddRef(dev);
	IMFMediaEngine_SetAutoPlay(p->engine, FALSE);
	IMFMediaEngine_SetPreload(p->engine, MF_MEDIA_ENGINE_PRELOAD_AUTOMATIC);
	IMFMediaEngine_SetMuted(p->engine, p->muted);
	IMFMediaEngine_SetVolume(p->engine, p->volume);
	IMFMediaEngine_SetLoop(p->engine, p->loop);
	BSTR url = SysAllocString(p->url);
	hr = IMFMediaEngine_SetSource(p->engine, url);
	SysFreeString(url);
	if (p->seekSet)
		IMFMediaEngine_SetCurrentTime(p->engine, p->seekTo);
	if (p->play)
		IMFMediaEngine_Play(p->engine);
	return hr;
}

void mf_play(mf_player *p) {
	p->play = 1;
	if (p->engine)
		IMFMediaEngine_Play(p->engine);
}

void mf_pause(mf_player *p) {
	p->play = 0;
	if (p->engine)
		IMFMediaEngine_Pause(p->engine);
}

void mf_seek(mf_player *p, double t) {
	if (p->engine)
		IMFMediaEngine_SetCurrentTime(p->engine, t);
	else
		p->seekTo = t, p->seekSet = 1;
}

void mf_set_muted(mf_player *p, int on) {
	p->muted = on;
	if (p->engine)
		IMFMediaEngine_SetMuted(p->engine, on);
}

void mf_set_volume(mf_player *p, double vol) {
	p->volume = vol;
	if (p->engine)
		IMFMediaEngine_SetVolume(p->engine, vol);
}

void mf_set_loop(mf_player *p, int on) {
	p->loop = on;
	if (p->engine)
		IMFMediaEngine_SetLoop(p->engine, on);
}

static double or_zero(double v) { return isfinite(v) ? v : 0; }

void mf_state(mf_player *p, mf_status *s) {
	memset(s, 0, sizeof *s);
	if (InterlockedCompareExchange(&p->failed, 0, 0))
		memcpy(s->err, p->err, sizeof s->err);
	if (!p->engine)
		return;
	s->ready = InterlockedCompareExchange(&p->ready, 0, 0);
	s->duration = or_zero(IMFMediaEngine_GetDuration(p->engine));
	s->time = or_zero(IMFMediaEngine_GetCurrentTime(p->engine));
	DWORD w = 0, h = 0;
	IMFMediaEngine_GetNativeVideoSize(p->engine, &w, &h);
	s->width = (int)w, s->height = (int)h;
	s->ended = IMFMediaEngine_IsEnded(p->engine);
	s->playing = !IMFMediaEngine_IsPaused(p->engine) && !s->ended;
	s->fresh = InterlockedCompareExchange(&p->fresh, 0, 0);
}

int mf_frame(mf_player *p, void *device, void **tex, int *w, int *h) {
	if (!p->engine) {
		if (InterlockedCompareExchange(&p->failed, 0, 0))
			return 0;
		HRESULT hr = start(p, (ID3D11Device *)device);
		if (FAILED(hr)) {
			snprintf(p->err, sizeof p->err, "media foundation could not start (0x%08lx)", (unsigned long)hr);
			InterlockedExchange(&p->failed, 1);
			return 2;
		}
		return 0;
	}
	LONGLONG pts;
	if (IMFMediaEngine_OnVideoStreamTick(p->engine, &pts) != S_OK) {
		if (InterlockedCompareExchange(&p->fresh, 0, 0) && GetTickCount64() - p->freshAt > 2000) {
			InterlockedExchange(&p->fresh, 0);
			return 2;
		}
		return 0;
	}
	DWORD vw = 0, vh = 0;
	IMFMediaEngine_GetNativeVideoSize(p->engine, &vw, &vh);
	if (!vw || !vh)
		return 0;
	int flags = 0;
	if (!p->target || p->tw != (int)vw || p->th != (int)vh) {
		if (p->target)
			ID3D11Texture2D_Release(p->target);
		p->target = NULL;
		D3D11_TEXTURE2D_DESC d = {0};
		d.Width = vw, d.Height = vh, d.MipLevels = 1, d.ArraySize = 1;
		d.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
		d.SampleDesc.Count = 1;
		d.Usage = D3D11_USAGE_DEFAULT;
		d.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
		if (FAILED(ID3D11Device_CreateTexture2D(p->dev, &d, NULL, &p->target)))
			return 0;
		p->tw = (int)vw, p->th = (int)vh;
		ID3D11Texture2D_AddRef(p->target);
		*tex = p->target;
		*w = (int)vw, *h = (int)vh;
		flags |= 1;
	}
	MFVideoNormalizedRect src = {0, 0, 1, 1};
	RECT dst = {0, 0, (LONG)vw, (LONG)vh};
	MFARGB border = {0, 0, 0, 255};
	if (SUCCEEDED(IMFMediaEngine_TransferVideoFrame(p->engine, (IUnknown *)p->target, &src, &dst, &border))) {
		flags |= 4;
		if (InterlockedExchange(&p->fresh, 0))
			flags |= 2;
	}
	return flags;
}

void mf_close(mf_player *p) {
	InterlockedExchange(&p->closed, 1);
	if (p->engine) {
		IMFMediaEngine_Shutdown(p->engine);
		IMFMediaEngine_Release(p->engine);
	}
	if (p->target)
		ID3D11Texture2D_Release(p->target);
	if (p->mgr)
		IMFDXGIDeviceManager_Release(p->mgr);
	if (p->dev)
		ID3D11Device_Release(p->dev);
	n_release(&p->notify);
}
