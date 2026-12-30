package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// RunOptions requires explicit opt-in and an existing external module cache.
// A supplied Plan is consumed without selection; Expected comes independently
// from the current coordinator. App optionally selects one already planned job.
type RunOptions struct {
	Root, ModuleCache, Reports, App     string
	All, OptIn                          bool
	Plan                                *Plan
	Expected                            Invocation
	Timeout, AppTimeout, CleanupTimeout time.Duration
}
type RunResult struct {
	Plan    Plan
	Results []AppResult
	Reports string
}

func RunCatalogue(ctx context.Context, opt RunOptions) (run RunResult, retErr error) {
	if !opt.OptIn || os.Getenv("IDAPPS_CATALOGUE_E2E") != "1" {
		return run, fmt.Errorf("execution requires explicit opt-in and IDAPPS_CATALOGUE_E2E=1")
	}
	if opt.Timeout <= 0 || opt.AppTimeout <= 0 || opt.CleanupTimeout <= 0 {
		return run, fmt.Errorf("positive execution and cleanup budgets required")
	}
	if opt.App != "" && opt.All {
		return run, fmt.Errorf("app and all are mutually exclusive")
	}
	if opt.App != "" && !appOK(opt.App) {
		return run, fmt.Errorf("invalid app")
	}
	if opt.App == "" && !opt.All {
		return run, fmt.Errorf("choose app or all selected apps")
	}
	ctx, cancel := context.WithTimeout(ctx, opt.Timeout)
	defer cancel()
	cache, err := filepath.Abs(opt.ModuleCache)
	if err != nil || opt.ModuleCache == "" {
		return run, fmt.Errorf("existing external module cache required")
	}
	opt.ModuleCache = cache
	if opt.Plan != nil {
		if err := VerifyPlan(*opt.Plan); err != nil {
			return run, err
		}
		if err := opt.Expected.validate(); err != nil {
			return run, err
		}
		if opt.Plan.Invocation != opt.Expected {
			return run, fmt.Errorf("plan does not match the current invocation")
		}
		if err := verifyPrerequisites(*opt.Plan); err != nil {
			return run, err
		}
		if opt.App != "" && !selectedApp(*opt.Plan, opt.App) {
			return run, fmt.Errorf("app not selected in plan")
		}
	}
	// Validate the output parent before capture. Never create output inside inputs.
	reports, err := externalReportPath(opt.Root, opt.Reports)
	if err != nil {
		return run, err
	}
	// An existing valid plan can bind honest app-keyed preparation failures,
	// without claiming build, generation, Docker or cleanup evidence.
	if opt.Plan != nil {
		run.Plan = *opt.Plan
		defer func() {
			if retErr == nil || run.Reports != "" {
				return
			}
			if err := os.Mkdir(reports, 0700); err != nil {
				retErr = errors.Join(retErr, fmt.Errorf("preparation reports: %w", err))
				return
			}
			run.Reports = reports
			run.Results = []AppResult{}
			if err := writeFreshPlan(reports+".plan.json", run.Plan); err != nil {
				retErr = errors.Join(retErr, err)
			}
			for _, app := range run.Plan.SelectedApps {
				if opt.App != "" && app != opt.App {
					continue
				}
				r := newAppResult(run.Plan, app)
				r.Job = failedOutcome(DiagnosticBuild, retErr.Error())
				r.Cleanup = Outcome{Status: StatusNotRun, Diagnostics: []Diagnostic{{Kind: DiagnosticCleanup, Message: "preparation failed before a session started"}}}
				run.Results = append(run.Results, r)
				if err := publishResult(reports, run.Plan, r); err != nil {
					retErr = errors.Join(retErr, fmt.Errorf("%s preparation report: %w", app, err))
				}
			}
		}()
	}
	var c *Checkout
	var coverage []Coverage
	if opt.Plan == nil {
		nonce, err := randomID()
		if err != nil {
			return run, err
		}
		mode := "manual-all"
		if opt.App != "" {
			mode = "manual-app"
		}
		p, capture, err := preparePlan(ctx, opt.Root, opt.ModuleCache, opt.Timeout, Invocation{Kind: InvocationLocal, Nonce: nonce}, SelectionRequest{Mode: mode, App: opt.App}, func(ctx context.Context, root string, d time.Duration, cache string) ([]Coverage, error) {
			var err error
			coverage, err = checkCatalogueCoverage(ctx, root, d, cache)
			return coverage, err
		})
		if err != nil {
			return run, err
		}
		run.Plan = p
		c = capture
	} else {
		run.Plan = *opt.Plan
		c, err = Capture(ctx, opt.Root, opt.ModuleCache)
		if c != nil {
			defer func() {
				if retErr != nil {
					_ = c.Close()
				}
			}()
		}
		if err != nil {
			return run, err
		}
		if c.Candidate != run.Plan.Candidate {
			return run, fmt.Errorf("captured candidate does not match plan")
		}
		coverage, err = checkCatalogueCoverage(ctx, c.Root, opt.Timeout, opt.ModuleCache)
		if err != nil {
			return run, err
		}
	}
	defer c.Close()
	for _, app := range run.Plan.SelectedApps {
		found := false
		for _, cov := range coverage {
			if cov.App == app {
				found = true
			}
		}
		if !found {
			return run, fmt.Errorf("selected app %q absent from complete inventory", app)
		}
	}
	// One fresh directory per invocation. Existing directories cannot contribute
	// old results, even if they happen to have the same invocation identifier.
	if err := os.Mkdir(reports, 0700); err != nil {
		return run, fmt.Errorf("fresh reports directory: %w", err)
	}
	run.Reports = reports
	run.Results = []AppResult{}
	if err := writeFreshPlan(reports+".plan.json", run.Plan); err != nil {
		return run, err
	}
	var failures []error
	for _, app := range run.Plan.SelectedApps {
		if opt.App != "" && opt.App != app {
			continue
		}
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		var cov Coverage
		for _, v := range coverage {
			if v.App == app {
				cov = v
			}
		}
		cov.Package = filepath.Join(c.Root, filepath.FromSlash(cov.Package))
		result := executeApp(ctx, c, run.Plan, app, cov, opt)
		if err := ctx.Err(); err != nil {
			result.Job.Status = StatusFailed
			result.Job.Diagnostics = append(result.Job.Diagnostics, Diagnostic{Kind: DiagnosticCancellation, Message: err.Error()})
		}
		run.Results = append(run.Results, result)
		if err := publishResult(reports, run.Plan, result); err != nil {
			failures = append(failures, fmt.Errorf("%s report: %w", app, err))
		}
		if result.Job.Status != StatusPassed || result.Cleanup.Status != StatusPassed {
			messages := []string{}
			for _, d := range append(append([]Diagnostic{}, result.Job.Diagnostics...), result.Cleanup.Diagnostics...) {
				messages = append(messages, d.Message)
			}
			failures = append(failures, fmt.Errorf("%s: job %s, cleanup %s: %s", app, result.Job.Status, result.Cleanup.Status, strings.Join(messages, "; ")))
		}
	}
	if opt.All && len(failures) == 0 {
		execution := passedOutcome()
		if len(run.Plan.SelectedApps) == 0 {
			execution = Outcome{Status: StatusNotRun, Diagnostics: []Diagnostic{{Kind: DiagnosticSelection, Message: "explicit empty selection"}}}
		}
		if err := VerifyResults(run.Plan, run.Plan.Invocation, passedOutcome(), execution, run.Results); err != nil {
			failures = append(failures, err)
		}
	}
	if err := ctx.Err(); err != nil {
		failures = append(failures, err)
	}
	return run, errors.Join(failures...)
}

