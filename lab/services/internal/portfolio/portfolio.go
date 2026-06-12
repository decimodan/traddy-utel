package portfolio

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/traddy/lab/services/internal/env"
	"github.com/traddy/lab/services/internal/models"
)

type Simulator struct {
	InitialCash float64
}

func NewSimulator() *Simulator {
	cash := 100.0
	if v := env.Get("PORTFOLIO_INITIAL_CASH", ""); v != "" {
		if f, err := parseFloat(v); err == nil && f > 0 {
			cash = f
		}
	}
	return &Simulator{InitialCash: cash}
}

func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	return f, err
}

func (s *Simulator) Apply(ctx context.Context, pg *pgxpool.Pool, redis *redis.Client, signal *models.Signal, signalID int64) (*models.PortfolioTrade, error) {
	state, err := s.loadOrInit(ctx, pg, signal.Symbol)
	if err != nil {
		return nil, err
	}

	var trade *models.PortfolioTrade
	switch signal.Type {
	case "BUY":
		trade = s.buyAtPrice(state, signal.Symbol, signal.Price, signal.TS, signal.Type, signalID)
	case "SELL":
		trade = s.sellAtPrice(state, signal.Symbol, signal.Price, signal.TS, signal.Type, signalID)
	}

	return s.persistTrade(ctx, pg, redis, state, trade, signal.Price)
}

func (s *Simulator) ManualBuy(ctx context.Context, pg *pgxpool.Pool, redis *redis.Client, symbol string, price float64) (*models.PortfolioTrade, error) {
	state, err := s.loadOrInit(ctx, pg, symbol)
	if err != nil {
		return nil, err
	}
	trade := s.buyAtPrice(state, symbol, price, time.Now().UTC(), "MANUAL", 0)
	if trade == nil {
		return nil, fmt.Errorf("no hay efectivo disponible o ya hay posición abierta")
	}
	return s.persistTrade(ctx, pg, redis, state, trade, price)
}

func (s *Simulator) ManualSell(ctx context.Context, pg *pgxpool.Pool, redis *redis.Client, symbol string, price float64) (*models.PortfolioTrade, error) {
	state, err := s.loadOrInit(ctx, pg, symbol)
	if err != nil {
		return nil, err
	}
	trade := s.sellAtPrice(state, symbol, price, time.Now().UTC(), "MANUAL", 0)
	if trade == nil {
		return nil, fmt.Errorf("no hay posición para vender")
	}
	return s.persistTrade(ctx, pg, redis, state, trade, price)
}

func (s *Simulator) Reset(ctx context.Context, pg *pgxpool.Pool, redis *redis.Client, symbol string, price float64) error {
	state, err := s.loadOrInit(ctx, pg, symbol)
	if err != nil {
		return err
	}
	state.Cash = s.InitialCash
	state.Shares = 0
	state.InitialCash = s.InitialCash
	state.UpdatedAt = time.Now().UTC()
	if err := s.saveState(ctx, pg, state); err != nil {
		return err
	}
	s.cacheState(ctx, redis, state, price)
	return nil
}

func (s *Simulator) buyAtPrice(state *models.PortfolioState, symbol string, price float64, ts time.Time, signalType string, signalID int64) *models.PortfolioTrade {
	if state.Cash <= 0.01 || state.Shares > 0.0000001 || price <= 0 {
		return nil
	}
	shares := state.Cash / price
	amount := state.Cash
	state.Shares = shares
	state.Cash = 0
	return &models.PortfolioTrade{
		Symbol: symbol, TS: ts, Side: "BUY", SignalType: signalType,
		Price: price, Shares: shares, Amount: amount,
		CashAfter: state.Cash, SharesAfter: state.Shares, SignalID: signalID,
	}
}

func (s *Simulator) sellAtPrice(state *models.PortfolioState, symbol string, price float64, ts time.Time, signalType string, signalID int64) *models.PortfolioTrade {
	if state.Shares <= 0.0000001 || price <= 0 {
		return nil
	}
	amount := state.Shares * price
	shares := state.Shares
	state.Cash = amount
	state.Shares = 0
	return &models.PortfolioTrade{
		Symbol: symbol, TS: ts, Side: "SELL", SignalType: signalType,
		Price: price, Shares: shares, Amount: amount,
		CashAfter: state.Cash, SharesAfter: state.Shares, SignalID: signalID,
	}
}

func (s *Simulator) persistTrade(ctx context.Context, pg *pgxpool.Pool, redis *redis.Client, state *models.PortfolioState, trade *models.PortfolioTrade, price float64) (*models.PortfolioTrade, error) {
	state.UpdatedAt = time.Now().UTC()
	if err := s.saveState(ctx, pg, state); err != nil {
		return nil, err
	}
	if trade != nil {
		if err := s.saveTrade(ctx, pg, trade); err != nil {
			return nil, err
		}
	}
	s.cacheState(ctx, redis, state, price)
	return trade, nil
}

func (s *Simulator) loadOrInit(ctx context.Context, pg *pgxpool.Pool, symbol string) (*models.PortfolioState, error) {
	var state models.PortfolioState
	err := pg.QueryRow(ctx, `
		SELECT symbol, cash, shares, initial_cash, updated_at
		FROM portfolio_state WHERE symbol = $1
	`, symbol).Scan(&state.Symbol, &state.Cash, &state.Shares, &state.InitialCash, &state.UpdatedAt)
	if err == nil {
		return &state, nil
	}

	state = models.PortfolioState{
		Symbol: symbol, Cash: s.InitialCash, Shares: 0,
		InitialCash: s.InitialCash, UpdatedAt: time.Now().UTC(),
	}
	_, err = pg.Exec(ctx, `
		INSERT INTO portfolio_state (symbol, cash, shares, initial_cash, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (symbol) DO NOTHING
	`, state.Symbol, state.Cash, state.Shares, state.InitialCash, state.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return s.loadOrInit(ctx, pg, symbol)
}

func (s *Simulator) saveState(ctx context.Context, pg *pgxpool.Pool, state *models.PortfolioState) error {
	_, err := pg.Exec(ctx, `
		UPDATE portfolio_state SET cash = $2, shares = $3, updated_at = $4 WHERE symbol = $1
	`, state.Symbol, state.Cash, state.Shares, state.UpdatedAt)
	return err
}

func (s *Simulator) saveTrade(ctx context.Context, pg *pgxpool.Pool, t *models.PortfolioTrade) error {
	var signalID any
	if t.SignalID > 0 {
		signalID = t.SignalID
	}
	return pg.QueryRow(ctx, `
		INSERT INTO portfolio_trades (symbol, signal_id, ts, side, signal_type, price, shares, amount, cash_after, shares_after)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id
	`, t.Symbol, signalID, t.TS, t.Side, t.SignalType, t.Price, t.Shares, t.Amount, t.CashAfter, t.SharesAfter).Scan(&t.ID)
}

func (s *Simulator) cacheState(ctx context.Context, redis *redis.Client, state *models.PortfolioState, price float64) {
	view := models.PortfolioView{
		Symbol: state.Symbol, InitialCash: state.InitialCash,
		Cash: state.Cash, Shares: state.Shares, LastPrice: price,
	}
	view.Compute()
	data, _ := json.Marshal(view)
	redis.Set(ctx, fmt.Sprintf("portfolio:%s", state.Symbol), data, 300*time.Second)
}
