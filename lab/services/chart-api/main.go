package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/traddy/lab/services/internal/env"
	"github.com/traddy/lab/services/internal/models"
	"github.com/traddy/lab/services/internal/portfolio"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type Server struct {
	pg        *pgxpool.Pool
	redis     *redis.Client
	portfolio *portfolio.Simulator
}

func main() {
	dbURL := env.Get("DATABASE_URL", "postgres://traddy:traddy@localhost:5432/traddy?sslmode=disable")
	redisAddr := env.Get("REDIS_ADDR", "localhost:6379")
	addr := env.Get("CHART_API_ADDR", ":8080")

	pg, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pg.Close()

	srv := &Server{
		pg:        pg,
		redis:     redis.NewClient(&redis.Options{Addr: redisAddr}),
		portfolio: portfolio.NewSimulator(),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", srv.handleHealth)
	mux.HandleFunc("/api/config", srv.handleConfig)
	mux.HandleFunc("/api/crypto/", srv.handleCryptoHistory)
	mux.HandleFunc("/api/crypto", srv.handleCryptoList)
	mux.HandleFunc("/api/candles/", srv.handleCandles)
	mux.HandleFunc("/api/signals/", srv.handleSignals)
	mux.HandleFunc("/api/brief/", srv.handleBrief)
	mux.HandleFunc("/api/portfolio/", srv.handlePortfolio)
	mux.HandleFunc("/api/portfolio", srv.handlePortfolio)
	mux.HandleFunc("/api/prompts", srv.handlePrompts)
	mux.HandleFunc("/ws/candles", srv.handleWSCandles)

	handler := cors(mux)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpServer := &http.Server{Addr: addr, Handler: handler}

	go func() {
		log.Printf("chart-api listening on %s", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]string{"status": "ok"})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]string{
		"pipeline_symbol": env.Get("SYMBOL", "BTC"),
	})
}

func symbolFromPath(r *http.Request, prefix string) string {
	return strings.TrimPrefix(r.URL.Path, prefix)
}

func (s *Server) handleCandles(w http.ResponseWriter, r *http.Request) {
	symbol := symbolFromPath(r, "/api/candles/")
	if symbol == "" {
		http.Error(w, "symbol required", http.StatusBadRequest)
		return
	}
	limit := 100
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}

	rows, err := s.pg.Query(r.Context(), `
		SELECT symbol, ts, open, high, low, close, volume
		FROM candles_1m WHERE symbol = $1
		ORDER BY ts ASC LIMIT $2
	`, symbol, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type candleResp struct {
		Time   int64   `json:"time"`
		Open   float64 `json:"open"`
		High   float64 `json:"high"`
		Low    float64 `json:"low"`
		Close  float64 `json:"close"`
		Volume int64   `json:"volume"`
	}

	var candles []candleResp
	for rows.Next() {
		var c models.Candle
		if err := rows.Scan(&c.Symbol, &c.TS, &c.Open, &c.High, &c.Low, &c.Close, &c.Volume); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		candles = append(candles, candleResp{
			Time:   c.TS.Unix(),
			Open:   c.Open,
			High:   c.High,
			Low:    c.Low,
			Close:  c.Close,
			Volume: c.Volume,
		})
	}
	jsonOK(w, candles)
}

func signalPathParts(r *http.Request) (symbol string, history bool) {
	remainder := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/signals/"), "/")
	parts := strings.Split(remainder, "/")
	if len(parts) == 0 || parts[0] == "" {
		return "", false
	}
	symbol = strings.ToUpper(parts[0])
	history = len(parts) > 1 && parts[1] == "history"
	return symbol, history
}

