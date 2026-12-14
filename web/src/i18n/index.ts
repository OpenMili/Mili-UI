import { SHORT_NAME } from '@/lib/brand';
import { zhCN, type TranslationKey } from './locales/zh-CN';
import { LOCALE_OPTIONS, LOCALE_STORAGE_KEY, type LocaleCode } from './types';

export { LOCALE_OPTIONS, LOCALE_STORAGE_KEY, type LocaleCode, type TranslationKey };

const DICTS: Partial<Record<LocaleCode, Record<TranslationKey, string>>> = { 'zh-CN': zhCN };

const LOADERS: Record<Exclude<LocaleCode, 'zh-CN'>, () => Promise<Record<TranslationKey, string>>> = {
  'zh-TW': () => import('./locales/zh-TW').then((m) => m.zhTW),
  'en-US': () => import('./locales/en-US').then((m) => m.enUS),
  'ja-JP': () => import('./locales/ja-JP').then((m) => m.jaJP),
  'ru-RU': () => import('./locales/ru-RU').then((m) => m.ruRU),
};

export const isValidLocale = (v: string | null | undefined): v is LocaleCode =>
  v === 'zh-CN' || v === 'zh-TW' || v === 'en-US' || v === 'ja-JP' || v === 'ru-RU';

export async function ensureLocaleLoaded(locale: LocaleCode): Promise<boolean> {
  if (DICTS[locale]) return false;
  const loader = LOADERS[locale as Exclude<LocaleCode, 'zh-CN'>];
  if (!loader) return false;
  DICTS[locale] = await loader();
  return true;
}

export function getStoredLocale(fallback: LocaleCode = 'zh-CN'): LocaleCode {
  try { const raw = localStorage.getItem(LOCALE_STORAGE_KEY); if (isValidLocale(raw)) return raw; } catch {}
  return fallback;
}

export function storeLocale(locale: LocaleCode): void {
  try { localStorage.setItem(LOCALE_STORAGE_KEY, locale); } catch {}
}

export function applyDocumentLocale(locale: LocaleCode): void {
  document.documentElement.lang = locale;
  document.title = `${SHORT_NAME} · ${(DICTS[locale] ?? zhCN)['app.title']}`;
}

export function translate(locale: LocaleCode, key: TranslationKey, vars?: Record<string, string | number>): string {
  let msg = (DICTS[locale] ?? zhCN)[key] ?? zhCN[key] ?? key;
  if (vars) for (const [k, v] of Object.entries(vars)) msg = msg.replaceAll(`{${k}}`, String(v));
  return msg;
}
