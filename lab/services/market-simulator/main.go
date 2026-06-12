package main

import (
	"context"
	"encoding/json"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/traddy/lab/services/internal/env"
	"github.com/traddy/lab/services/internal/models"
)

const topicTicks = "market.ticks"

type Simulator struct {
	producer *kafka.Writer
	symbol   string
	price    float64
}

func NewSimulator(brokers, symbol string, startPrice float64) *Simulator {
	return &Simulator{
		producer: &kafka.Writer{
			Addr:     kafka.TCP(brokers),
			Topic:    topicTicks,
			Balancer: &kafka.LeastBytes{},
		},
		symbol: symbol,
		price:  startPrice,
	}
}

// PublishTick serializa el tick y lo publica en Kafka.
// TODO (Ejercicio 1): revisa la implementación y ajusta el intervalo o random walk.
func (s *Simulator) PublishTick(ctx context.Context, tick models.Tick) error {
	data, err := json.Marshal(tick)
	if err != nil {
		return err
	}
	return s.producer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(tick.Symbol),
		Value: data,
	})
}

func (s *Simulator) nextTick() models.Tick {
	// Random walk: delta entre -0.25 y +0.25
	delta := (rand.Float64() - 0.5) * 0.5
	s.price += delta
	if s.price < 1.0 {
		s.price = 1.0
	}
	volume := int64(50 + rand.Intn(150))
	return models.Tick{
		Symbol: s.symbol,
		TS:     time.Now().UTC(),
		Price:  s.price,
		Volume: volume,
	}
}

func (s *Simulator) Run(ctx context.Context) error {
	interval := env.TickInterval()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.Printf("market-simulator: publishing to %s every %s (symbol=%s)", topicTicks, interval, s.symbol)

	for {
		select {
		case <-ctx.Done():
			return s.producer.Close()
		case <-ticker.C:
			tick := s.nextTick()
			if err := s.PublishTick(ctx, tick); err != nil {
				log.Printf("publish error: %v", err)
				continue
			}
			log.Printf("tick %s %.2f vol=%d", tick.Symbol, tick.Price, tick.Volume)
		}
	}
}

func main() {
	rand.Seed(time.Now().UnixNano())

	brokers := env.Get("KAFKA_BROKERS", "localhost:9092")
	symbol := env.Get("SYMBOL", "BTC")

	sim := NewSimulator(brokers, symbol, 192.0)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := sim.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