func (s *Server) handleSignals(w http.ResponseWriter, r *http.Request) {
	symbol, history := signalPathParts(r)
	if symbol == "" {
		http.Error(w, "symbol required", http.StatusBadRequest)
		return
	}
	if history {
		switch r.Method {
		case http.MethodGet:
			s.handleSignalHistory(w, r, symbol)
		case http.MethodDelete:
			s.clearSignalHistory(w, r, symbol)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Try Redis first
	val, err := s.redis.Get(r.Context(), fmt.Sprintf("signal:%s", symbol)).Result()
	if err == nil {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(val))
		return
	}

	var sig models.Signal
	err = s.pg.QueryRow(r.Context(), `
		SELECT symbol, ts, type, rsi, sma_fast, sma_slow, confidence, price
		FROM signals WHERE symbol = $1 ORDER BY ts DESC LIMIT 1
	`, symbol).Scan(&sig.Symbol, &sig.TS, &sig.Type, &sig.RSI, &sig.SMAFast, &sig.SMASlow, &sig.Confidence, &sig.Price)
	if err != nil {
		http.Error(w, "no signal found", http.StatusNotFound)
		return
	}
	jsonOK(w, sig)
}

func (s *Server) handleSignalHistory(w http.ResponseWriter, r *http.Request, symbol string) {
	limit := 50
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	rows, err := s.pg.Query(r.Context(), `
		SELECT symbol, ts, type, rsi, sma_fast, sma_slow, confidence, price
		FROM signals WHERE symbol = $1
		ORDER BY ts DESC LIMIT $2
	`, symbol, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var list []models.Signal
	for rows.Next() {
		var sig models.Signal
		if err := rows.Scan(&sig.Symbol, &sig.TS, &sig.Type, &sig.RSI, &sig.SMAFast, &sig.SMASlow, &sig.Confidence, &sig.Price); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		list = append(list, sig)
	}
	if list == nil {
		list = []models.Signal{}
	}
	jsonOK(w, list)
}

func (s *Server) clearSignalHistory(w http.ResponseWriter, r *http.Request, symbol string) {
	ctx := r.Context()
	tx, err := s.pg.Begin(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM ai_briefs WHERE symbol = $1`, symbol); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec(ctx, `
		UPDATE portfolio_trades SET signal_id = NULL
		WHERE symbol = $1 AND signal_id IS NOT NULL
	`, symbol); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tag, err := tx.Exec(ctx, `DELETE FROM signals WHERE symbol = $1`, symbol)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.redis.Del(ctx, fmt.Sprintf("signal:%s", symbol), fmt.Sprintf("brief:%s", symbol))
	jsonOK(w, map[string]interface{}{"deleted": tag.RowsAffected()})
}

func (s *Server) handleBrief(w http.ResponseWriter, r *http.Request) {
	symbol := symbolFromPath(r, "/api/brief/")
	if symbol == "" {
		http.Error(w, "symbol required", http.StatusBadRequest)
		return
	}

	val, err := s.redis.Get(r.Context(), fmt.Sprintf("brief:%s", symbol)).Result()
	if err == nil {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(val))
		return
	}

	var brief models.AIBrief
	err = s.pg.QueryRow(r.Context(), `
		SELECT symbol, ts, COALESCE(signal_ref_id, 0), summary, disclaimer
		FROM ai_briefs WHERE symbol = $1 ORDER BY ts DESC LIMIT 1
	`, symbol).Scan(&brief.Symbol, &brief.TS, &brief.SignalRefID, &brief.Summary, &brief.Disclaimer)
	if err != nil {
		http.Error(w, "no brief found", http.StatusNotFound)
		return
	}
	jsonOK(w, brief)
}

func (s *Server) handleWSCandles(w http.ResponseWriter, r *http.Request) {
	symbol := r.URL.Query().Get("symbol")
	if symbol == "" {
		symbol = env.Get("SYMBOL", "BTC")
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Poll Redis for latest candle updates
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	var lastTS int64
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			val, err := s.redis.Get(ctx, fmt.Sprintf("candle:%s:latest", symbol)).Result()
			if err != nil {
				continue
			}
			var c models.Candle
			if err := json.Unmarshal([]byte(val), &c); err != nil {
				continue
			}
			ts := c.TS.Unix()
			if ts == lastTS {
				continue
			}
			lastTS = ts
			msg := map[string]interface{}{
				"time":   ts,
				"open":   c.Open,
				"high":   c.High,
				"low":    c.Low,
				"close":  c.Close,
				"volume": c.Volume,
			}
			if err := conn.WriteJSON(msg); err != nil {
				return
			}
		}
	}
}

func jsonOK(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
