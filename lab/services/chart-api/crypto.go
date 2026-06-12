package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type cryptoSummary struct {
	Symbol       string  `json:"symbol"`
	Name         string  `json:"name"`
	Icon         string  `json:"icon"`
	Currency     string  `json:"currency"`
	CurrentPrice float64 `json:"current_price"`
	Change24hPct float64 `json:"change_24h_pct"`
	UpdatedAt    string  `json:"updated_at"`
	Rank         int     `json:"rank,omitempty"`
}

type cryptoPoint struct {
	Time  int64   `json:"time"`
	Value float64 `json:"value"`
}

type priceBar struct {
	Time  int64
	Open  float64
	High  float64
	Low   float64
	Close float64
}

var binancePairs = map[string]string{
	"BTC": "BTCUSDT",
	"ETH": "ETHUSDT",
	"SOL": "SOLUSDT",
	"ADA": "ADAUSDT",
	"DOT": "DOTUSDT",
}

var cryptoRanks = map[string]int{
	"BTC": 1, "ETH": 2, "SOL": 6, "ADA": 8, "DOT": 14,
}

func cryptoDataDir() string {
	if d := os.Getenv("CRYPTO_DATA_DIR"); d != "" {
		return d
	}
	for _, candidate := range []string{
		filepath.Join("data", "crypto"),                   // make dev (cwd = lab/)
		filepath.Join("..", "..", "data", "crypto"),       // go run from services/chart-api/
	} {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return filepath.Join("data", "crypto")
}

func (s *Server) handleCryptoList(w http.ResponseWriter, r *http.Request) {
	dir := cryptoDataDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		http.Error(w, "crypto data not found — run: make fetch-crypto", http.StatusNotFound)
		return
	}

	var list []cryptoSummary
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var full cryptoSummary
		if json.Unmarshal(data, &full) != nil {
			continue
		}
		full.Rank = cryptoRanks[full.Symbol]
		list = append(list, full)
	}

	sort.Slice(list, func(i, j int) bool {
		order := map[string]int{"BTC": 0, "ETH": 1, "SOL": 2, "ADA": 3, "DOT": 4}
		return order[list[i].Symbol] < order[list[j].Symbol]
	})
	jsonOK(w, list)
}

func (s *Server) handleCryptoHistory(w http.ResponseWriter, r *http.Request) {
	symbol := strings.TrimPrefix(r.URL.Path, "/api/crypto/")
	symbol = strings.TrimSuffix(symbol, "/")
	symbol = strings.ToUpper(symbol)
	if symbol == "" {
		http.Error(w, "symbol required", http.StatusBadRequest)
		return
	}

	file, err := loadCryptoFile(symbol)
	if err != nil {
		http.Error(w, "symbol not found", http.StatusNotFound)
		return
	}

	rangeKey := r.URL.Query().Get("range")
	if rangeKey == "" {
		rangeKey = "1d"
	}

	var series []cryptoPoint
	var previousClose float64

	switch rangeKey {
	case "1d":
		intraday, prev, err := fetchBinanceIntraday(binancePairs[symbol])
		if err != nil || len(intraday) == 0 {
			bars := file.History
			if len(bars) >= 2 {
				series = barsToSeries(bars[len(bars)-2:])
				previousClose = bars[len(bars)-2].Close
			}
		} else {
			series = intraday
			previousClose = prev
		}
	default:
		bars := filterBarsForRange(file.History, rangeKey)
		series = barsToSeries(bars)
		if len(bars) > 0 {
			previousClose = bars[0].Open
		}
	}

	current := file.CurrentPrice
	if len(series) > 0 {
		current = series[len(series)-1].Value
	}

	changeAbs := current - previousClose
	changePct := pctChange(previousClose, current)
	performances := rangePerformances(file.History)

	jsonOK(w, map[string]interface{}{
		"symbol":          file.Symbol,
		"name":            file.Name,
		"icon":            file.Icon,
		"currency":        file.Currency,
		"pair":            file.Symbol + "USD",
		"exchange":        "Binance",
		"rank":            cryptoRanks[file.Symbol],
		"current_price":   current,
		"previous_close":  previousClose,
		"change_abs":      changeAbs,
		"change_pct":      changePct,
		"change_24h_pct":  file.Change24hPct,
		"updated_at":      file.UpdatedAt,
		"range":           rangeKey,
		"series":          series,
		"range_performance": performances,
	})
}

