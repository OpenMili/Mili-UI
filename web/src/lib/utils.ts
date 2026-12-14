import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

export const cn = (...inputs: ClassValue[]) => twMerge(clsx(inputs));

export const formatGB = (gb: number) =>
  gb >= 1024 ? `${(gb / 1024).toFixed(2)} TB` : gb > 0 && gb < 0.1 ? `${(gb * 1024).toFixed(1)} MB` : `${gb.toFixed(1)} GB`;

export const formatLatency = (ms: number | null, timeoutLabel = 'Timeout') =>
  ms === null || ms < 0 ? timeoutLabel : `${ms.toFixed(1)} ms`;

export async function copyText(text: string): Promise<boolean> {
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try { await navigator.clipboard.writeText(text); return true; } catch {}
  }
  const ta = document.createElement('textarea');
  const prev = document.activeElement;
  try {
    ta.value = text;
    ta.readOnly = true;
    ta.style.cssText = 'position:fixed;top:0;left:-9999px;opacity:0';
    // A modal makes elements outside it inert, including clipboard fallbacks.
    (prev?.closest('dialog[open]') ?? document.querySelector('dialog[open]') ?? document.body).appendChild(ta);
    ta.focus({ preventScroll: true });
    ta.select();
    return document.execCommand('copy');
  } catch {
    return false;
  } finally {
    ta.remove();
    if (prev instanceof HTMLElement) prev.focus({ preventScroll: true });
  }
}

export function randomHex(bytes: number): string {
  const arr = new Uint8Array(bytes);
  crypto.getRandomValues(arr);
  return Array.from(arr, (b) => b.toString(16).padStart(2, '0')).join('');
}

export function randomUUID(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) return crypto.randomUUID();
  return `${randomHex(4)}-${randomHex(2)}-4${randomHex(2).slice(1)}-a${randomHex(2).slice(1)}-${randomHex(6)}`;
}

export function randomBase64Key(bytes = 32, urlSafe = true): string {
  const arr = new Uint8Array(bytes);
  crypto.getRandomValues(arr);
  const s = btoa(String.fromCharCode(...arr));
  return urlSafe ? s.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '') : s;
}

export const isIPv6 = (host: string) => host.trim().replace(/^\[|\]$/g, '').includes(':');

export function formatHostPort(host: string, port: number): string {
  const clean = host.trim().replace(/^\[|\]$/g, '');
  return clean.includes(':') ? `[${clean}]:${port}` : `${clean}:${port}`;
}
