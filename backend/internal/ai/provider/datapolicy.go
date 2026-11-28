package provider

import (
	"net/url"
	"strings"
)

// Data policies.
const (
	PolicyNone       = "none"
	PolicyNoTraining = "no_training"
	PolicyZDR        = "zdr"
)

// IsOpenRouter reports whether baseURL points at OpenRouter.
func IsOpenRouter(baseURL string) bool {
	u, err := url.Parse(baseURL)
	return err == nil && strings.EqualFold(u.Hostname(), "openrouter.ai")
}

// openRouterProvider returns the "provider" object of an OpenRouter request, nil for any other
// backend. It always carries require_parameters, so that OpenRouter routes only to upstreams that
// honour every parameter sent, response_format with its JSON Schema above all (ai-degenerate-stop
// design.md Decision 4), and the data policy. Other backends get nothing: there the policy is the
// operator's statement about their account, disclosed but not sent.
func openRouterProvider(baseURL, policy string) map[string]any {
	if !IsOpenRouter(baseURL) {
		return nil
	}
	p := map[string]any{"require_parameters": true}
	switch policy {
	case PolicyNoTraining:
		p["data_collection"] = "deny"
	case PolicyZDR:
		p["data_collection"] = "deny"
		p["zdr"] = true
	}
	return p
}
