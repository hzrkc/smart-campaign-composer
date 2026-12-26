package generation

import (
	"errors"
	"net/http"
	"strings"
	"time"
)

const defaultModel = "claude-sonnet-4-6"

func NewProvider(override, key, model string) (Provider, error) {
	key = strings.TrimSpace(key)
	model = strings.TrimSpace(model)
	switch strings.TrimSpace(override) {
	case "mock":
		return mock{}, nil
	case "":
		if key == "" {
			return mock{}, nil
		}
	case "claude":
		if key == "" {
			return nil, errors.New("LLM_PROVIDER=claude requires ANTHROPIC_API_KEY")
		}
	default:
		return nil, errors.New("LLM_PROVIDER must be mock or claude")
	}
	if model == "" {
		model = defaultModel
	}
	return &claude{
		key: key, model: model, url: "https://api.anthropic.com/v1/messages",
		client: &http.Client{
			Timeout: 60 * time.Second,
			// Never forward the API key to a redirect target.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}