func writeFreshPlan(path string, plan Plan) error {
	data, err := EncodePlan(plan)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	return errors.Join(writeErr, f.Close())
}

func selectedApp(p Plan, app string) bool {
	i := sort.SearchStrings(p.SelectedApps, app)
	return i < len(p.SelectedApps) && p.SelectedApps[i] == app
}
func verifyPrerequisites(p Plan) error {
	for _, o := range []Outcome{p.Prerequisites.Discovery, p.Prerequisites.Inventory, p.Prerequisites.Validation, p.Prerequisites.Compilation, p.Prerequisites.Build} {
		if o.Status != StatusPassed {
			return fmt.Errorf("plan has nonpassed prerequisites")
		}
	}
	return nil
}
func externalReportPath(root, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("fresh external reports path required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	path = filepath.Join(parent, filepath.Base(path))
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return "", fmt.Errorf("reports must be outside checkout")
	}
	if _, err := os.Lstat(path + ".plan.json"); !os.IsNotExist(err) {
		return "", fmt.Errorf("plan output already exists or is inaccessible")
	}
	return path, nil
}
func (c *Checkout) verifyInputs(ctx context.Context) error {
	hash, err := inventoryContext(ctx, c.Root, "")
	if err != nil {
		return err
	}
	if hash != c.Candidate.ContentSHA256 {
		return fmt.Errorf("retained candidate changed")
	}
	h := sha256.New()
	if _, err := streamFileContext(ctx, c.Binary, h); err != nil {
		return err
	}
	if c.Build == nil || hex.EncodeToString(h.Sum(nil)) != c.Build.BinarySHA256 {
		return fmt.Errorf("retained binary changed")
	}
	return nil
}
func controlledGoEnv(c *Checkout, cache string) []string {
	return []string{"PATH=" + filepath.Join(runtime.GOROOT(), "bin"), "HOME=" + c.temporary, "TMPDIR=" + c.temporary, "GOENV=off", "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0", "GOCACHE=" + filepath.Join(c.temporary, "gocache"), "GOMODCACHE=" + cache}
}
func executeApp(ctx context.Context, c *Checkout, p Plan, app string, cov Coverage, opt RunOptions) (result AppResult) {
	callerContext := ctx
	result = newAppResult(p, app)
	result.Provenance = &Provenance{Build: c.Build}
	ctx, cancel := context.WithTimeout(ctx, opt.AppTimeout)
	defer cancel()
	fail := func(err error) {
		if err != nil {
			result.Job.Status = StatusFailed
			result.Job.Diagnostics = append(result.Job.Diagnostics, Diagnostic{Kind: DiagnosticExecution, Message: err.Error()})
		}
	}
	if err := c.verifyInputs(ctx); err != nil {
		fail(err)
		return
	}
	state, err := NewIsolation()
	if err != nil {
		fail(err)
		return
	}
	defer state.Close()
	session, err := NewSession(ctx, state)
	if err != nil {
		fail(err)
		return
	}
	var broker *executionBroker
	defer func() {
		cancel()
		var secrets []string
		if broker != nil {
			broker.close()
			secrets = broker.knownSecrets()
			defer os.RemoveAll(broker.dir)
		}
		cleanup, err := session.Cleanup(CleanupOptions{FenceTimeout: opt.CleanupTimeout, DiagnosticTimeout: opt.CleanupTimeout, RemovalTimeout: opt.CleanupTimeout, Redact: secrets})
		result.Cleanup = passedOutcome()
		result.Diagnostics = append(result.Diagnostics, cleanup.Diagnostics...)
		if err != nil {
			result.Cleanup = failedOutcome(DiagnosticCleanup, err.Error())
		}
		if err := callerContext.Err(); err != nil {
			result.Job.Status = StatusFailed
			result.Job.Diagnostics = append(result.Job.Diagnostics, Diagnostic{Kind: DiagnosticCancellation, Message: err.Error()})
		}
		sanitizeResult(&result, secrets)
	}()
	generation, err := c.Activate(ctx, state.Paths, "999999.0.0")
	if err != nil {
		fail(err)
		return
	}
	result.Provenance.Generation = generation
	result.Platform, err = sessionPlatform(ctx, session)
	if err != nil {
		fail(err)
		return
	}
	broker, err = startExecutionBroker(ctx, c, session, p, app, &result, opt.AppTimeout)
	if err != nil {
		fail(err)
		return
	}
	data, err := json.Marshal(broker.manifest)
	if err != nil {
		fail(err)
		return
	}
	manifest := filepath.Join(broker.dir, "manifest.json")
	if err = os.WriteFile(manifest, data, 0600); err != nil {
		fail(err)
		return
	}
	args := []string{"test", "-mod=readonly", "-count=1", "./e2e/catalogue/" + app, "-args", "-test.run=^TestCatalogueE2E$", "-ginkgo.label-filter=app:" + app, "-ginkgo.fail-on-empty", "-ginkgo.json-report=" + broker.manifest.Report}
	cmd := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
	cmd.Dir = c.Root
	cmd.Env = append(controlledGoEnv(c, opt.ModuleCache), "IDAPPS_CATALOGUE_E2E=1", "IDAPPS_CATALOGUE_MANIFEST="+manifest)
	configureProcessGroup(cmd)
	cmd.WaitDelay = time.Second
	var stdout, stderr cappedOutput
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	broker.close()
	if !broker.handshake {
		fail(fmt.Errorf("managed child did not complete its handshake"))
	}
	if err := reconcileExecution(&result, cov, broker.manifest.Report, broker.attempts); err != nil {
		fail(err)
	}
	if runErr != nil {
		fail(fmt.Errorf("child execution: %w", runErr))
	}
	if ctx.Err() != nil {
		fail(ctx.Err())
	}
	if stdout.truncated || stderr.truncated {
		fail(fmt.Errorf("child diagnostics truncated"))
	}
	if err := c.verifyInputs(ctx); err != nil {
		fail(err)
	}
	if result.Job.Status == StatusPassed {
		if err := verifySuccessfulAppAfterCleanup(result); err != nil {
			fail(err)
		}
	}
	if runErr != nil {
		details := fixtureRedactor(broker.knownSecrets())(stdout.redacted(broker.knownSecrets()) + stderr.redacted(broker.knownSecrets()))
		result.Diagnostics = append(result.Diagnostics, Diagnostic{Kind: DiagnosticExecution, Message: "child output", Details: &details})
	}
	return
}
func verifySuccessfulAppAfterCleanup(r AppResult) error {
	r.Cleanup = passedOutcome()
	return verifySuccessfulApp(r)
}
func sessionPlatform(ctx context.Context, s *Session) (Platform, error) {
	resp, err := s.request(ctx, http.MethodGet, "/version")
	if err != nil {
		return Platform{}, err
	}
	defer resp.Body.Close()
	var v struct{ Version string }
	if resp.StatusCode != 200 {
		return Platform{}, fmt.Errorf("Docker version HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&v); err != nil {
		return Platform{}, err
	}
	if v.Version == "" {
		return Platform{}, fmt.Errorf("missing Docker version")
	}
	return Platform{OS: runtime.GOOS, Arch: runtime.GOARCH, DockerVersion: v.Version}, nil
}
