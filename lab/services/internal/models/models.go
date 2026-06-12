package models

import "time"

type Tick struct {
	Symbol string    `json:"symbol"`
	TS     time.Time `json:"ts"`
	Price  float64   `json:"price"`
	Volume int64     `json:"volume"`
}

type Candle struct {
	Symbol string    `json:"symbol"`
	TS     time.Time `json:"ts"`
	Open   float64   `json:"open"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Close  float64   `json:"close"`
	Volume int64     `json:"volume"`
}

type Signal struct {
	Symbol     string    `json:"symbol"`
	TS         time.Time `json:"ts"`
	Type       string    `json:"type"`
	RSI        float64   `json:"rsi"`
	SMAFast    float64   `json:"sma_fast"`
	SMASlow    float64   `json:"sma_slow"`
	Confidence float64   `json:"confidence"`
	Price      float64   `json:"price"`
}

type AIBrief struct {
	Symbol      string    `json:"symbol"`
	TS          time.Time `json:"ts"`
	SignalRefID int64     `json:"signal_ref_id,omitempty"`
	Summary     string    `json:"summary"`
	Disclaimer  string    `json:"disclaimer"`
}

const Disclaimer = "Contenido educativo, no asesoramiento financiero. Las señales provienen de reglas simplificadas (RSI/SMA) con fines didácticos."

type PortfolioState struct {
	Symbol      string
	Cash        float64
	Shares      float64
	InitialCash float64
	UpdatedAt   time.Time
}

type PortfolioTrade struct {
	ID          int64     `json:"id"`
	Symbol      string    `json:"symbol"`
	SignalID    int64     `json:"signal_id,omitempty"`
	TS          time.Time `json:"ts"`
	Side        string    `json:"side"`
	SignalType  string    `json:"signal_type"`
	Price       float64   `json:"price"`
	Shares      float64   `json:"shares"`
	Amount      float64   `json:"amount"`
	CashAfter   float64   `json:"cash_after"`
	SharesAfter float64   `json:"shares_after"`
}

type PortfolioView struct {
	Symbol       string  `json:"symbol"`
	InitialCash  float64 `json:"initial_cash"`
	Cash         float64 `json:"cash"`
	Shares       float64 `json:"shares"`
	LastPrice    float64 `json:"last_price"`
	TotalValue   float64 `json:"total_value"`
	PnL          float64 `json:"pnl"`
	PnLPct       float64 `json:"pnl_pct"`
	Position     string  `json:"position"`
}

func (v *PortfolioView) Compute() {
	v.TotalValue = v.Cash + v.Shares*v.LastPrice
	v.PnL = v.TotalValue - v.InitialCash
	if v.InitialCash > 0 {
		v.PnLPct = (v.PnL / v.InitialCash) * 100
	}
	if v.Shares > 0.0000001 {
		v.Position = "LONG"
	} else {
		v.Position = "CASH"
	}
}
