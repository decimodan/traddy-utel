import { createAreaChart, updateChartColors } from './chart';
import {
  fetchCryptoDetail,
  fetchCryptoList,
  formatChange,
  formatUpdatedAt,
  TIME_RANGES,
  type CryptoDetail,
  type CryptoSummary,
  type TimeRange,
} from './crypto';
import {
  formatChangeAbs,
  formatMoneyLabel,
  formatMoneyPlain,
  getCurrency,
  onCurrencyChange,
  setCurrency,
  usdToDisplay,
  type DisplayCurrency,
} from './currency';
import {
  clearPortfolioTrades,
  clearSignalHistory,
  fetchBrief,
  fetchPipelineConfig,
  fetchPortfolio,
  fetchPortfolioTrades,
  fetchPrompts,
  fetchSignal,
  fetchSignalHistory,
  portfolioBuy,
  portfolioReset,
  portfolioSell,
  resetPrompts,
  savePrompts,
  testPrompts,
  type PortfolioTrade,
  type PortfolioView,
  type Signal,
} from './api';

const DEFAULT_SYMBOL = import.meta.env.VITE_SYMBOL ?? 'BTC';
let pipelineSymbol = import.meta.env.VITE_PIPELINE_SYMBOL ?? DEFAULT_SYMBOL;
const PIPELINE_INTERVALS = [10, 30, 60] as const;
type PipelineInterval = (typeof PIPELINE_INTERVALS)[number];

let selectedSymbol = DEFAULT_SYMBOL;
let selectedRange: TimeRange = '1d';
let pipelineIntervalSec: PipelineInterval = 30;
let pipelineTimer: ReturnType<typeof setInterval> | null = null;
let chartController: ReturnType<typeof createAreaChart> | null = null;
let lastCryptoList: CryptoSummary[] = [];
let lastDetail: CryptoDetail | null = null;

function renderCurrencySwitch() {
  const buttons = document.querySelectorAll<HTMLButtonElement>('.currency-btn');
  const sync = () => {
    const cur = getCurrency();
    buttons.forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.currency === cur);
    });
  };
  sync();
  buttons.forEach((btn) => {
    btn.addEventListener('click', () => {
      const next = btn.dataset.currency as DisplayCurrency;
      if (!next || next === getCurrency()) return;
      setCurrency(next);
    });
  });
  onCurrencyChange(() => {
    sync();
    if (lastCryptoList.length) renderSidebar(lastCryptoList);
    if (lastDetail) displayAsset(lastDetail);
    void refreshAI();
  });
}

async function init() {
  const chartEl = document.getElementById('chart');
  if (!chartEl) return;

  const config = await fetchPipelineConfig();
  pipelineSymbol = config.pipeline_symbol || pipelineSymbol;

  chartController = createAreaChart(chartEl, true);
  renderCurrencySwitch();
  renderRangeBar();
  renderPipelineIntervalBar();
  void initPromptEditor();
  initPortfolioActions();
  initSignalHistoryActions();

  document.getElementById('fit-chart')?.addEventListener('click', () => {
    chartController?.chart.timeScale().fitContent();
  });

  try {
    const list = await fetchCryptoList();
    lastCryptoList = list;
    renderSidebar(list);
    await loadAsset(selectedSymbol);
  } catch (err) {
    showEmptyState(err instanceof Error ? err.message : 'Error cargando datos');
  }

  document.getElementById('refresh-link')?.addEventListener('click', (e) => {
    e.preventDefault();
    location.reload();
  });

  startPipelinePolling();
}

function renderPipelineIntervalBar() {
  const bar = document.getElementById('pipeline-interval-bar');
  if (!bar) return;

  bar.querySelectorAll('.pipeline-interval-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      const sec = Number((btn as HTMLElement).dataset.interval) as PipelineInterval;
      if (!PIPELINE_INTERVALS.includes(sec) || sec === pipelineIntervalSec) return;
      pipelineIntervalSec = sec;
      bar.querySelectorAll('.pipeline-interval-btn').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      startPipelinePolling();
      void refreshAI();
    });
  });
}

function startPipelinePolling() {
  if (pipelineTimer) clearInterval(pipelineTimer);
  pipelineTimer = setInterval(() => refreshAI(), pipelineIntervalSec * 1000);
}

