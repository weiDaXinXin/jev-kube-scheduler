// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"volcano.sh/volcano/pkg/scheduler/actions/allocate"
)

type config struct {
	provider, model, choices string
	port                     int
}

func (cfg config) chooser() (allocate.Chooser, error) {
	if cfg.provider != "replay" && cfg.choices != "" {
		return nil, fmt.Errorf("-choices requires -provider replay")
	}
	switch cfg.provider {
	case "replay":
		if cfg.model != "" || cfg.port != 0 {
			return nil, fmt.Errorf("replay does not use -model or -local-port")
		}
		if cfg.choices == "" {
			cfg.choices = defaults
		}
		choices := strings.Split(cfg.choices, ",")
		if len(choices) != len(requests) {
			return nil, fmt.Errorf("expected %d comma-separated choices", len(requests))
		}
		return &replay{decisions: choices}, nil
	case allocate.Jev:
		if cfg.port != 0 {
			return nil, fmt.Errorf("jev uses a fixed hosted endpoint; omit -local-port")
		}
		return allocate.HostedJev(cfg.model, os.Getenv("TYPESAFE_API_KEY"))
	case allocate.Kev, allocate.OpenJev:
		if cfg.port == 0 {
			cfg.port = allocate.DefaultPort
		}
		return allocate.LocalProvider(cfg.provider, cfg.model, cfg.port)
	default:
		return nil, fmt.Errorf("unknown provider %q", cfg.provider)
	}
}

type replay struct{ decisions []string }

func (r *replay) Choose(s allocate.State) (string, error) {
	if len(r.decisions) == 0 {
		return "", fmt.Errorf("missing decision for %s", s.Pod)
	}
	choice := r.decisions[0]
	r.decisions = r.decisions[1:]
	return choice, nil
}

// Record all providers at the same boundary, before placement validation.
type recorder struct {
	chooser allocate.Chooser
	result  *report
	err     error
}

func (r *recorder) Choose(s allocate.State) (string, error) {
	start := time.Now()
	choice, err := r.chooser.Choose(s)
	if err != nil {
		r.err = fmt.Errorf("%s decision for %s: %w", r.result.Source, s.Pod, err)
		return "", r.err
	}
	r.result.Steps = append(r.result.Steps, step{Pod: s.Pod, Before: s, Choice: choice, ElapsedMS: time.Since(start).Milliseconds()})
	return choice, nil
}
