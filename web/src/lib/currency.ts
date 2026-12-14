import type { CurrencyCode } from '@/types/panel';

export interface CurrencyMeta { code: CurrencyCode; symbol: string; rateFromUsd: number; zeroDecimal?: boolean; labelKey: string; }

export const CURRENCY_OPTIONS: readonly CurrencyMeta[] = [
  { code: 'CNY', symbol: '¥', rateFromUsd: 7.25, labelKey: 'currency.CNY' },
  { code: 'USD', symbol: '$', rateFromUsd: 1.0, labelKey: 'currency.USD' },
  { code: 'EUR', symbol: '€', rateFromUsd: 0.92, labelKey: 'currency.EUR' },
  { code: 'GBP', symbol: '£', rateFromUsd: 0.79, labelKey: 'currency.GBP' },
  { code: 'JPY', symbol: 'JP¥', rateFromUsd: 154.0, zeroDecimal: true, labelKey: 'currency.JPY' },
  { code: 'HKD', symbol: 'HK$', rateFromUsd: 7.8, labelKey: 'currency.HKD' },
  { code: 'TWD', symbol: 'NT$', rateFromUsd: 32.5, zeroDecimal: true, labelKey: 'currency.TWD' },
  { code: 'SGD', symbol: 'S$', rateFromUsd: 1.34, labelKey: 'currency.SGD' },
  { code: 'RUB', symbol: '₽', rateFromUsd: 98.0, labelKey: 'currency.RUB' },
  { code: 'KRW', symbol: '₩', rateFromUsd: 1390.0, zeroDecimal: true, labelKey: 'currency.KRW' },
] as const;

export const getCurrencyMeta = (code?: string): CurrencyMeta =>
  CURRENCY_OPTIONS.find((c) => c.code === code) ?? CURRENCY_OPTIONS[0];

export const getCurrencySymbol = (code?: string) => getCurrencyMeta(code).symbol;

export const formatCurrencyAmount = (amount: number, code: CurrencyCode, decimals?: number) => {
  const m = getCurrencyMeta(code);
  return `${m.symbol}${amount.toFixed(decimals ?? (m.zeroDecimal ? 0 : 2))}`;
};

export const formatUsdInGlobalCurrency = (usdAmount: number, code: CurrencyCode, decimals?: number) => {
  const m = getCurrencyMeta(code);
  return `${m.symbol}${(usdAmount * m.rateFromUsd).toFixed(decimals ?? (m.zeroDecimal ? 0 : 2))}`;
};

export const formatCostPerGB = (amount: number, code: CurrencyCode) => {
  const m = getCurrencyMeta(code);
  return `${m.symbol}${amount.toFixed(m.zeroDecimal ? 2 : 4)}`;
};
