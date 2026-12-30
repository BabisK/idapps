package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	root := flag.String("root", ".", "source checkout")
	cache := flag.String("module-cache", "", "existing module cache outside checkout")
	timeout := flag.Duration("timeout", 10*time.Minute, "overall timeout")
	event := flag.String("event", "", "pr, push, manual-app or manual-all")
	base := flag.String("base", "", "base revision")
	head := flag.String("head", "", "head revision")
	app := flag.String("app", "", "manual app")
	runID := flag.String("run-id", "", "CI run ID")
	attempt := flag.Int("attempt", 0, "CI attempt")
	flag.Parse()
	if flag.NArg() != 0 || *cache == "" || *timeout <= 0 {
		return fmt.Errorf("root, module-cache, positive timeout and event are required; no positional arguments allowed")
	}
	info, err := os.Stat(*cache)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("module cache must be an existing directory")
	}
	invocation := e2e.Invocation{}
	if *runID != "" || *attempt != 0 {
		if *runID == "" || *attempt <= 0 {
			return fmt.Errorf("run-id and positive attempt must be supplied together")
		}
		invocation = e2e.Invocation{Kind: e2e.InvocationCI, RunID: *runID, Attempt: *attempt}
	} else {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		invocation = e2e.Invocation{Kind: e2e.InvocationLocal, Nonce: hex.EncodeToString(b[:])}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	plan, err := e2e.PlanCandidate(ctx, *root, *cache, *timeout, invocation, e2e.SelectionRequest{Mode: *event, Base: *base, Head: *head, App: *app})
	if err != nil {
		return err
	}
	data, err := e2e.EncodePlan(plan)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(data)
	return err
}
