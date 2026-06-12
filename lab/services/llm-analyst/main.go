package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"github.com/traddy/lab/services/internal/env"
	"github.com/traddy/lab/services/internal/models"
	"github.com/traddy/lab/services/internal/analyst"
)

const (
	topicCDC     = "db.public.signals"
	topicSignals = "market.signals"
)

type Service struct {
	reader *kafka.Reader
	pg     *pgxpool.Pool
	redis  *redis.Client
	ai     *analyst.Analyst
}

func NewService(brokers, dbURL, redisAddr string) (*Service, error) {
	pg, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		return nil, err
	}

	// Prefer CDC topic; fall back to direct signals if CDC not ready
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  []string{brokers},
		GroupID:  "llm-analyst",
		Topic:    topicCDC,
		MinBytes: 1,
		MaxBytes: 10e6,
	})

	return &Service{
		reader: reader,
		pg:     pg,
		redis:  redis.NewClient(&redis.Options{Addr: redisAddr}),
		ai:     analyst.New(),
	}, nil
}

type debeziumEnvelope struct {
	Payload struct {
		After map[string]interface{} `json:"after"`
		Op    string                 `json:"op"`
	} `json:"payload"`
}

func parseDebeziumSignal(data []byte) (*analyst.SignalInput, bool) {
	var env debeziumEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, false
	}
	if env.Payload.Op != "c" && env.Payload.Op != "r" {
		return nil, false
	}
	after := env.Payload.After
	if after == nil {
		return nil, false
	}
	return mapToSignalInput(after)
}

func parseDirectSignal(data []byte) (*analyst.SignalInput, bool) {
	var s models.Signal
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, false
	}
	return &analyst.SignalInput{
		Symbol:  s.Symbol,
		Type:    s.Type,
		RSI:     s.RSI,
		Price:   s.Price,
		SMAFast: s.SMAFast,
		SMASlow: s.SMASlow,
	}, true
}

func mapToSignalInput(m map[string]interface{}) (*analyst.SignalInput, bool) {
	symbol, _ := m["symbol"].(string)
	typ, _ := m["type"].(string)
	if symbol == "" || typ == "" {
		return nil, false
	}
	refID := int64(0)
	if v, ok := m["id"].(float64); ok {
		refID = int64(v)
	}
	return &analyst.SignalInput{
		Symbol:  symbol,
		Type:    typ,
		RSI:     toFloat(m["rsi"]),
		Price:   toFloat(m["price"]),
		SMAFast: toFloat(m["sma_fast"]),
		SMASlow: toFloat(m["sma_slow"]),
		RefID:   refID,
	}, true
}

func toFloat(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	default:
		return 0
	}
}

func (s *Service) saveBrief(ctx context.Context, brief *models.AIBrief) error {
	var refID *int64
	if brief.SignalRefID > 0 {
		refID = &brief.SignalRefID
	}
	_, err := s.pg.Exec(ctx, `
		INSERT INTO ai_briefs (symbol, ts, signal_ref_id, summary, disclaimer)
		VALUES ($1, $2, $3, $4, $5)
	`, brief.Symbol, brief.TS, refID, brief.Summary, brief.Disclaimer)
	if err != nil {
		return err
	}
	data, _ := json.Marshal(brief)
	return s.redis.Set(ctx, fmt.Sprintf("brief:%s", brief.Symbol), data, 600*time.Second).Err()
}

func (s *Service) processSignal(ctx context.Context, in analyst.SignalInput) error {
	prompts := analyst.LoadPrompts(ctx, s.redis)
	brief, err := s.ai.Analyze(ctx, in, prompts)
	if err != nil {
		return err
	}
	if err := s.saveBrief(ctx, brief); err != nil {
		return err
	}
	log.Printf("brief saved for %s (%s): %.80s...", in.Symbol, in.Type, brief.Summary)
	return nil
}

func (s *Service) backfillBriefs(ctx context.Context) {
	rows, err := s.pg.Query(ctx, `
		SELECT s.id, s.symbol, s.type, s.rsi, s.sma_fast, s.sma_slow, s.price
		FROM signals s
		WHERE NOT EXISTS (
			SELECT 1 FROM ai_briefs b WHERE b.signal_ref_id = s.id
		)
		ORDER BY s.ts DESC
		LIMIT 30
	`)
	if err != nil {
		log.Printf("backfill query error: %v", err)
		return
	}
	defer rows.Close()

	var n int
	for rows.Next() {
		var in analyst.SignalInput
		var rsi, smaFast, smaSlow, price float64
		if err := rows.Scan(&in.RefID, &in.Symbol, &in.Type, &rsi, &smaFast, &smaSlow, &price); err != nil {
			continue
		}
		in.RSI, in.Price, in.SMAFast, in.SMASlow = rsi, price, smaFast, smaSlow
		if err := s.processSignal(ctx, in); err != nil {
			log.Printf("backfill error %s: %v", in.Symbol, err)
			continue
		}
		n++
	}
	if n > 0 {
		log.Printf("backfill: %d briefs generados", n)
	}
}

func (s *Service) handleMessage(ctx context.Context, data []byte) error {
	in, ok := parseDebeziumSignal(data)
	if !ok {
		in, ok = parseDirectSignal(data)
	}
	if !ok {
		return nil
	}

	return s.processSignal(ctx, *in)
}

func (s *Service) Run(ctx context.Context) error {
	defer s.reader.Close()
	defer s.pg.Close()

	log.Printf("llm-analyst: consuming %s (MOCK_LLM=%v)", topicCDC, env.GetBool("MOCK_LLM", true))
	s.backfillBriefs(ctx)

	for {
		msg, err := s.reader.ReadMessage(ctx)
		if err != nil {
			return err
		}
		if err := s.handleMessage(ctx, msg.Value); err != nil {
			log.Printf("handle error: %v", err)
		}
	}
}

func main() {
	brokers := env.Get("KAFKA_BROKERS", "localhost:9092")
	dbURL := env.Get("DATABASE_URL", "postgres://traddy:traddy@localhost:5432/traddy?sslmode=disable")
	redisAddr := env.Get("REDIS_ADDR", "localhost:6379")

	svc, err := NewService(brokers, dbURL, redisAddr)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := svc.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
