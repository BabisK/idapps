package e2e

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// PlanCandidate validates and seals a plan bound to the exact captured checkout.
func PlanCandidate(ctx context.Context, root, moduleCache string, timeout time.Duration, invocation Invocation, request SelectionRequest) (Plan, error) {
	return planCandidateWithCoverage(ctx, root, moduleCache, timeout, invocation, request, checkCatalogueCoverage)
}

// planCandidateWithCoverage allows tests to synchronize source changes after discovery.
func planCandidateWithCoverage(ctx context.Context, root, moduleCache string, timeout time.Duration, invocation Invocation, request SelectionRequest, coverageCheck func(context.Context, string, time.Duration, string) ([]Coverage, error)) (Plan, error) {
	if err := invocation.validate(); err != nil {
		return Plan{}, err
	}
	if timeout <= 0 {
		return Plan{}, fmt.Errorf("timeout must be positive")
	}
	// Reject contradictory or unknown modes before any expensive work.
	switch request.Mode {
	case "manual-app":
		if request.App == "" || request.Base != "" || request.Head != "" {
			return Plan{}, fmt.Errorf("invalid manual app request")
		}
	case "manual-all":
		if request.App != "" || request.Base != "" || request.Head != "" {
			return Plan{}, fmt.Errorf("invalid manual all request")
		}
	case "pr", "push":
		if request.App != "" {
			return Plan{}, fmt.Errorf("event request cannot include app")
		}
	default:
		return Plan{}, fmt.Errorf("unknown mode %q", request.Mode)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cache, err := filepath.Abs(moduleCache)
	if err != nil || moduleCache == "" {
		return Plan{}, fmt.Errorf("module cache required")
	}
	cache, err = filepath.EvalSymlinks(cache)
	if err != nil {
		return Plan{}, fmt.Errorf("module cache: %w", err)
	}
	c, err := Capture(ctx, root, cache)
	if c != nil {
		defer c.Close()
	}
	if err != nil {
		return Plan{}, err
	}
	coverage, err := coverageCheck(ctx, c.Root, timeout, cache)
	if err != nil {
		return Plan{}, fmt.Errorf("coverage: %w", err)
	}
	apps := make([]string, 0, len(coverage))
	for _, v := range coverage {
		apps = append(apps, v.App)
	}
	request, paths, uncertain, err := CompareChanges(ctx, c.source, c.Candidate.Revision, request)
	if err != nil {
		return Plan{}, err
	}
	selection, selected, err := SelectApps(apps, request, paths, uncertain)
	if err != nil {
		return Plan{}, err
	}
	hash, err := inventoryContext(ctx, c.source, "")
	if err != nil {
		return Plan{}, fmt.Errorf("inspect source: %w", err)
	}
	if hash != c.Candidate.ContentSHA256 {
		return Plan{}, fmt.Errorf("checkout changed during planning")
	}
	captured, err := inventoryContext(ctx, c.Root, "")
	if err != nil {
		return Plan{}, fmt.Errorf("inspect capture: %w", err)
	}
	if captured != c.Candidate.ContentSHA256 {
		return Plan{}, fmt.Errorf("captured checkout changed during planning")
	}
	rev, err := git(ctx, c.source, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return Plan{}, fmt.Errorf("inspect revision: %w", err)
	}
	if strings.TrimSpace(string(rev)) != c.Candidate.Revision {
		return Plan{}, fmt.Errorf("checkout revision changed during planning")
	}
	if err := ctx.Err(); err != nil {
		return Plan{}, err
	}
	passed := func() Outcome { return Outcome{Status: StatusPassed, Diagnostics: []Diagnostic{}} }
	return SealPlan(Plan{Version: Version, Invocation: invocation, Candidate: c.Candidate, Selection: selection, SelectedApps: selected, Prerequisites: Prerequisites{Discovery: passed(), Inventory: passed(), Validation: passed(), Compilation: passed(), Build: passed()}})
}
