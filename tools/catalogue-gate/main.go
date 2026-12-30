package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/eumorphon/idapps/internal/e2e"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runContext(ctx, os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, output io.Writer) error {
	return runContext(context.Background(), args, output)
}
func runContext(ctx context.Context, args []string, output io.Writer) error {
	flags := flag.NewFlagSet("catalogue-gate", flag.ContinueOnError)
	flags.SetOutput(output)
	planPath := flags.String("plan", "", "sealed catalogue plan JSON")
	reports := flags.String("reports", "", "dedicated directory containing app-keyed JSON reports")
	runID := flags.String("run-id", "", "expected current CI run ID")
	attempt := flags.Int("attempt", 0, "expected current CI attempt")
	nonce := flags.String("nonce", "", "expected current local nonce")
	planner := flags.String("planner-status", "", "external planner outcome")
	execution := flags.String("execution-status", "", "external selected-jobs outcome")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *planPath == "" || *reports == "" {
		return fmt.Errorf("plan and reports are required; positional arguments are not accepted")
	}
	expected := e2e.Invocation{Kind: e2e.InvocationCI, RunID: *runID, Attempt: *attempt}
	if *nonce != "" {
		if *runID != "" || *attempt != 0 {
			return fmt.Errorf("nonce cannot be combined with a CI run ID or attempt")
		}
		expected = e2e.Invocation{Kind: e2e.InvocationLocal, Nonce: *nonce}
	} else if *runID == "" || *attempt <= 0 {
		return fmt.Errorf("supply a current local nonce or a CI run ID and positive attempt")
	}

	data, err := e2e.ReadEvidenceFile(ctx, *planPath)
	if err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	plan, err := e2e.DecodePlan(data)
	if err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	info, err := os.Lstat(*reports)
	if err != nil {
		return fmt.Errorf("reports: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("reports must be a regular directory")
	}
	entries, err := os.ReadDir(*reports)
	if err != nil {
		return fmt.Errorf("reports: %w", err)
	}
	expectedFiles := make(map[string]bool, len(plan.SelectedApps))
	for _, app := range plan.SelectedApps {
		expectedFiles[app+".json"] = true
	}

	results := make([]e2e.AppResult, 0, len(plan.SelectedApps))
	for _, entry := range entries {
		name := entry.Name()
		if !expectedFiles[name] {
			return fmt.Errorf("unexpected report entry %q", name)
		}
		data, err := e2e.ReadEvidenceFile(ctx, filepath.Join(*reports, name))
		if err != nil {
			return fmt.Errorf("report %q: %w", name, err)
		}
		result, err := e2e.DecodeResult(data)
		if err != nil {
			return fmt.Errorf("report %q: %w", name, err)
		}
		if result.App+".json" != name {
			return fmt.Errorf("report %q contains evidence for %q", name, result.App)
		}
		results = append(results, result)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return e2e.VerifyResults(plan, expected, externalOutcome(*planner), externalOutcome(*execution), results)
}

func externalOutcome(status string) e2e.Outcome {
	outcome := e2e.Outcome{Status: status, Diagnostics: []e2e.Diagnostic{}}
	if status != e2e.StatusPassed {
		outcome.Diagnostics = append(outcome.Diagnostics, e2e.Diagnostic{
			Kind: e2e.DiagnosticExecution, Message: "External job status supplied by the caller",
		})
	}
	return outcome
}
