package e2e

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
)

// RunCatalogueSuite is the canonical bootstrap for a catalogue app suite.
func RunCatalogueSuite(t *testing.T, description string) {
	t.Helper()
	if mode := os.Getenv("IDAPPS_CATALOGUE_DISCOVERY"); mode != "" {
		if mode != "1" {
			t.Fatal("invalid catalogue discovery mode")
		}
		config, _ := ginkgo.GinkgoConfiguration()
		if !config.DryRun || os.Getenv("IDAPPS_CATALOGUE_E2E") != "" {
			t.Fatal("catalogue discovery requires dry-run and no execution opt-in")
		}
	} else if os.Getenv("IDAPPS_CATALOGUE_E2E") != "1" {
		t.Skip("catalogue execution requires IDAPPS_CATALOGUE_E2E=1")
	} else {
		config, reporter := ginkgo.GinkgoConfiguration()
		root, app, err := cataloguePackage()
		if err != nil {
			t.Fatal(err)
		}
		if err := validateExecutionFlags(app); err != nil {
			t.Fatal(err)
		}
		manifestPath := os.Getenv("IDAPPS_CATALOGUE_MANIFEST")
		if manifestPath == "" {
			if reporter.JSONReport != "" {
				t.Fatal("standalone execution cannot choose a raw report path")
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			// The outer Go test timeout must leave the supervising process enough
			// time for all three fresh cleanup phases before Go terminates it.
			if deadline, ok := t.Deadline(); ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, deadline.Add(-35*time.Second))
				defer cancel()
			}
			cacheCmd := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "env", "GOMODCACHE")
			cacheCmd.Env = cleanCoverageEnv()
			cache, err := cacheCmd.Output()
			if err != nil {
				t.Fatal("resolve module cache:", err)
			}
			parent, err := os.MkdirTemp("", "idapps-results-")
			if err != nil {
				t.Fatal(err)
			}
			run, err := RunCatalogue(ctx, RunOptions{Root: root, ModuleCache: strings.TrimSpace(string(cache)), Reports: filepath.Join(parent, "reports"), App: app, OptIn: true, Timeout: 15 * time.Minute, AppTimeout: 5 * time.Minute, CleanupTimeout: 10 * time.Second})
			t.Log("catalogue reports:", run.Reports)
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		data, err := ReadEvidenceFile(context.Background(), manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Lstat(manifestPath)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("managed manifest must be private")
		}
		var m managedManifest
		if err := decodeBroker(strings.NewReader(string(data)), &m); err != nil {
			t.Fatal(err)
		}
		if err := VerifyPlan(m.Plan); err != nil {
			t.Fatal(err)
		}
		if m.App != app || !selectedApp(m.Plan, app) || !hex32.MatchString(m.Capability) || !filepath.IsAbs(m.Socket) || !filepath.IsAbs(m.WorkDir) || !filepath.IsAbs(m.HomeDir) || config.LabelFilter != "app:"+app || reporter.JSONReport != m.Report {
			t.Fatal("managed manifest or flags mismatch")
		}
		s := newSuiteContext(m)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		defer s.client.CloseIdleConnections()
		var reply operationReply
		if err := s.request(ctx, "/hello", m, &reply); err != nil || reply.Error != "" {
			t.Fatal("managed handshake:", err, reply.Error)
		}
		currentSuite.Store(s)
		defer currentSuite.Store(nil)
		go s.serveCallbacks(ctx)
		ginkgo.BeforeEach(func() {
			ginkgo.DeferCleanup(func() {
				s.mu.Lock()
				s.sequence++
				event := attemptEvent{Sequence: s.sequence, Report: ginkgo.CurrentSpecReport()}
				s.mu.Unlock()
				var reply operationReply
				if err := s.request(ctx, "/attempt", event, &reply); err != nil || reply.Error != "" {
					ginkgo.Fail(fmt.Sprintf("attempt transport: %v %s", err, reply.Error))
				}
			})
		})
	}
	gomega.RegisterFailHandler(ginkgo.Fail)
	ginkgo.RunSpecs(t, description, ginkgo.Label("idapps:catalogue-bootstrap"))
}

func cataloguePackage() (root, app string, err error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	if filepath.Base(filepath.Dir(dir)) != "catalogue" || filepath.Base(filepath.Dir(filepath.Dir(dir))) != "e2e" || !appOK(filepath.Base(dir)) {
		return "", "", fmt.Errorf("canonical execution requires e2e/catalogue/<app> package")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(dir))), filepath.Base(dir), nil
}
func validateExecutionFlags(app string) error {
	c, _ := ginkgo.GinkgoConfiguration()
	if c.LabelFilter != "app:"+app || !c.FailOnEmpty || c.DryRun || len(c.FocusStrings) > 0 || len(c.SkipStrings) > 0 || len(c.FocusFiles) > 0 || len(c.SkipFiles) > 0 || c.SemVerFilter != "" || c.ParallelTotal != 1 || c.FlakeAttempts != 0 || c.MustPassRepeatedly != 0 {
		return fmt.Errorf("execution requires exact app label and fail-on-empty without filters, retries or parallel modes")
	}
	// Prevent Go's own selector or benchmark mode from concealing required work.
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "-test.run=") && arg != "-test.run=^TestCatalogueE2E$" {
			return fmt.Errorf("extra Go test selector")
		}
		if strings.HasPrefix(arg, "-test.skip") || strings.HasPrefix(arg, "-test.bench") || strings.HasPrefix(arg, "-test.count=") && arg != "-test.count=1" {
			return fmt.Errorf("contradictory Go test mode")
		}
	}
	return nil
}
