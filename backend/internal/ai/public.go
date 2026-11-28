package ai

import (
	"context"
	"log/slog"
)

type publicModels struct {
	Review    *string `json:"review"`
	KataCheck *string `json:"kataCheck"`
}

// publicBlock is the "ai" object of GET /api/v1/instance (ai-provider design.md Decision 18). It says
// what the instance is configured to do, not whether it is healthy right now.
type publicBlock struct {
	Reviews    string        `json:"reviews"`    // off | on_request | on_submit
	KataChecks string        `json:"kataChecks"` // on | off
	Provider   *string       `json:"provider"`
	Models     *publicModels `json:"models"`
	DataPolicy *string       `json:"dataPolicy"`
	Local      bool          `json:"local"`
}

var publicOff = publicBlock{Reviews: "off", KataChecks: "off"}

// PublicBlock returns the ai block for instance.Handler; on a read error it logs and says off.
func (s *Service) PublicBlock(ctx context.Context) any {
	v, err := s.read(ctx, s.DB, false)
	if err != nil {
		slog.Error("ai: public block", "err", err)
		return publicOff
	}
	return public(v.eff)
}

func public(e Settings) publicBlock {
	if e.Provider == "off" {
		return publicOff
	}
	b := publicBlock{Reviews: "off", KataChecks: "off", Provider: strp(e.ProviderDisplayName()), DataPolicy: strp(e.DataPolicy),
		Local: e.Local(), Models: &publicModels{}}
	if e.ReviewMode != "off" && len(e.Models.Review) > 0 {
		b.Reviews, b.Models.Review = e.ReviewMode, strp(e.Models.Review[0])
	}
	if e.KataChecks && len(e.Models.KataCheck) > 0 {
		b.KataChecks, b.Models.KataCheck = "on", strp(e.Models.KataCheck[0])
	}
	return b
}