async function initPromptEditor() {
  const systemEl = document.getElementById('prompt-system') as HTMLTextAreaElement | null;
  const userEl = document.getElementById('prompt-user') as HTMLTextAreaElement | null;
  const statusEl = document.getElementById('prompt-status');
  const resultEl = document.getElementById('prompt-test-result');
  if (!systemEl || !userEl) return;

  const load = async () => {
    const data = await fetchPrompts();
    if (!data) return;
    systemEl.value = data.active.system;
    userEl.value = data.active.user_template;
    if (statusEl) {
      statusEl.textContent = data.mock_llm
        ? `Modo MOCK activo · modelo ${data.model} (Probar usará texto simulado)`
        : `Modelo activo: ${data.model}`;
    }
  };

  await load();

  document.getElementById('prompt-save')?.addEventListener('click', async () => {
    const ok = await savePrompts({ system: systemEl.value, user_template: userEl.value });
    if (statusEl) {
      statusEl.textContent = ok
        ? 'Prompts guardados — el pipeline los usará en la próxima señal'
        : 'Error al guardar';
    }
  });

  document.getElementById('prompt-reset')?.addEventListener('click', async () => {
    const ok = await resetPrompts();
    if (ok) await load();
    if (resultEl) resultEl.classList.add('hidden');
    if (statusEl) statusEl.textContent = ok ? 'Restaurados los prompts por defecto' : 'Error al restaurar';
  });

  document.getElementById('prompt-test')?.addEventListener('click', async () => {
    if (!resultEl || !statusEl) return;
    statusEl.textContent = 'Consultando LLM…';
    resultEl.classList.add('hidden');
    try {
      const result = await testPrompts({
        system: systemEl.value,
        user_template: userEl.value,
        symbol: pipelineSymbol,
        use_latest: true,
      });
      if (!result) throw new Error('Sin respuesta');
      resultEl.classList.remove('hidden');
      resultEl.innerHTML = `
        <div class="prompt-test-meta">${result.mock ? 'MOCK' : result.model} · señal ${result.signal.type} ${result.signal.symbol}</div>
        <strong>Respuesta:</strong> ${result.summary}
        <details style="margin-top:0.5rem">
          <summary style="cursor:pointer;color:#80868b;font-size:0.6875rem">Ver user prompt renderizado</summary>
          <pre style="white-space:pre-wrap;margin:0.35rem 0 0;font-size:0.6875rem">${result.user_rendered}</pre>
        </details>`;
      statusEl.textContent = result.mock ? 'Prueba en modo MOCK' : 'Prueba completada';
    } catch (err) {
      statusEl.textContent = err instanceof Error ? err.message : 'Error al probar prompt';
    }
  });
}

function renderRangeBar() {
  const bar = document.getElementById('range-bar');
  if (!bar) return;

  bar.innerHTML = TIME_RANGES.map(
    (r) => `
    <button class="range-btn ${r.key === selectedRange ? 'active' : ''}" data-range="${r.key}" type="button">
      <span class="range-label">${r.label}</span>
      <span class="range-pct" data-pct-for="${r.key}">—</span>
    </button>`,
  ).join('');

  bar.querySelectorAll('.range-btn').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const range = (btn as HTMLElement).dataset.range as TimeRange;
      if (!range || range === selectedRange) return;
      selectedRange = range;
      bar.querySelectorAll('.range-btn').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      await loadAsset(selectedSymbol);
    });
  });
}

function updateRangePcts(performances: Record<string, number>) {
  for (const [key, pct] of Object.entries(performances)) {
    const el = document.querySelector(`[data-pct-for="${key}"]`);
    if (!el) continue;
    el.textContent = formatChange(pct);
    el.className = `range-pct ${pct >= 0 ? 'up' : 'down'}`;
  }
}

function showEmptyState(message: string) {
  const list = document.getElementById('crypto-list');
  if (list) list.innerHTML = `<li class="empty-state">${message}</li>`;
}

