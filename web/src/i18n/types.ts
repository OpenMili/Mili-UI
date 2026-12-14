export type LocaleCode = 'zh-CN' | 'zh-TW' | 'en-US' | 'ja-JP' | 'ru-RU';
export interface LocaleOption { code: LocaleCode; label: string; short: string; }
export const LOCALE_OPTIONS: LocaleOption[] = [
  { code: 'zh-CN', label: '简体中文', short: '简中' },
  { code: 'zh-TW', label: '繁體中文', short: '繁中' },
  { code: 'en-US', label: 'English', short: 'EN' },
  { code: 'ja-JP', label: '日本語', short: '日本語' },
  { code: 'ru-RU', label: 'Русский', short: 'RU' },
];
export const LOCALE_STORAGE_KEY = 'openmili-locale';
