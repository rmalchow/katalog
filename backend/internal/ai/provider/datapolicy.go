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

// openRouterProvider returns the "provider" object of an OpenRouter request for policy, nil when
// nothing is sent. Other backends get nothing: there the policy is the operator's statement about
// their account, disclosed but not sent.
func openRouterProvider(baseURL, policy string) map[string]any {
	if !IsOpenRouter(baseURL) {
		return nil
	}
	switch policy {
	case PolicyNoTraining:
		return map[string]any{"data_collection": "deny"}
	case PolicyZDR:
		return map[string]any{"data_collection": "deny", "zdr": true}
	}
	return nil
}
