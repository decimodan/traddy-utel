package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/traddy/lab/services/internal/analyst"
	"github.com/traddy/lab/services/internal/env"
	"github.com/traddy/lab/services/internal/models"
)

type promptsPayload struct {
	System       string `json:"system"`
	UserTemplate string `json:"user_template"`
}

type promptsTestPayload struct {
	System       string `json:"system"`
	UserTemplate string `json:"user_template"`
	Symbol       string `json:"symbol"`
	UseLatest    bool   `json:"use_latest"`
	Signal       *struct {
		Type    string  `json:"type"`
		RSI     float64 `json:"rsi"`
		Price   float64 `json:"price"`
		SMAFast float64 `json:"sma_fast"`
		SMASlow float64 `json:"sma_slow"`
	} `json:"signal"`
}

func (s *Server) handlePrompts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handlePromptsGet(w, r)
	case http.MethodPut:
		s.handlePromptsPut(w, r)
	case http.MethodPost:
		switch r.URL.Query().Get("action") {
		case "test":
			s.handlePromptsTest(w, r)
		case "reset":
			s.handlePromptsReset(w, r)
		default:
			http.Error(w, "unknown action", http.StatusBadRequest)
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handlePromptsGet(w http.ResponseWriter, r *http.Request) {
	active, defaults, err := analyst.StoredPrompts(r.Context(), s.redis)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	systemCustom, userCustom := analyst.GetStoredCustom(r.Context(), s.redis)

	jsonOK(w, map[string]interface{}{
		"active":   active,
		"defaults": defaults,
		"custom": map[string]string{
			"system":        systemCustom,
			"user_template": userCustom,
		},
		"variables": []string{"{{symbol}}", "{{type}}", "{{rsi}}", "{{price}}", "{{sma_fast}}", "{{sma_slow}}", "{{trend}}"},
		"mock_llm":  env.GetBool("MOCK_LLM", true),
		"model":    env.Get("OPENAI_MODEL", "llama3.2:1b"),
	})
}

func (s *Server) handlePromptsPut(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var payload promptsPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg := analyst.PromptConfig{System: payload.System, UserTemplate: payload.UserTemplate}.Resolved()
	if err := analyst.SavePrompts(r.Context(), s.redis, cfg); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "saved"})
}

func (s *Server) handlePromptsReset(w http.ResponseWriter, r *http.Request) {
	if err := analyst.ResetPrompts(r.Context(), s.redis); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "reset"})
}

func (s *Server) handlePromptsTest(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var payload promptsTestPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	symbol := payload.Symbol
	if symbol == "" {
		symbol = env.Get("SYMBOL", "BTC")
	}

	var in analyst.SignalInput
	switch {
	case payload.UseLatest:
		in, err = s.latestSignalInput(r, symbol)
		if err != nil {
			in = analyst.SampleSignal(symbol)
		}
	case payload.Signal != nil:
		in = analyst.SampleSignal(symbol)
		in.Type = payload.Signal.Type
		in.RSI = payload.Signal.RSI
		in.Price = payload.Signal.Price
		in.SMAFast = payload.Signal.SMAFast
		in.SMASlow = payload.Signal.SMASlow
	default:
		in = analyst.SampleSignal(symbol)
	}

	prompts := analyst.PromptConfig{
		System:       payload.System,
		UserTemplate: payload.UserTemplate,
	}

	result, err := analyst.New().TestPrompts(r.Context(), in, prompts)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	jsonOK(w, result)
}

func (s *Server) latestSignalInput(r *http.Request, symbol string) (analyst.SignalInput, error) {
	var sig models.Signal
	err := s.pg.QueryRow(r.Context(), `
		SELECT symbol, type, rsi, sma_fast, sma_slow, price
		FROM signals WHERE symbol = $1 ORDER BY ts DESC LIMIT 1
	`, symbol).Scan(&sig.Symbol, &sig.Type, &sig.RSI, &sig.SMAFast, &sig.SMASlow, &sig.Price)
	if err != nil {
		return analyst.SignalInput{}, err
	}
	return analyst.SignalInput{
		Symbol: sig.Symbol, Type: sig.Type, RSI: sig.RSI,
		Price: sig.Price, SMAFast: sig.SMAFast, SMASlow: sig.SMASlow,
	}, nil
}
