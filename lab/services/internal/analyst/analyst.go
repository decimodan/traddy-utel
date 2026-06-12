package analyst

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/traddy/lab/services/internal/env"
	"github.com/traddy/lab/services/internal/models"
)

type Analyst struct {
	apiKey   string
	baseURL  string
	model    string
	mockMode bool
	client   *http.Client
}

func New() *Analyst {
	return &Analyst{
		apiKey:   env.Get("OPENAI_API_KEY", ""),
		baseURL:  strings.TrimRight(env.Get("OPENAI_BASE_URL", "https://api.openai.com/v1"), "/"),
		model:    env.Get("OPENAI_MODEL", "gpt-4o-mini"),
		mockMode: env.GetBool("MOCK_LLM", true),
		client:   &http.Client{Timeout: 60 * time.Second},
	}
}

type SignalInput struct {
	Symbol  string  `json:"symbol"`
	Type    string  `json:"type"`
	RSI     float64 `json:"rsi"`
	Price   float64 `json:"price"`
	SMAFast float64 `json:"sma_fast"`
	SMASlow float64 `json:"sma_slow"`
	RefID   int64   `json:"ref_id,omitempty"`
}

func trendLabel(fast, slow float64) string {
	if fast > slow {
		return "alcista"
	}
	return "bajista"
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	MaxTokens   int           `json:"max_tokens"`
	Temperature float64       `json:"temperature"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func mockSummary(in SignalInput) string {
	return fmt.Sprintf(
		"Brief simulado para %s: señal %s con RSI %.1f y precio %.2f. "+
			"La SMA rápida (%.2f) vs lenta (%.2f) indica tendencia %s. "+
			"En modo MOCK no se consulta un LLM real; usa make use-ollama (llama3 local) o configura OPENAI_API_KEY.",
		in.Symbol, in.Type, in.RSI, in.Price, in.SMAFast, in.SMASlow, trendLabel(in.SMAFast, in.SMASlow),
	)
}

// Analyze genera un brief usando prompts activos (Redis o defaults).
func (a *Analyst) Analyze(ctx context.Context, in SignalInput, prompts PromptConfig) (*models.AIBrief, error) {
	resolved := prompts.Resolved()
	var summary string
	var err error

	if a.mockMode || a.apiKey == "" {
		summary = mockSummary(in)
	} else {
		summary, err = a.callLLMWithPrompts(ctx, resolved.System, RenderUserTemplate(resolved.UserTemplate, in))
		if err != nil {
			return nil, err
		}
	}

	summary = truncateWords(summary, 120)

	return &models.AIBrief{
		Symbol:      in.Symbol,
		TS:          time.Now().UTC(),
		SignalRefID: in.RefID,
		Summary:     summary,
		Disclaimer:  models.Disclaimer,
	}, nil
}

func (a *Analyst) callLLMWithPrompts(ctx context.Context, system, user string) (string, error) {
	reqBody := chatRequest{
		Model: a.model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		MaxTokens:   200,
		Temperature: 0.4,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)

	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("LLM API error %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed chatResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty LLM response")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func truncateWords(s string, max int) string {
	words := strings.Fields(s)
	if len(words) <= max {
		return s
	}
	return strings.Join(words[:max], " ") + "..."
}

// TestResult is returned when previewing a prompt from the dashboard.
type TestResult struct {
	Summary      string      `json:"summary"`
	UserRendered string      `json:"user_rendered"`
	SystemUsed   string      `json:"system_used"`
	Signal       SignalInput `json:"signal"`
	Mock         bool        `json:"mock"`
	Model        string      `json:"model"`
}

func (a *Analyst) TestPrompts(ctx context.Context, in SignalInput, prompts PromptConfig) (*TestResult, error) {
	resolved := prompts.Resolved()
	userRendered := RenderUserTemplate(resolved.UserTemplate, in)

	result := &TestResult{
		UserRendered: userRendered,
		SystemUsed:   resolved.System,
		Signal:       in,
		Model:        a.model,
		Mock:         a.mockMode || a.apiKey == "",
	}

	if result.Mock {
		result.Summary = mockSummary(in)
		return result, nil
	}

	summary, err := a.callLLMWithPrompts(ctx, resolved.System, userRendered)
	if err != nil {
		return nil, err
	}
	result.Summary = truncateWords(summary, 120)
	return result, nil
}

func SampleSignal(symbol string) SignalInput {
	if symbol == "" {
		symbol = "BTC"
	}
	return SignalInput{
		Symbol: symbol, Type: "BUY", RSI: 28.5, Price: 192.45,
		SMAFast: 191.2, SMASlow: 190.8,
	}
}
