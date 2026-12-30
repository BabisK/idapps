package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string, out io.Writer) error {
	f := flag.NewFlagSet("catalogue-run", flag.ContinueOnError)
	f.SetOutput(out)
	root := f.String("root", ".", "candidate checkout")
	cache := f.String("module-cache", "", "existing module cache outside checkout")
	reports := f.String("reports", "", "fresh invocation reports directory outside checkout")
	app := f.String("app", "", "one app (must be selected by an existing plan)")
	all := f.Bool("all", false, "all apps selected by the plan, or local full inventory")
	planPath := f.String("plan", "", "existing sealed plan; no reselection")
	nonce := f.String("nonce", "", "independently expected current local nonce")
	runID := f.String("run-id", "", "independently expected CI run ID")
	attempt := f.Int("attempt", 0, "independently expected CI run attempt")
	timeout := f.Duration("timeout", 15*time.Minute, "overall preparation and execution budget")
	appTimeout := f.Duration("app-timeout", 5*time.Minute, "per-app execution budget")
	cleanup := f.Duration("cleanup-timeout", 10*time.Second, "each independent cleanup phase budget")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("positional arguments are not accepted")
	}
	opt := e2e.RunOptions{Root: *root, ModuleCache: *cache, Reports: *reports, App: *app, All: *all, OptIn: os.Getenv("IDAPPS_CATALOGUE_E2E") == "1", Timeout: *timeout, AppTimeout: *appTimeout, CleanupTimeout: *cleanup}
	if *planPath != "" {
		data, err := e2e.ReadEvidenceFile(ctx, *planPath)
		if err != nil {
			return err
		}
		p, err := e2e.DecodePlan(data)
		if err != nil {
			return err
		}
		opt.Plan = &p
		if *nonce != "" {
			if *runID != "" || *attempt != 0 {
				return fmt.Errorf("nonce cannot be combined with CI identity")
			}
			opt.Expected = e2e.Invocation{Kind: e2e.InvocationLocal, Nonce: *nonce}
		} else {
			opt.Expected = e2e.Invocation{Kind: e2e.InvocationCI, RunID: *runID, Attempt: *attempt}
		}
	} else if *nonce != "" || *runID != "" || *attempt != 0 {
		return fmt.Errorf("current identity flags require an existing plan; local planning creates a fresh nonce")
	}
	result, err := e2e.RunCatalogue(ctx, opt)
	if result.Reports != "" {
		fmt.Fprintln(out, "reports:", result.Reports)
		if info, statErr := os.Lstat(result.Reports + ".plan.json"); statErr == nil && info.Mode().IsRegular() {
			fmt.Fprintln(out, "plan:", result.Reports+".plan.json")
		}
	}
	return err
}
