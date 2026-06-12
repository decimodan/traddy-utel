package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/traddy/lab/services/internal/env"
	"github.com/traddy/lab/services/internal/models"
)

func portfolioPathParts(r *http.Request) (symbol string, subpath string) {
	remainder := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/portfolio/"), "/")
	if remainder == "" {
		return "", ""
	}
	parts := strings.Split(remainder, "/")
	symbol = strings.ToUpper(parts[0])
	if len(parts) > 1 {
		subpath = parts[1]
	}
	return symbol, subpath
}

func (s *Server) handlePortfolio(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/portfolio" || r.URL.Path == "/api/portfolio/" {
		symbol := env.Get("SYMBOL", "BTC")
		s.handlePortfolioView(w, r, symbol)
		return
	}

	symbol, subpath := portfolioPathParts(r)
	if symbol == "" {
		http.Error(w, "symbol required", http.StatusBadRequest)
		return
	}

	switch subpath {
	case "":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.handlePortfolioView(w, r, symbol)
	case "trades":
		switch r.Method {
		case http.MethodGet:
			s.handlePortfolioTrades(w, r, symbol)
		case http.MethodDelete:
			s.clearPortfolioTrades(w, r, symbol)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	case "buy", "sell", "reset":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.handlePortfolioAction(w, r, symbol, subpath)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func (s *Server) lastPrice(r *http.Request, symbol string) (float64, error) {
	if val, err := s.redis.Get(r.Context(), "price:"+symbol).Result(); err == nil {
		if p, err := strconv.ParseFloat(val, 64); err == nil && p > 0 {
			return p, nil
		}
	}

	var lastPrice float64
	err := s.pg.QueryRow(r.Context(), `
		SELECT price FROM signals WHERE symbol = $1 ORDER BY ts DESC LIMIT 1
	`, symbol).Scan(&lastPrice)
	if err == nil && lastPrice > 0 {
		return lastPrice, nil
	}
	return 0, fmt.Errorf("precio no disponible para %s", symbol)
}

func (s *Server) handlePortfolioAction(w http.ResponseWriter, r *http.Request, symbol, action string) {
	price, err := s.lastPrice(r, symbol)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	switch action {
	case "buy":
		trade, err := s.portfolio.ManualBuy(r.Context(), s.pg, s.redis, symbol, price)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		jsonOK(w, map[string]interface{}{"trade": trade, "view": s.buildPortfolioView(r, symbol, price)})
	case "sell":
		trade, err := s.portfolio.ManualSell(r.Context(), s.pg, s.redis, symbol, price)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		jsonOK(w, map[string]interface{}{"trade": trade, "view": s.buildPortfolioView(r, symbol, price)})
	case "reset":
		if err := s.portfolio.Reset(r.Context(), s.pg, s.redis, symbol, price); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		jsonOK(w, map[string]interface{}{"view": s.buildPortfolioView(r, symbol, price)})
	}
}

func (s *Server) buildPortfolioView(r *http.Request, symbol string, lastPrice float64) models.PortfolioView {
	if val, err := s.redis.Get(r.Context(), "portfolio:"+symbol).Result(); err == nil {
		var view models.PortfolioView
		if json.Unmarshal([]byte(val), &view) == nil {
			return view
		}
	}

	var state models.PortfolioState
	err := s.pg.QueryRow(r.Context(), `
		SELECT symbol, cash, shares, initial_cash FROM portfolio_state WHERE symbol = $1
	`, symbol).Scan(&state.Symbol, &state.Cash, &state.Shares, &state.InitialCash)
	if err != nil {
		initial := s.portfolio.InitialCash
		view := models.PortfolioView{
			Symbol: symbol, InitialCash: initial, Cash: initial,
			LastPrice: lastPrice, Position: "CASH",
		}
		view.Compute()
		return view
	}

	view := models.PortfolioView{
		Symbol: state.Symbol, InitialCash: state.InitialCash,
		Cash: state.Cash, Shares: state.Shares, LastPrice: lastPrice,
	}
	view.Compute()
	return view
}

func (s *Server) handlePortfolioView(w http.ResponseWriter, r *http.Request, symbol string) {
	if val, err := s.redis.Get(r.Context(), "portfolio:"+symbol).Result(); err == nil {
		var view models.PortfolioView
		if json.Unmarshal([]byte(val), &view) == nil {
			jsonOK(w, view)
			return
		}
	}

	var state models.PortfolioState
	err := s.pg.QueryRow(r.Context(), `
		SELECT symbol, cash, shares, initial_cash FROM portfolio_state WHERE symbol = $1
	`, symbol).Scan(&state.Symbol, &state.Cash, &state.Shares, &state.InitialCash)
	if err != nil {
		initial := 100.0
		view := models.PortfolioView{
			Symbol: symbol, InitialCash: initial, Cash: initial,
			LastPrice: 0, Position: "CASH",
		}
		view.Compute()
		jsonOK(w, view)
		return
	}

	var lastPrice float64
	_ = s.pg.QueryRow(r.Context(), `
		SELECT price FROM signals WHERE symbol = $1 ORDER BY ts DESC LIMIT 1
	`, symbol).Scan(&lastPrice)
	if lastPrice == 0 {
		if val, err := s.redis.Get(r.Context(), "price:"+symbol).Result(); err == nil {
			lastPrice, _ = strconv.ParseFloat(val, 64)
		}
	}

	view := models.PortfolioView{
		Symbol: state.Symbol, InitialCash: state.InitialCash,
		Cash: state.Cash, Shares: state.Shares, LastPrice: lastPrice,
	}
	view.Compute()
	jsonOK(w, view)
}

func (s *Server) handlePortfolioTrades(w http.ResponseWriter, r *http.Request, symbol string) {
	limit := 50
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	rows, err := s.pg.Query(r.Context(), `
		SELECT id, symbol, signal_id, ts, side, signal_type, price, shares, amount, cash_after, shares_after
		FROM portfolio_trades WHERE symbol = $1
		ORDER BY ts DESC LIMIT $2
	`, symbol, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var list []models.PortfolioTrade
	for rows.Next() {
		var t models.PortfolioTrade
		var signalID *int64
		if err := rows.Scan(&t.ID, &t.Symbol, &signalID, &t.TS, &t.Side, &t.SignalType,
			&t.Price, &t.Shares, &t.Amount, &t.CashAfter, &t.SharesAfter); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if signalID != nil {
			t.SignalID = *signalID
		}
		list = append(list, t)
	}
	if list == nil {
		list = []models.PortfolioTrade{}
	}
	jsonOK(w, list)
}

func (s *Server) clearPortfolioTrades(w http.ResponseWriter, r *http.Request, symbol string) {
	tag, err := s.pg.Exec(r.Context(), `DELETE FROM portfolio_trades WHERE symbol = $1`, symbol)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]interface{}{"deleted": tag.RowsAffected()})
}
