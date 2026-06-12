package analyst

import (
	"context"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
)

const (
	redisKeySystem       = "llm:prompt:system"
	redisKeyUserTemplate = "llm:prompt:user_template"
)

// PromptConfig holds optional overrides; empty fields use defaults.
type PromptConfig struct {
	System       string `json:"system"`
	UserTemplate string `json:"user_template"`
}

func DefaultPromptConfig() PromptConfig {
	return PromptConfig{
		System:       DefaultSystemPrompt(),
		UserTemplate: DefaultUserTemplate(),
	}
}

func DefaultSystemPrompt() string {
	return `Eres un analista financiero educativo. Recibes señales cuantitativas de trading generadas por reglas automáticas (RSI y medias móviles).

Tu tarea:
- Explicar en lenguaje claro qué significa la señal para un estudiante.
- Mencionar el RSI y la relación entre medias móviles cuando sea relevante.
- NO recomendar comprar o vender activos reales.
- NO predecir precios futuros.
- Máximo 120 palabras.
- Responde en español.

Formato: un solo párrafo de análisis. No incluyas disclaimer; se añadirá automáticamente.`
}

func DefaultUserTemplate() string {
	return `Símbolo: {{symbol}}
Señal: {{type}}
RSI(14): {{rsi}}
Precio actual: {{price}}
SMA rápida (9): {{sma_fast}}
SMA lenta (21): {{sma_slow}}
Tendencia (SMA9 vs SMA21): {{trend}}

Redacta un brief educativo sobre esta señal en un solo párrafo (máximo 120 palabras, español).`
}

func (p PromptConfig) Resolved() PromptConfig {
	out := DefaultPromptConfig()
	if strings.TrimSpace(p.System) != "" {
		out.System = p.System
	}
	if strings.TrimSpace(p.UserTemplate) != "" {
		out.UserTemplate = p.UserTemplate
	}
	return out
}

func RenderUserTemplate(template string, in SignalInput) string {
	t := template
	if strings.TrimSpace(t) == "" {
		t = DefaultUserTemplate()
	}
	repl := map[string]string{
		"{{symbol}}":   in.Symbol,
		"{{type}}":     in.Type,
		"{{rsi}}":      fmt.Sprintf("%.1f", in.RSI),
		"{{price}}":    fmt.Sprintf("%.2f", in.Price),
		"{{sma_fast}}": fmt.Sprintf("%.2f", in.SMAFast),
		"{{sma_slow}}": fmt.Sprintf("%.2f", in.SMASlow),
		"{{trend}}":    trendLabel(in.SMAFast, in.SMASlow),
	}
	for k, v := range repl {
		t = strings.ReplaceAll(t, k, v)
	}
	return t
}

func BuildPrompt(in SignalInput) string {
	return RenderUserTemplate(DefaultUserTemplate(), in)
}

func LoadPrompts(ctx context.Context, rdb *redis.Client) PromptConfig {
	if rdb == nil {
		return DefaultPromptConfig()
	}
	system, err1 := rdb.Get(ctx, redisKeySystem).Result()
	user, err2 := rdb.Get(ctx, redisKeyUserTemplate).Result()
	cfg := DefaultPromptConfig()
	if err1 == nil && strings.TrimSpace(system) != "" {
		cfg.System = system
	}
	if err2 == nil && strings.TrimSpace(user) != "" {
		cfg.UserTemplate = user
	}
	return cfg
}

func SavePrompts(ctx context.Context, rdb *redis.Client, cfg PromptConfig) error {
	if err := rdb.Set(ctx, redisKeySystem, cfg.System, 0).Err(); err != nil {
		return err
	}
	return rdb.Set(ctx, redisKeyUserTemplate, cfg.UserTemplate, 0).Err()
}

func ResetPrompts(ctx context.Context, rdb *redis.Client) error {
	if err := rdb.Del(ctx, redisKeySystem).Err(); err != nil {
		return err
	}
	return rdb.Del(ctx, redisKeyUserTemplate).Err()
}

func GetStoredCustom(ctx context.Context, rdb *redis.Client) (system, user string) {
	if rdb == nil {
		return "", ""
	}
	system, _ = rdb.Get(ctx, redisKeySystem).Result()
	user, _ = rdb.Get(ctx, redisKeyUserTemplate).Result()
	return system, user
}

func StoredPrompts(ctx context.Context, rdb *redis.Client) (PromptConfig, PromptConfig, error) {
	defaults := DefaultPromptConfig()
	if rdb == nil {
		return defaults, defaults, nil
	}
	system, err1 := rdb.Get(ctx, redisKeySystem).Result()
	user, err2 := rdb.Get(ctx, redisKeyUserTemplate).Result()
	custom := PromptConfig{}
	if err1 == nil {
		custom.System = system
	}
	if err2 == nil {
		custom.UserTemplate = user
	}
	active := custom.Resolved()
	return active, defaults, nil
}
