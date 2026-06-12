export type CryptoSummary = {
  symbol: string;
  name: string;
  icon: string;
  currency: string;
  current_price: number;
  change_24h_pct: number;
  updated_at: string;
  rank?: number;
};

export type CryptoDetail = CryptoSummary & {
  pair: string;
  exchange: string;
  rank: number;
  previous_close: number;
  change_abs: number;
  change_pct: number;
  range: string;
  series: { time: number; value: number }[];
  range_performance: Record<string, number>;
};

export type TimeRange = '1d' | '1w' | '1m' | '6m' | 'ytd' | '1y' | '5y' | 'max';

export const TIME_RANGES: { key: TimeRange; label: string }[] = [
  { key: '1d', label: '1 día' },
  { key: '1w', label: '1 semana' },
  { key: '1m', label: '1 mes' },
  { key: '6m', label: '6 meses' },
  { key: 'ytd', label: 'Año hasta la fecha' },
  { key: '1y', label: '1 año' },
  { key: '5y', label: '5 años' },
  { key: 'max', label: 'Todo el tiempo' },
];

const API_BASE = import.meta.env.VITE_API_URL ?? '';

export async function fetchCryptoList(): Promise<CryptoSummary[]> {
  const res = await fetch(`${API_BASE}/api/crypto`);
  if (!res.ok) throw new Error('No hay datos crypto. Ejecuta: make fetch-crypto');
  return res.json();
}

export async function fetchCryptoDetail(symbol: string, range: TimeRange = '1d'): Promise<CryptoDetail> {
  const res = await fetch(`${API_BASE}/api/crypto/${symbol}?range=${range}`);
  if (!res.ok) throw new Error(`Historial no encontrado: ${symbol}`);
  return res.json();
}

export function formatPrice(value: number, currency = 'USD'): string {
  return new Intl.NumberFormat('es-ES', {
    style: 'currency',
    currency,
    maximumFractionDigits: value >= 100 ? 2 : 4,
  }).format(value);
}

export function formatPricePlain(value: number): string {
  return new Intl.NumberFormat('es-ES', {
    minimumFractionDigits: 2,
    maximumFractionDigits: value >= 100 ? 2 : 4,
  }).format(value);
}

export function formatChange(pct: number): string {
  const sign = pct >= 0 ? '+' : '';
  return `${sign}${pct.toFixed(2).replace('.', ',')}%`;
}

export function formatChangeAbs(abs: number): string {
  const sign = abs >= 0 ? '+' : '';
  return `${sign}${formatPricePlain(Math.abs(abs))}`;
}

export function formatUpdatedAt(iso: string): string {
  try {
    const d = new Date(iso);
    return `A partir de hoy a las ${d.toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' })}`;
  } catch {
    return '';
  }
}
