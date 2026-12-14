export type ThemePreference = 'system' | 'light' | 'dark';
export type ResolvedTheme = 'light' | 'dark';
const KEY = 'color-scheme';

export const getSystemTheme = (): ResolvedTheme =>
  typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';

export function getStoredPreference(): ThemePreference {
  try { const v = localStorage.getItem(KEY); if (v === 'light' || v === 'dark') return v; } catch {}
  return 'system';
}

export function applyColorScheme(pref: ThemePreference): void {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  try {
    if (pref === 'system') localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, pref);
  } catch {}
  if (meta) meta.content = pref === 'system' ? 'light dark' : pref;
}

export function toggleTwoStateTheme(cur: ThemePreference): ThemePreference {
  const sys = getSystemTheme();
  const next: ThemePreference = (cur === 'system' ? sys : cur) === 'dark' ? 'light' : 'dark';
  const pref: ThemePreference = next === sys ? 'system' : next;
  applyColorScheme(pref);
  return pref;
}
