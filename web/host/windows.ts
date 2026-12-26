import type { WasmTerm } from './wasm';

export const windowToken = new URLSearchParams(location.search).get('window');

export function openWindow(token: string, title: string, x: number, y: number, w: number, h: number): void {
  const features = ['popup', `width=${w > 0 ? w : innerWidth}`, `height=${h > 0 ? h : innerHeight}`];
  if (x || y) features.push(`left=${x}`, `top=${y}`);
  const url = `${location.pathname}?window=${encodeURIComponent(token)}`;
  const closed = () => globalThis.__cautionTerm?.windowClosed(token);
  const open = (): boolean => {
    const win = window.open(url, '_blank', features.join(','));
    if (!win) return false;
    const timer = setInterval(() => {
      if (!win.closed) return;
      clearInterval(timer);
      closed();
    }, 500);
    return true;
  };
  if (!open()) notice(title, open, closed);
}

let notices: HTMLDivElement | null = null;

function notice(title: string, open: () => boolean, closed: () => void): void {
  if (!notices) {
    notices = document.createElement('div');
    notices.style.cssText =
      'position:fixed;top:12px;left:50%;transform:translateX(-50%);display:flex;flex-direction:column;gap:8px;z-index:10';
    document.body.append(notices);
  }
  const bar = document.createElement('div');
  bar.style.cssText =
    'display:flex;gap:6px;align-items:center;padding:6px;background:#262b33;border:1px solid #3a4150;border-radius:8px;box-shadow:0 4px 16px #0006';
  const button = (label: string, onClick: () => void) => {
    const b = document.createElement('button');
    b.textContent = label;
    b.style.cssText =
      'font:13px system-ui,sans-serif;color:#e8eaf0;background:#2e343e;border:1px solid #4a5262;border-radius:6px;padding:4px 10px;cursor:pointer';
    b.addEventListener('click', () => {
      bar.remove();
      onClick();
    });
    return b;
  };
  const dismiss = button('×', closed);
  dismiss.setAttribute('aria-label', 'Dismiss');
  bar.append(
    button(`Open ${title || 'window'}`, () => {
      if (!open()) closed();
    }),
    dismiss,
  );
  notices.append(bar);
}

export function watchFrame(term: WasmTerm): void {
  let x = screenX;
  let y = screenY;
  window.addEventListener('resize', () => term.frameChanged());
  setInterval(() => {
    if (screenX === x && screenY === y) return;
    x = screenX;
    y = screenY;
    term.frameChanged();
  }, 500);
}