function renderSidebar(list: CryptoSummary[]) {
  const ul = document.getElementById('crypto-list');
  if (!ul) return;

  ul.innerHTML = list
    .map(
      (c) => `
    <li class="crypto-row ${c.symbol === selectedSymbol ? 'active' : ''}" data-symbol="${c.symbol}">
      <div class="crypto-row-left">
        <span class="asset-icon small">${c.icon}</span>
        <div>
          <div class="crypto-name">${c.name}</div>
          <div class="crypto-ticker">${c.symbol}</div>
        </div>
      </div>
      <div class="crypto-row-right">
        <div class="crypto-price">${formatMoneyLabel(c.current_price)}</div>
        <div class="crypto-change ${c.change_24h_pct >= 0 ? 'up' : 'down'}">${formatChange(c.change_24h_pct)}</div>
      </div>
    </li>`,
    )
    .join('');

  ul.querySelectorAll('.crypto-row').forEach((row) => {
    row.addEventListener('click', async () => {
      const symbol = (row as HTMLElement).dataset.symbol;
      if (!symbol) return;
      selectedSymbol = symbol;
      selectedRange = '1d';
      document.querySelectorAll('.range-btn').forEach((b) => {
        b.classList.toggle('active', (b as HTMLElement).dataset.range === '1d');
      });
      ul.querySelectorAll('.crypto-row').forEach((r) => r.classList.remove('active'));
      row.classList.add('active');
      await loadAsset(symbol);
    });
  });
}

async function loadAsset(symbol: string) {
  const detail = await fetchCryptoDetail(symbol, selectedRange);
  lastDetail = detail;
  displayAsset(detail);
  await refreshAI();
}

function displayAsset(detail: CryptoDetail) {
  const positive = detail.change_pct >= 0;

  setText('hero-icon', detail.icon);
  setText('hero-name', detail.name);
  setText('hero-rank', `#${detail.rank}`);
  setText('hero-pair', detail.pair.replace('USD', getCurrency()));
  setText('hero-exchange', detail.exchange);
  setText('hero-price', formatMoneyLabel(detail.current_price));
  setText('hero-updated', formatUpdatedAt(detail.updated_at));

  const absEl = document.getElementById('hero-change-abs');
  const pctEl = document.getElementById('hero-change');
  if (absEl) {
    absEl.textContent = formatChangeAbs(detail.change_abs);
    absEl.className = `change-abs ${positive ? 'up' : 'down'}`;
  }
  if (pctEl) {
    pctEl.textContent = formatChange(detail.change_pct);
    pctEl.className = `change-pct ${positive ? 'up' : 'down'}`;
  }

  const chartEl = document.getElementById('chart');
  if (chartController && chartEl) {
    updateChartColors(chartController, positive);
    chartController.setData(
      detail.series.map((p) => ({ time: p.time, value: usdToDisplay(p.value) })),
    );
    chartController.setPreviousClose(usdToDisplay(detail.previous_close));
  }

  updateRangePcts(detail.range_performance);
}

function setText(id: string, value: string) {
  const el = document.getElementById(id);
  if (el) el.textContent = value;
}

function formatSignalMetrics(signal: {
  rsi: number;
  sma_fast: number;
  sma_slow: number;
  price: number;
}): string {
  const warming = signal.rsi === 50 && signal.sma_fast === 0 && signal.sma_slow === 0;
  const rsi = signal.rsi.toFixed(1);
  const price = formatMoneyLabel(signal.price);
  if (warming) {
    return `Precio sim. ${price} · indicadores calibrando (≈15 min)`;
  }
  return `RSI ${rsi} · SMA9 ${signal.sma_fast.toFixed(2)} · SMA21 ${signal.sma_slow.toFixed(2)} · ${formatMoneyPlain(signal.price)} ${getCurrency()}`;
}

function fallbackSummary(signal: { type: string; rsi: number; sma_fast: number; sma_slow: number }): string {
  const warming = signal.rsi === 50 && signal.sma_fast === 0;
  if (warming) {
    return `Señal ${signal.type}: el pipeline acumula velas de 1 minuto. Con ~15 min de datos el RSI y las medias móviles permitirán detectar BUY o SELL.`;
  }
  if (signal.type === 'HOLD') {
    return `Señal HOLD: RSI ${signal.rsi.toFixed(1)} en rango neutro. Esperando cruce de medias o RSI extremo para BUY/SELL. Generando análisis IA…`;
  }
  return `Señal ${signal.type} detectada. Generando análisis IA…`;
}