func loadCryptoFile(symbol string) (*struct {
	Symbol, Name, Icon, Currency, UpdatedAt string
	CurrentPrice, Change24hPct              float64
	History                                 []priceBar
}, error) {
	path := filepath.Join(cryptoDataDir(), symbol+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Symbol       string  `json:"symbol"`
		Name         string  `json:"name"`
		Icon         string  `json:"icon"`
		Currency     string  `json:"currency"`
		CurrentPrice float64 `json:"current_price"`
		Change24hPct float64 `json:"change_24h_pct"`
		UpdatedAt    string  `json:"updated_at"`
		History      []struct {
			Time  int64   `json:"time"`
			Open  float64 `json:"open"`
			High  float64 `json:"high"`
			Low   float64 `json:"low"`
			Close float64 `json:"close"`
		} `json:"history"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	bars := make([]priceBar, len(raw.History))
	for i, h := range raw.History {
		bars[i] = priceBar{h.Time, h.Open, h.High, h.Low, h.Close}
	}
	out := &struct {
		Symbol, Name, Icon, Currency, UpdatedAt string
		CurrentPrice, Change24hPct              float64
		History                                 []priceBar
	}{
		Symbol: raw.Symbol, Name: raw.Name, Icon: raw.Icon, Currency: raw.Currency,
		UpdatedAt: raw.UpdatedAt, CurrentPrice: raw.CurrentPrice,
		Change24hPct: raw.Change24hPct, History: bars,
	}
	return out, nil
}

func fetchBinanceIntraday(pair string) ([]cryptoPoint, float64, error) {
	if pair == "" {
		return nil, 0, fmt.Errorf("unknown pair")
	}
	url := fmt.Sprintf("https://api.binance.com/api/v3/klines?symbol=%s&interval=1h&limit=24", pair)
	resp, err := http.Get(url)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode >= 400 {
		return nil, 0, fmt.Errorf("binance %d", resp.StatusCode)
	}
	var raw [][]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, 0, err
	}
	points := make([]cryptoPoint, 0, len(raw))
	var prevClose float64
	for i, row := range raw {
		ts, _ := toInt64(row[0])
		closeP, _ := strconv.ParseFloat(row[4].(string), 64)
		points = append(points, cryptoPoint{Time: ts / 1000, Value: closeP})
		if i == 0 {
			openP, _ := strconv.ParseFloat(row[1].(string), 64)
			prevClose = openP
		}
	}
	return points, prevClose, nil
}

func toInt64(v interface{}) (int64, error) {
	switch n := v.(type) {
	case float64:
		return int64(n), nil
	default:
		return strconv.ParseInt(fmt.Sprint(v), 10, 64)
	}
}

func barsToSeries(bars []priceBar) []cryptoPoint {
	out := make([]cryptoPoint, len(bars))
	for i, b := range bars {
		out[i] = cryptoPoint{Time: b.Time, Value: b.Close}
	}
	return out
}

func pctChange(from, to float64) float64 {
	if from == 0 {
		return 0
	}
	return ((to - from) / from) * 100
}

func filterBarsForRange(bars []priceBar, rangeKey string) []priceBar {
	if len(bars) == 0 {
		return bars
	}
	last := bars[len(bars)-1]
	now := time.Unix(last.Time, 0).UTC()
	var since time.Time
	switch rangeKey {
	case "1w":
		since = now.AddDate(0, 0, -7)
	case "1m":
		since = now.AddDate(0, -1, 0)
	case "6m":
		since = now.AddDate(0, -6, 0)
	case "ytd":
		since = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	case "1y":
		since = now.AddDate(-1, 0, 0)
	case "5y":
		since = now.AddDate(-5, 0, 0)
	default:
		return bars
	}
	return filterBarsSince(bars, since)
}

func filterBarsSince(bars []priceBar, since time.Time) []priceBar {
	ts := since.Unix()
	var out []priceBar
	for _, b := range bars {
		if b.Time >= ts {
			out = append(out, b)
		}
	}
	if len(out) == 0 {
		return bars
	}
	return out
}

func rangePerformances(bars []priceBar) map[string]float64 {
	if len(bars) < 2 {
		return map[string]float64{}
	}
	now := bars[len(bars)-1]
	nowPrice := now.Close
	nowTime := time.Unix(now.Time, 0).UTC()

	calc := func(since time.Time) float64 {
		filtered := filterBarsSince(bars, since)
		if len(filtered) == 0 {
			return 0
		}
		return pctChange(filtered[0].Open, nowPrice)
	}

	ytd := time.Date(nowTime.Year(), 1, 1, 0, 0, 0, 0, time.UTC)

	return map[string]float64{
		"1d":  pctChange(bars[len(bars)-2].Close, nowPrice),
		"1w":  calc(nowTime.AddDate(0, 0, -7)),
		"1m":  calc(nowTime.AddDate(0, -1, 0)),
		"6m":  calc(nowTime.AddDate(0, -6, 0)),
		"ytd": calc(ytd),
		"1y":  calc(nowTime.AddDate(-1, 0, 0)),
		"5y":  calc(nowTime.AddDate(-5, 0, 0)),
		"max": pctChange(bars[0].Close, nowPrice),
	}
}
