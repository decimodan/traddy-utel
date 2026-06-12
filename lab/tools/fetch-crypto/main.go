package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type CryptoMeta struct {
	Symbol      string `json:"symbol"`
	Name        string `json:"name"`
	BinancePair string `json:"binance_pair"`
	Icon        string `json:"icon"`
}

var cryptos = []CryptoMeta{
	{Symbol: "BTC", Name: "Bitcoin", BinancePair: "BTCUSDT", Icon: "₿"},
	{Symbol: "ETH", Name: "Ethereum", BinancePair: "ETHUSDT", Icon: "Ξ"},
	{Symbol: "SOL", Name: "Solana", BinancePair: "SOLUSDT", Icon: "S"},
	{Symbol: "ADA", Name: "Cardano", BinancePair: "ADAUSDT", Icon: "A"},
	{Symbol: "DOT", Name: "Polkadot", BinancePair: "DOTUSDT", Icon: "D"},
}

type PricePoint struct {
	Time  int64   `json:"time"`
	Open  float64 `json:"open"`
	High  float64 `json:"high"`
	Low   float64 `json:"low"`
	Close float64 `json:"close"`
	Volume float64 `json:"volume"`
}

type CryptoFile struct {
	Symbol       string       `json:"symbol"`
	Name         string       `json:"name"`
	Icon         string       `json:"icon"`
	Currency     string       `json:"currency"`
	UpdatedAt    string       `json:"updated_at"`
	CurrentPrice float64      `json:"current_price"`
	Change24hPct float64      `json:"change_24h_pct"`
	History      []PricePoint `json:"history"`
}

func main() {
	outDir := flag.String("out", "../data/crypto", "directorio de salida")
	years := flag.Int("years", 5, "años de histórico")
	flag.Parse()

	absOut, err := filepath.Abs(*outDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(absOut, 0o755); err != nil {
		log.Fatal(err)
	}

	end := time.Now().UTC()
	start := end.AddDate(-*years, 0, 0)

	log.Printf("Descargando %d criptomonedas (%d años) → %s", len(cryptos), *years, absOut)

	for _, c := range cryptos {
		log.Printf("  %s (%s)...", c.Symbol, c.BinancePair)
		history, err := fetchBinanceKlines(c.BinancePair, start, end)
		if err != nil {
			log.Fatalf("error %s: %v", c.Symbol, err)
		}
		if len(history) == 0 {
			log.Fatalf("sin datos para %s", c.Symbol)
		}

		last := history[len(history)-1]
		var change24h float64
		if len(history) >= 2 {
			prev := history[len(history)-2].Close
			if prev > 0 {
				change24h = ((last.Close - prev) / prev) * 100
			}
		}

		payload := CryptoFile{
			Symbol:       c.Symbol,
			Name:         c.Name,
			Icon:         c.Icon,
			Currency:     "USD",
			UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
			CurrentPrice: last.Close,
			Change24hPct: change24h,
			History:      history,
		}

		path := filepath.Join(absOut, c.Symbol+".json")
		if err := writeJSON(path, payload); err != nil {
			log.Fatal(err)
		}
		log.Printf("  ✓ %s: %d velas diarias → %s", c.Symbol, len(history), path)
		time.Sleep(300 * time.Millisecond) // respetar rate limit Binance
	}

	log.Println("Descarga completada.")
}

func fetchBinanceKlines(pair string, start, end time.Time) ([]PricePoint, error) {
	var all []PricePoint
	cursor := start.UnixMilli()
	endMs := end.UnixMilli()

	client := &http.Client{Timeout: 30 * time.Second}

	for cursor < endMs {
		url := fmt.Sprintf(
			"https://api.binance.com/api/v3/klines?symbol=%s&interval=1d&startTime=%d&endTime=%d&limit=1000",
			pair, cursor, endMs,
		)
		resp, err := client.Get(url)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("binance %d: %s", resp.StatusCode, string(body))
		}
		if err != nil {
			return nil, err
		}

		var raw [][]interface{}
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, err
		}
		if len(raw) == 0 {
			break
		}

		for _, row := range raw {
			p, err := parseKline(row)
			if err != nil {
				return nil, err
			}
			all = append(all, p)
		}

		lastOpenTime, _ := toInt64(raw[len(raw)-1][0])
		cursor = lastOpenTime + 86400000
		if len(raw) < 1000 {
			break
		}
	}

	return all, nil
}

func parseKline(row []interface{}) (PricePoint, error) {
	openTime, err := toInt64(row[0])
	if err != nil {
		return PricePoint{}, err
	}
	open, _ := strconv.ParseFloat(row[1].(string), 64)
	high, _ := strconv.ParseFloat(row[2].(string), 64)
	low, _ := strconv.ParseFloat(row[3].(string), 64)
	closeP, _ := strconv.ParseFloat(row[4].(string), 64)
	vol, _ := strconv.ParseFloat(row[5].(string), 64)
	return PricePoint{
		Time:   openTime / 1000,
		Open:   open,
		High:   high,
		Low:    low,
		Close:  closeP,
		Volume: vol,
	}, nil
}

func toInt64(v interface{}) (int64, error) {
	switch n := v.(type) {
	case float64:
		return int64(n), nil
	case json.Number:
		return n.Int64()
	default:
		return strconv.ParseInt(fmt.Sprint(v), 10, 64)
	}
}

func writeJSON(path string, v interface{}) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
