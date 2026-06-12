package indicators

import "testing"

func TestSMA(t *testing.T) {
	prices := []float64{10, 11, 12, 13, 14}
	got := SMA(prices, 3)
	want := (12.0 + 13.0 + 14.0) / 3
	if got != want {
		t.Fatalf("SMA(3) = %v, want %v", got, want)
	}
}

func TestSMAInsufficientData(t *testing.T) {
	if SMA([]float64{1, 2}, 5) != 0 {
		t.Fatal("expected 0 with insufficient data")
	}
}

func TestSMA9UsesLastNineCloses(t *testing.T) {
	prices := []float64{180, 182, 185, 187, 188, 190, 191, 192, 193, 195, 198}
	lastNine := prices[len(prices)-9:]
	var sum float64
	for _, p := range lastNine {
		sum += p
	}
	want := sum / 9
	got := SMA(prices, 9)
	if got != want {
		t.Fatalf("SMA(9) = %v, want %v (last nine closes)", got, want)
	}
}

func TestRSI(t *testing.T) {
	prices := []float64{44, 44.5, 45, 45.5, 46, 46.5, 47, 47.5, 48, 48.5, 49, 49.5, 50, 50.5, 51}
	rsi := RSI(prices, 14)
	if rsi <= 50 {
		t.Fatalf("expected RSI > 50 for uptrend, got %v", rsi)
	}
}

func TestClassifySignal(t *testing.T) {
	typ, conf := ClassifySignal(25, 100, 99)
	if typ != "BUY" || conf <= 0 {
		t.Fatalf("expected BUY with confidence, got %s %.2f", typ, conf)
	}
	typ, _ = ClassifySignal(75, 99, 100)
	if typ != "SELL" {
		t.Fatalf("expected SELL, got %s", typ)
	}
	typ, _ = ClassifySignal(50, 100, 100)
	if typ != "HOLD" {
		t.Fatalf("expected HOLD, got %s", typ)
	}
}
