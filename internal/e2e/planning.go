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
	plan, capture, err := preparePlan(ctx, root, moduleCache, timeout, invocation, request, coverageCheck)
	if capture != nil {
		defer capture.Close()
	}
	return plan, err
}

// preparePlan transfers ownership of the validated capture to its caller on success.
func preparePlan(ctx context.Context, root, moduleCache string, timeout time.Duration, invocation Invocation, request SelectionRequest, coverageCheck func(context.Context, string, time.Duration, string) ([]Coverage, error)) (plan Plan, capture *Checkout, retErr error) {
	if err := invocation.validate(); err != nil {
		return Plan{}, nil, err
	}
	if timeout <= 0 {
		return Plan{}, nil, fmt.Errorf("timeout must be positive")
	}
	// Reject contradictory or unknown modes before any expensive work.
	switch request.Mode {
	case "manual-app":
		if request.App == "" || request.Base != "" || request.Head != "" {
			return Plan{}, nil, fmt.Errorf("invalid manual app request")
		}
	case "manual-all":
		if request.App != "" || request.Base != "" || request.Head != "" {
			return Plan{}, nil, fmt.Errorf("invalid manual all request")
		}
	case "pr", "push":
		if request.App != "" {
			return Plan{}, nil, fmt.Errorf("event request cannot include app")
		}
	default:
		return Plan{}, nil, fmt.Errorf("unknown mode %q", request.Mode)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cache, err := filepath.Abs(moduleCache)
	if err != nil || moduleCache == "" {
		return Plan{}, nil, fmt.Errorf("module cache required")
	}
	cache, err = filepath.EvalSymlinks(cache)
	if err != nil {
		return Plan{}, nil, fmt.Errorf("module cache: %w", err)
	}
	c, err := Capture(ctx, root, cache)
	if c != nil {
		defer func() {
			if retErr != nil {
				_ = c.Close()
			}
		}()
	}
	if err != nil {
		return Plan{}, nil, err
	}
	coverage, err := coverageCheck(ctx, c.Root, timeout, cache)
	if err != nil {
		return Plan{}, nil, fmt.Errorf("coverage: %w", err)
	}
	apps := make([]string, 0, len(coverage))
	for _, v := range coverage {
		apps = append(apps, v.App)
	}
	request, paths, uncertain, err := CompareChanges(ctx, c.source, c.Candidate.Revision, request)
	if err != nil {
		return Plan{}, nil, err
	}
	selection, selected, err := SelectApps(apps, request, paths, uncertain)
	if err != nil {
		return Plan{}, nil, err
	}
	hash, err := inventoryContext(ctx, c.source, "")
	if err != nil {
		return Plan{}, nil, fmt.Errorf("inspect source: %w", err)
	}
	if hash != c.Candidate.ContentSHA256 {
		return Plan{}, nil, fmt.Errorf("checkout changed during planning")
	}
	captured, err := inventoryContext(ctx, c.Root, "")
	if err != nil {
		return Plan{}, nil, fmt.Errorf("inspect capture: %w", err)
	}
	if captured != c.Candidate.ContentSHA256 {
		return Plan{}, nil, fmt.Errorf("captured checkout changed during planning")
	}
	rev, err := git(ctx, c.source, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return Plan{}, nil, fmt.Errorf("inspect revision: %w", err)
	}
	if strings.TrimSpace(string(rev)) != c.Candidate.Revision {
		return Plan{}, nil, fmt.Errorf("checkout revision changed during planning")
	}
	if err := ctx.Err(); err != nil {
		return Plan{}, nil, err
	}
	passed := func() Outcome { return Outcome{Status: StatusPassed, Diagnostics: []Diagnostic{}} }
	plan, err = SealPlan(Plan{Version: Version, Invocation: invocation, Candidate: c.Candidate, Selection: selection, SelectedApps: selected, Prerequisites: Prerequisites{Discovery: passed(), Inventory: passed(), Validation: passed(), Compilation: passed(), Build: passed()}})
	if err != nil {
		return Plan{}, nil, err
	}
	return plan, c, nil
}
