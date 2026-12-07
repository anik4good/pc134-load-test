package actions

import "app/support/k6script"

// Suite is a named load shape with sensible pass/fail thresholds.
type Suite struct {
	Name        string              `json:"name"`
	Label       string              `json:"label"`
	Description string              `json:"description"`
	Scenario    k6script.Scenario   `json:"scenario"`
	Thresholds  k6script.Thresholds `json:"thresholds"`
}

// Suites are the bundled load shapes; "custom" in the UI starts from load.
var Suites = []Suite{
	{
		Name: "smoke", Label: "Smoke",
		Description: "1 VU hits every selected endpoint once — run this first against any new target.",
		Scenario:    k6script.Scenario{Executor: k6script.SharedIterations, VUs: 1},
		Thresholds:  k6script.Thresholds{P95ms: 3000, FailRatePct: 1, ChecksMinPct: 99},
	},
	{
		Name: "load", Label: "Load",
		Description: "Expected traffic: ramps 0→10 VUs, holds 1 min, ramps down; 0.5–1.5 s think time.",
		Scenario: k6script.Scenario{
			Executor: k6script.RampingVUs,
			Stages:   []k6script.Stage{{Duration: "30s", Target: 10}, {Duration: "1m", Target: 10}, {Duration: "20s", Target: 0}},
			ThinkMin: 0.5, ThinkMax: 1.5,
		},
		Thresholds: k6script.Thresholds{P95ms: 800, P99ms: 2000, FailRatePct: 1, ChecksMinPct: 99},
	},
	{
		Name: "stress", Label: "Stress",
		Description: "Constant 50 req/s for 1 min, no think time — find where latency and errors degrade.",
		Scenario:    k6script.Scenario{Executor: k6script.ConstantArrivalRate, Rate: 50, Duration: "1m", PreAllocated: 50, MaxVUs: 200},
		Thresholds:  k6script.Thresholds{P95ms: 1000, FailRatePct: 5},
	},
	{
		Name: "soak", Label: "Soak",
		Description: "10 VUs for 30 min with 1–3 s think time — leaks, pool exhaustion, slow drift.",
		Scenario:    k6script.Scenario{Executor: k6script.ConstantVUs, VUs: 10, Duration: "30m", ThinkMin: 1, ThinkMax: 3},
		Thresholds:  k6script.Thresholds{P95ms: 800, P99ms: 2000, FailRatePct: 1, ChecksMinPct: 99},
	},
}

// FindSuite returns the named suite.
func FindSuite(name string) (Suite, bool) {
	for _, s := range Suites {
		if s.Name == name {
			return s, true
		}
	}
	return Suite{}, false
}
