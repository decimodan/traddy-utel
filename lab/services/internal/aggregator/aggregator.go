package aggregator

import (
	"time"

	"github.com/traddy/lab/services/internal/models"
)

// CandleBuilder acumula ticks en ventanas de 1 minuto (OHLCV).
type CandleBuilder struct {
	windowStart time.Time
	symbol      string
	open        float64
	high        float64
	low         float64
	close       float64
	volume      int64
	hasData     bool
}

func truncateToMinute(ts time.Time) time.Time {
	return ts.UTC().Truncate(time.Minute)
}

// AddTick incorpora un tick a la ventana actual.
// TODO (Ejercicio 2): entiende cómo se calcula OHLCV y modifica la ventana si lo necesitas.
func (b *CandleBuilder) AddTick(tick models.Tick) *models.Candle {
	window := truncateToMinute(tick.TS)

	if !b.hasData || !window.Equal(b.windowStart) {
		var closed *models.Candle
		if b.hasData {
			closed = b.build()
		}
		b.reset(window, tick)
		return closed
	}

	if tick.Price > b.high {
		b.high = tick.Price
	}
	if tick.Price < b.low {
		b.low = tick.Price
	}
	b.close = tick.Price
	b.volume += tick.Volume
	return nil
}

func (b *CandleBuilder) reset(window time.Time, tick models.Tick) {
	b.windowStart = window
	b.symbol = tick.Symbol
	b.open = tick.Price
	b.high = tick.Price
	b.low = tick.Price
	b.close = tick.Price
	b.volume = tick.Volume
	b.hasData = true
}

func (b *CandleBuilder) build() *models.Candle {
	return &models.Candle{
		Symbol: b.symbol,
		TS:     b.windowStart,
		Open:   b.open,
		High:   b.high,
		Low:    b.low,
		Close:  b.close,
		Volume: b.volume,
	}
}

// Flush devuelve la vela abierta actual (útil al apagar el servicio).
func (b *CandleBuilder) Flush() *models.Candle {
	if !b.hasData {
		return nil
	}
	return b.build()
}
