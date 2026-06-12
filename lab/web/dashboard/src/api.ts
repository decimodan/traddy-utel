const API_BASE = import.meta.env.VITE_API_URL ?? '';

export async function fetchPipelineConfig(): Promise<{ pipeline_symbol: string }> {
  try {
    const res = await fetch(`${API_BASE}/api/config`);
    if (!res.ok) return { pipeline_symbol: 'BTC' };
    return res.json();
  } catch {
    return { pipeline_symbol: 'BTC' };
  }
}

export type Signal = {
  symbol: string;
  ts: string;
  type: string;
  rsi: number;
  sma_fast: number;
  sma_slow: number;
  confidence: number;
  price: number;
};

export async function fetchSignal(symbol: string): Promise<Signal | null> {
  try {
    const res = await fetch(`${API_BASE}/api/signals/${symbol}`);
    if (!res.ok) return null;
    return res.json();
  } catch {
    return null;
  }
}

export async function fetchSignalHistory(symbol: string, limit = 50): Promise<Signal[]> {
  try {
    const res = await fetch(`${API_BASE}/api/signals/${symbol}/history?limit=${limit}`);
    if (!res.ok) return [];
    return res.json();
  } catch {
    return [];
  }
}

export async function clearSignalHistory(symbol: string): Promise<number> {
  const res = await fetch(`${API_BASE}/api/signals/${symbol}/history`, { method: 'DELETE' });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || 'Error al borrar historial');
  }
  const data = (await res.json()) as { deleted?: number };
  return data.deleted ?? 0;
}

export type PortfolioView = {
  symbol: string;
  initial_cash: number;
  cash: number;
  shares: number;
  last_price: number;
  total_value: number;
  pnl: number;
  pnl_pct: number;
  position: string;
};

export type PortfolioTrade = {
  id: number;
  symbol: string;
  ts: string;
  side: string;
  signal_type: string;
  price: number;
  shares: number;
  amount: number;
  cash_after: number;
  shares_after: number;
};

export async function fetchPortfolio(symbol: string): Promise<PortfolioView | null> {
  try {
    const res = await fetch(`${API_BASE}/api/portfolio/${symbol}`);
    if (!res.ok) return null;
    return res.json();
  } catch {
    return null;
  }
}

export async function fetchPortfolioTrades(symbol: string, limit = 50): Promise<PortfolioTrade[]> {
  try {
    const res = await fetch(`${API_BASE}/api/portfolio/${symbol}/trades?limit=${limit}`);
    if (!res.ok) return [];
    return res.json();
  } catch {
    return [];
  }
}

export type PortfolioActionResult = {
  view: PortfolioView;
  trade?: PortfolioTrade;
};

async function portfolioAction(
  symbol: string,
  action: 'buy' | 'sell' | 'reset',
): Promise<PortfolioActionResult> {
  const res = await fetch(`${API_BASE}/api/portfolio/${symbol}/${action}`, { method: 'POST' });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || `Error al ${action}`);
  }
  return res.json();
}

export function portfolioBuy(symbol: string): Promise<PortfolioActionResult> {
  return portfolioAction(symbol, 'buy');
}

export function portfolioSell(symbol: string): Promise<PortfolioActionResult> {
  return portfolioAction(symbol, 'sell');
}

export function portfolioReset(symbol: string): Promise<PortfolioActionResult> {
  return portfolioAction(symbol, 'reset');
}

export async function clearPortfolioTrades(symbol: string): Promise<number> {
  const res = await fetch(`${API_BASE}/api/portfolio/${symbol}/trades`, { method: 'DELETE' });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || 'Error al borrar operaciones');
  }
  const data = (await res.json()) as { deleted?: number };
  return data.deleted ?? 0;
}

export async function fetchBrief(symbol: string): Promise<{
  summary: string;
  disclaimer: string;
} | null> {
  try {
    const res = await fetch(`${API_BASE}/api/brief/${symbol}`);
    if (!res.ok) return null;
    return res.json();
  } catch {
    return null;
  }
}

export type PromptConfig = {
  system: string;
  user_template: string;
};

export type PromptsResponse = {
  active: PromptConfig;
  defaults: PromptConfig;
  custom: PromptConfig;
  variables: string[];
  mock_llm: boolean;
  model: string;
};

export type PromptTestResult = {
  summary: string;
  user_rendered: string;
  system_used: string;
  signal: {
    symbol: string;
    type: string;
    rsi: number;
    price: number;
    sma_fast: number;
    sma_slow: number;
  };
  mock: boolean;
  model: string;
};

export async function fetchPrompts(): Promise<PromptsResponse | null> {
  try {
    const res = await fetch(`${API_BASE}/api/prompts`);
    if (!res.ok) return null;
    return res.json();
  } catch {
    return null;
  }
}

export async function savePrompts(cfg: PromptConfig): Promise<boolean> {
  try {
    const res = await fetch(`${API_BASE}/api/prompts`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(cfg),
    });
    return res.ok;
  } catch {
    return false;
  }
}

export async function resetPrompts(): Promise<boolean> {
  try {
    const res = await fetch(`${API_BASE}/api/prompts?action=reset`, { method: 'POST' });
    return res.ok;
  } catch {
    return false;
  }
}

export async function testPrompts(
  cfg: PromptConfig & { symbol?: string; use_latest?: boolean },
): Promise<PromptTestResult | null> {
  try {
    const res = await fetch(`${API_BASE}/api/prompts?action=test`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(cfg),
    });
    if (!res.ok) {
      const text = await res.text();
      throw new Error(text || 'Error al probar prompt');
    }
    return res.json();
  } catch (e) {
    throw e;
  }
}
