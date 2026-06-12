export type DisplayCurrency = 'USD' | 'MXN';

const STORAGE_KEY = 'traddy-currency';
const USD_MXN = Number(import.meta.env.VITE_USD_MXN ?? 17.15);

let currency: DisplayCurrency =
  (localStorage.getItem(STORAGE_KEY) as DisplayCurrency | null) ?? 'USD';

type CurrencyListener = () => void;
const listeners = new Set<CurrencyListener>();

export function getCurrency(): DisplayCurrency {
  return currency;
}

export function getUsdMxnRate(): number {
  return USD_MXN;
}

export function setCurrency(next: DisplayCurrency) {
  if (next === currency) return;
  currency = next;
  localStorage.setItem(STORAGE_KEY, next);
  listeners.forEach((fn) => fn());
}

export function onCurrencyChange(fn: CurrencyListener) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function usdToDisplay(usd: number): number {
  return currency === 'MXN' ? usd * USD_MXN : usd;
}

export function formatMoney(usd: number): string {
  const value = usdToDisplay(usd);
  return new Intl.NumberFormat(currency === 'MXN' ? 'es-MX' : 'es-ES', {
    style: 'currency',
    currency,
    maximumFractionDigits: value >= 100 ? 2 : 4,
  }).format(value);
}

export function formatMoneyPlain(usd: number): string {
  const value = usdToDisplay(usd);
  return new Intl.NumberFormat(currency === 'MXN' ? 'es-MX' : 'es-ES', {
    minimumFractionDigits: 2,
    maximumFractionDigits: value >= 100 ? 2 : 4,
  }).format(value);
}

export function formatChangeAbs(usdAbs: number): string {
  const sign = usdAbs >= 0 ? '+' : '−';
  return `${sign}${formatMoneyPlain(Math.abs(usdAbs))}`;
}

export function formatMoneyLabel(usd: number): string {
  return `${formatMoneyPlain(usd)} ${currency}`;
}
