package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"github.com/traddy/lab/services/internal/env"
	"github.com/traddy/lab/services/internal/models"
	"github.com/traddy/lab/services/internal/aggregator"
	"github.com/traddy/lab/services/internal/indicators"
	"github.com/traddy/lab/services/internal/portfolio"
)

const (
	topicTicks   = "market.ticks"
	topicCandles = "market.candles.1m"
	topicSignals = "market.signals"
)

type Processor struct {
	reader       *kafka.Reader
	candleWriter *kafka.Writer
	signalWriter *kafka.Writer
	pg           *pgxpool.Pool
	redis        *redis.Client
	builder      aggregator.CandleBuilder
	closes       []float64
	maxCloses    int
	portfolio    *portfolio.Simulator
}

func NewProcessor(brokers, dbURL, redisAddr string) (*Processor, error) {
	pg, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})

	return &Processor{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers:  []string{brokers},
			Topic:    topicTicks,
			GroupID:  "signal-processor",
			MinBytes: 1,
			MaxBytes: 10e6,
		}),
		candleWriter: &kafka.Writer{
			Addr:     kafka.TCP(brokers),
			Topic:    topicCandles,
			Balancer: &kafka.LeastBytes{},
		},
		signalWriter: &kafka.Writer{
			Addr:     kafka.TCP(brokers),
			Topic:    topicSignals,
			Balancer: &kafka.LeastBytes{},
		},
		pg:        pg,
		redis:     rdb,
		maxCloses: 100,
		portfolio: portfolio.NewSimulator(),
	}, nil
}

func (p *Processor) persistCandle(ctx context.Context, c *models.Candle) error {
	_, err := p.pg.Exec(ctx, `
		INSERT INTO candles_1m (symbol, ts, open, high, low, close, volume)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (symbol, ts) DO UPDATE SET
			high = GREATEST(candles_1m.high, EXCLUDED.high),
			low = LEAST(candles_1m.low, EXCLUDED.low),
			close = EXCLUDED.close,
			volume = candles_1m.volume + EXCLUDED.volume
	`, c.Symbol, c.TS, c.Open, c.High, c.Low, c.Close, c.Volume)
	if err != nil {
		return err
	}

	data, _ := json.Marshal(c)
	pipe := p.redis.Pipeline()
	pipe.Set(ctx, fmt.Sprintf("price:%s", c.Symbol), c.Close, 60*time.Second)
	pipe.Set(ctx, fmt.Sprintf("candle:%s:latest", c.Symbol), data, 120*time.Second)
	_, err = pipe.Exec(ctx)
	return err
}

func (p *Processor) persistSignal(ctx context.Context, s *models.Signal) (int64, error) {
	var id int64
	err := p.pg.QueryRow(ctx, `
		INSERT INTO signals (symbol, ts, type, rsi, sma_fast, sma_slow, confidence, price)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`, s.Symbol, s.TS, s.Type, s.RSI, s.SMAFast, s.SMASlow, s.Confidence, s.Price).Scan(&id)
	if err != nil {
		return 0, err
	}

	data, _ := json.Marshal(s)
	p.redis.Set(ctx, fmt.Sprintf("signal:%s", s.Symbol), data, 300*time.Second)
	return id, nil
}

func (p *Processor) publishJSON(ctx context.Context, w *kafka.Writer, key string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return w.WriteMessages(ctx, kafka.Message{
		Key:   []byte(key),
		Value: data,
	})
}

func (p *Processor) loadHistoricalCloses(ctx context.Context, symbol string) error {
	rows, err := p.pg.Query(ctx, `
		SELECT close FROM candles_1m
		WHERE symbol = $1
		ORDER BY ts ASC
		LIMIT $2
	`, symbol, p.maxCloses)
	if err != nil {
		return err
	}
	defer rows.Close()

	p.closes = p.closes[:0]
	for rows.Next() {
		var closePrice float64
		if err := rows.Scan(&closePrice); err != nil {
			return err
		}
		p.closes = append(p.closes, closePrice)
	}
	return rows.Err()
}

func (p *Processor) onCandleClosed(ctx context.Context, c *models.Candle) error {
	if err := p.persistCandle(ctx, c); err != nil {
		return err
	}
	if err := p.publishJSON(ctx, p.candleWriter, c.Symbol, c); err != nil {
		log.Printf("kafka candle publish error: %v", err)
	}

	p.closes = append(p.closes, c.Close)
	if len(p.closes) > p.maxCloses {
		p.closes = p.closes[len(p.closes)-p.maxCloses:]
	}

	rsi := indicators.RSI(p.closes, 14)
	smaFast := indicators.SMA(p.closes, 9)
	smaSlow := indicators.SMA(p.closes, 21)
	sigType, confidence := indicators.ClassifySignal(rsi, smaFast, smaSlow)

	signal := &models.Signal{
		Symbol:     c.Symbol,
		TS:         c.TS,
		Type:       sigType,
		RSI:        rsi,
		SMAFast:    smaFast,
		SMASlow:    smaSlow,
		Confidence: confidence,
		Price:      c.Close,
	}

	signalID, err := p.persistSignal(ctx, signal)
	if err != nil {
		return err
	}
	if err := p.publishJSON(ctx, p.signalWriter, c.Symbol, signal); err != nil {
		log.Printf("kafka signal publish error: %v", err)
	}

	if trade, err := p.portfolio.Apply(ctx, p.pg, p.redis, signal, signalID); err != nil {
		log.Printf("portfolio error: %v", err)
	} else if trade != nil {
		log.Printf("portfolio %s %s %.4f shares @ %.2f (cash=%.2f)", trade.Side, c.Symbol, trade.Shares, trade.Price, trade.CashAfter)
	}

	log.Printf("candle closed %s O=%.2f C=%.2f signal=%s rsi=%.1f", c.Symbol, c.Open, c.Close, sigType, rsi)
	return nil
}

func (p *Processor) Run(ctx context.Context) error {
	defer p.reader.Close()
	defer p.candleWriter.Close()
	defer p.signalWriter.Close()
	defer p.pg.Close()

	log.Println("signal-processor: consuming market.ticks")

	for {
		msg, err := p.reader.ReadMessage(ctx)
		if err != nil {
			return err
		}

		var tick models.Tick
		if err := json.Unmarshal(msg.Value, &tick); err != nil {
			log.Printf("invalid tick: %v", err)
			continue
		}

		closed := p.builder.AddTick(tick)
		if closed != nil {
			if err := p.onCandleClosed(ctx, closed); err != nil {
				log.Printf("candle error: %v", err)
			}
		}

		// Actualizar precio en Redis en tiempo real
		p.redis.Set(ctx, fmt.Sprintf("price:%s", tick.Symbol), tick.Price, 60*time.Second)
	}
}

func main() {
	brokers := env.Get("KAFKA_BROKERS", "localhost:9092")
	dbURL := env.Get("DATABASE_URL", "postgres://traddy:traddy@localhost:5432/traddy?sslmode=disable")
	redisAddr := env.Get("REDIS_ADDR", "localhost:6379")

	proc, err := NewProcessor(brokers, dbURL, redisAddr)
	if err != nil {
		log.Fatal(err)
	}

	symbol := env.Get("SYMBOL", "BTC")
	if err := proc.loadHistoricalCloses(context.Background(), symbol); err != nil {
		log.Printf("warning: could not load historical closes for %s: %v", symbol, err)
	} else {
		log.Printf("signal-processor: loaded %d closes for %s (SMA9/SMA21 warm-up)", len(proc.closes), symbol)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := proc.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