function formatSignalTime(iso: string): string {
  try {
    return new Date(iso).toLocaleTimeString('es-ES', {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  } catch {
    return '—';
  }
}

function updatePortfolioButtons(view: PortfolioView | null) {
  const buyBtn = document.getElementById('portfolio-buy') as HTMLButtonElement | null;
  const sellBtn = document.getElementById('portfolio-sell') as HTMLButtonElement | null;
  if (!buyBtn || !sellBtn) return;

  const canBuy = !!view && view.cash > 0.01 && view.shares < 0.0000001;
  const canSell = !!view && view.shares > 0.0000001;
  buyBtn.disabled = !canBuy;
  sellBtn.disabled = !canSell;
}

function setPortfolioStatus(message: string, isError = false) {
  const statusEl = document.getElementById('portfolio-status');
  if (!statusEl) return;
  statusEl.textContent = message;
  statusEl.classList.toggle('error', isError);
}

function initSignalHistoryActions() {
  document.getElementById('signal-history-clear')?.addEventListener('click', async () => {
    const statusEl = document.getElementById('signal-history-status');
    if (
      !window.confirm(
        `¿Borrar todas las señales de ${pipelineSymbol}? También se eliminan los briefs IA asociados.`,
      )
    ) {
      return;
    }
    if (statusEl) statusEl.textContent = 'Borrando historial…';
    try {
      const deleted = await clearSignalHistory(pipelineSymbol);
      if (statusEl) {
        statusEl.textContent =
          deleted > 0 ? `Historial borrado (${deleted} señales)` : 'Historial vacío';
        statusEl.classList.remove('error');
      }
      await refreshAI();
    } catch (err) {
      if (statusEl) {
        statusEl.textContent = err instanceof Error ? err.message : 'Error al borrar historial';
        statusEl.classList.add('error');
      }
    }
  });
}

function initPortfolioActions() {
  const runAction = async (action: 'buy' | 'sell' | 'reset', label: string) => {
    setPortfolioStatus(`${label}…`);
    try {
      const fn =
        action === 'buy' ? portfolioBuy : action === 'sell' ? portfolioSell : portfolioReset;
      await fn(pipelineSymbol);
      setPortfolioStatus(
        action === 'reset' ? 'Cartera reiniciada a $100' : `${label} ejecutada`,
      );
      await refreshAI();
    } catch (err) {
      setPortfolioStatus(err instanceof Error ? err.message : `Error al ${label.toLowerCase()}`, true);
    }
  };

  document.getElementById('portfolio-buy')?.addEventListener('click', () => {
    void runAction('buy', 'Compra');
  });
  document.getElementById('portfolio-sell')?.addEventListener('click', () => {
    void runAction('sell', 'Venta');
  });
  document.getElementById('portfolio-reset')?.addEventListener('click', () => {
    void runAction('reset', 'Reinicio');
  });

  document.getElementById('portfolio-trades-clear')?.addEventListener('click', async () => {
    if (
      !window.confirm(
        `¿Borrar todas las operaciones de cartera de ${pipelineSymbol}? El saldo actual no se modifica.`,
      )
    ) {
      return;
    }
    setPortfolioStatus('Borrando operaciones…');
    try {
      const deleted = await clearPortfolioTrades(pipelineSymbol);
      setPortfolioStatus(
        deleted > 0 ? `Operaciones borradas (${deleted})` : 'Sin operaciones que borrar',
      );
      await refreshAI();
    } catch (err) {
      setPortfolioStatus(
        err instanceof Error ? err.message : 'Error al borrar operaciones',
        true,
      );
    }
  });
}

function renderPortfolio(view: PortfolioView | null, trades: PortfolioTrade[]) {
  const statsEl = document.getElementById('portfolio-stats');
  const tradesEl = document.getElementById('portfolio-trades');
  if (!statsEl || !tradesEl) return;

  if (!view) {
    statsEl.innerHTML = '';
    tradesEl.innerHTML = '<li class="signal-history-empty">Cartera no disponible</li>';
    updatePortfolioButtons(null);
    return;
  }

  const pnlUp = view.pnl >= 0;
  statsEl.innerHTML = `
    <div class="portfolio-stat">
      <span class="portfolio-stat-label">Valor total</span>
      <span class="portfolio-stat-value">${formatMoneyLabel(view.total_value)}</span>
    </div>
    <div class="portfolio-stat">
      <span class="portfolio-stat-label">P&amp;L</span>
      <span class="portfolio-stat-value ${pnlUp ? 'up' : 'down'}">${formatChange(view.pnl_pct)}</span>
    </div>
    <div class="portfolio-stat">
      <span class="portfolio-stat-label">Efectivo</span>
      <span class="portfolio-stat-value">${formatMoneyLabel(view.cash)}</span>
    </div>
    <div class="portfolio-stat">
      <span class="portfolio-stat-label">Posición</span>
      <span class="portfolio-stat-value">${view.position === 'LONG' ? `${view.shares.toFixed(4)} uds` : 'Sin posición'}</span>
    </div>`;

  updatePortfolioButtons(view);

  if (trades.length === 0) {
    tradesEl.innerHTML =
      '<li class="signal-history-empty">Sin operaciones aún — usa Comprar/Vender o espera una señal</li>';
    return;
  }

  tradesEl.innerHTML = trades
    .map(
      (t) => `
    <li class="signal-history-item">
      <span class="signal-history-time">${formatSignalTime(t.ts)}</span>
      <span class="signal-history-type ${t.side.toLowerCase()}">${t.side}</span>
      <span class="signal-history-detail">${t.shares.toFixed(4)} uds @ ${formatMoneyPlain(t.price)}</span>
      <span class="signal-history-price">${formatMoneyPlain(t.amount)}</span>
    </li>`,
    )
    .join('');
}

function renderSignalHistory(history: Signal[]) {
  const ul = document.getElementById('signal-history');
  if (!ul) return;

  const pipelineActive = selectedSymbol === pipelineSymbol;

  if (history.length === 0) {
    ul.innerHTML = `<li class="signal-history-empty">${
      pipelineActive
        ? 'Sin señales aún — se generan al cerrar cada vela (1 min).'
        : `El pipeline en vivo solo simula ${pipelineSymbol}. Cambia a ese activo para ver el historial.`
    }</li>`;
    return;
  }

  ul.innerHTML = history
    .map(
      (s) => `
    <li class="signal-history-item">
      <span class="signal-history-time">${formatSignalTime(s.ts)}</span>
      <span class="signal-history-type ${s.type.toLowerCase()}">${s.type}</span>
      <span class="signal-history-detail">RSI ${s.rsi.toFixed(1)} · SMA9 ${s.sma_fast > 0 ? s.sma_fast.toFixed(2) : '—'} · SMA21 ${s.sma_slow > 0 ? s.sma_slow.toFixed(2) : '—'}</span>
      <span class="signal-history-price">${formatMoneyPlain(s.price)}</span>
    </li>`,
    )
    .join('');
}

async function refreshAI() {
  const badge = document.getElementById('signal-badge');
  const metricsEl = document.getElementById('signal-metrics');
  const summaryEl = document.getElementById('brief-summary');
  const disclaimerEl = document.getElementById('brief-disclaimer');
  if (!badge || !summaryEl || !disclaimerEl) return;

  const historySymbol = selectedSymbol === pipelineSymbol ? selectedSymbol : pipelineSymbol;
  const [signal, brief, history, portfolio, portfolioTrades] = await Promise.all([
    fetchSignal(selectedSymbol),
    fetchBrief(selectedSymbol),
    fetchSignalHistory(historySymbol),
    fetchPortfolio(pipelineSymbol),
    fetchPortfolioTrades(pipelineSymbol),
  ]);

  const signalType = signal?.type ?? '—';
  badge.textContent = signal ? signalType : '…';
  badge.className = `signal-badge ${signal ? signalType.toLowerCase() : 'hold'}`;

  if (metricsEl) {
    metricsEl.textContent = signal ? formatSignalMetrics(signal) : '';
  }

  if (brief) {
    summaryEl.textContent = brief.summary;
    disclaimerEl.textContent = brief.disclaimer;
  } else if (signal) {
    summaryEl.textContent = fallbackSummary(signal);
    disclaimerEl.textContent = 'Contenido educativo, no asesoramiento financiero.';
  } else {
    summaryEl.textContent =
      'Esperando la primera vela del pipeline (cierra cada 1 minuto). El simulador solo genera datos para el símbolo configurado en SYMBOL (.env).';
    disclaimerEl.textContent = 'Contenido educativo, no asesoramiento financiero.';
  }

  renderSignalHistory(history);
  renderPortfolio(portfolio, portfolioTrades);

  const lastEl = document.getElementById('pipeline-last-update');
  if (lastEl) {
    lastEl.textContent = `Actualizado ${new Date().toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit', second: '2-digit' })}`;
  }
}

init();
