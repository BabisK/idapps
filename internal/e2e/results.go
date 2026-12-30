package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/onsi/ginkgo/v2/types"
)

type attemptEvent struct {
	Sequence int
	Report   types.SpecReport
}

func passedOutcome() Outcome { return Outcome{Status: StatusPassed, Diagnostics: []Diagnostic{}} }
func failedOutcome(kind, message string) Outcome {
	return Outcome{Status: StatusFailed, Diagnostics: []Diagnostic{{Kind: kind, Message: message}}}
}
func newAppResult(p Plan, app string) AppResult {
	return AppResult{Version: Version, PlanID: p.PlanID, Invocation: p.Invocation, Candidate: p.Candidate, App: app,
		Job: passedOutcome(), Cleanup: failedOutcome(DiagnosticCleanup, "cleanup not completed"), Scenarios: []Scenario{}, Diagnostics: []Diagnostic{}, Processes: []Process{}, Fixtures: []Fixture{}, AppImages: []Image{}}
}

func specName(r types.SpecReport) string {
	return strings.Join(append(append([]string{}, r.ContainerHierarchyTexts...), r.LeafNodeText), " ")
}
func scenarioFromReport(app string, r types.SpecReport) Scenario {
	s := Scenario{Name: specName(r), App: app, Status: StatusPassed, Diagnostics: []Diagnostic{}}
	if r.State != types.SpecStatePassed || len(r.AdditionalFailures) > 0 {
		s.Status = StatusFailed
		if r.State == types.SpecStateSkipped {
			s.Status = StatusSkipped
		}
		if r.State == types.SpecStatePending {
			s.Status = StatusPending
		}
		s.Diagnostics = append(s.Diagnostics, Diagnostic{Kind: DiagnosticAssertion, Message: fmt.Sprintf("%s: %s", r.State, r.Failure.Message)})
		for _, f := range r.AdditionalFailures {
			s.Diagnostics = append(s.Diagnostics, Diagnostic{Kind: DiagnosticAssertion, Message: f.Failure.Message})
		}
	}
	return s
}

// reconcileExecution rejects hidden runtime coverage and every known attempt,
// independently of the child exit status and the existence of its final report.
func reconcileExecution(result *AppResult, coverage Coverage, path string, events []attemptEvent) error {
	for _, event := range events {
		result.Scenarios = append(result.Scenarios, scenarioFromReport(result.App, event.Report))
	}
	data, err := ReadEvidenceFile(context.Background(), path)
	if err != nil {
		return fmt.Errorf("final report: %w", err)
	}
	d := json.NewDecoder(strings.NewReader(string(data)))
	if err := checkValue(d); err != nil {
		return err
	}
	var reports []types.Report
	if err := json.Unmarshal(data, &reports); err != nil || len(reports) != 1 {
		return fmt.Errorf("invalid final suite report")
	}
	r := reports[0]
	// Retain final failure information even when setup prevented attempt hooks.
	for _, s := range r.SpecReports {
		if s.State == types.SpecStatePassed && len(s.AdditionalFailures) == 0 {
			continue
		}
		if s.LeafNodeType == types.NodeTypeIt {
			result.Scenarios = append(result.Scenarios, scenarioFromReport(result.App, s))
		} else {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Kind: DiagnosticAssertion, Message: fmt.Sprintf("suite hook %s: %s %s", s.LeafNodeType, s.State, s.Failure.Message)})
		}
	}
	cfg := r.SuiteConfig
	if !r.SuiteSucceeded || r.SuiteHasProgrammaticFocus || cfg.DryRun || cfg.LabelFilter != "app:"+result.App || !cfg.FailOnEmpty || len(cfg.FocusStrings) > 0 || len(cfg.SkipStrings) > 0 || len(cfg.FocusFiles) > 0 || len(cfg.SkipFiles) > 0 || cfg.SemVerFilter != "" || cfg.ParallelTotal != 1 || cfg.FlakeAttempts != 0 || cfg.MustPassRepeatedly != 0 {
		return fmt.Errorf("failed or filtered runtime suite")
	}
	marker := false
	for _, l := range r.SuiteLabels {
		if l == "idapps:catalogue-bootstrap" {
			marker = true
		}
	}
	if !marker || filepath.ToSlash(filepath.Clean(r.SuitePath)) != filepath.ToSlash(filepath.Clean(coverage.Package)) {
		return fmt.Errorf("runtime suite identity mismatch")
	}
	names := []string{}
	attemptNames := map[string]int{}
	for _, e := range events {
		attemptNames[specIdentity(e.Report)]++
	}
	for _, s := range r.SpecReports {
		if s.State != types.SpecStatePassed || len(s.AdditionalFailures) > 0 {
			return fmt.Errorf("runtime scenario or hook %q: %s", specName(s), s.State)
		}
		if s.LeafNodeType != types.NodeTypeIt {
			continue
		}
		names = append(names, specName(s))
		labels := map[string]bool{}
		for _, label := range s.Labels() {
			if strings.HasPrefix(label, "app:") {
				labels[label] = true
			}
		}
		if len(labels) != 1 || !labels["app:"+result.App] || s.NumAttempts != 1 || attemptNames[specIdentity(s)] != 1 {
			return fmt.Errorf("runtime labels or attempt evidence mismatch for %q", specName(s))
		}
	}
	if len(coverage.specs) > 0 {
		want, got := []string{}, []string{}
		for _, s := range coverage.specs {
			want = append(want, specIdentity(s))
		}
		for _, s := range r.SpecReports {
			if s.LeafNodeType == types.NodeTypeIt {
				got = append(got, specIdentity(s))
			}
		}
		sort.Strings(want)
		sort.Strings(got)
		if !reflect.DeepEqual(want, got) {
			return fmt.Errorf("runtime scenario locations or labels differ from discovery")
		}
	}
	sort.Strings(names)
	expected := append([]string(nil), coverage.Scenarios...)
	sort.Strings(expected)
	if len(names) == 0 || !reflect.DeepEqual(names, expected) || len(events) != len(names) {
		return fmt.Errorf("runtime coverage does not match discovery")
	}
	for _, s := range result.Scenarios {
		if s.Status != StatusPassed {
			return fmt.Errorf("recorded attempt failed: %s", s.Name)
		}
	}
	return nil
}

func specIdentity(s types.SpecReport) string {
	data, _ := json.Marshal(struct {
		Name       string
		Containers []types.CodeLocation
		Leaf       types.CodeLocation
		Labels     []string
	}{specName(s), s.ContainerHierarchyLocations, s.LeafNodeLocation, s.Labels()})
	return string(data)
}

func sanitizeResult(r *AppResult, secrets []string) {
	clean := fixtureRedactor(secrets)
	// Redact free text only; identity and provenance remain verifiable.
	redactDiagnostics := func(ds []Diagnostic) {
		for i := range ds {
			ds[i].Message = clean(ds[i].Message)
			if ds[i].Details != nil {
				v := clean(*ds[i].Details)
				ds[i].Details = &v
			}
		}
	}
	redactDiagnostics(r.Job.Diagnostics)
	redactDiagnostics(r.Cleanup.Diagnostics)
	redactDiagnostics(r.Diagnostics)
	for i := range r.Scenarios {
		r.Scenarios[i].Name = clean(r.Scenarios[i].Name)
		redactDiagnostics(r.Scenarios[i].Diagnostics)
	}
	for i := range r.Processes {
		p := &r.Processes[i]
		for j := 1; j < len(p.Argv); j++ {
			p.Argv[j] = clean(p.Argv[j])
		}
		p.Stdout = clean(p.Stdout)
		p.Stderr = clean(p.Stderr)
	}
	for i := range r.Fixtures {
		r.Fixtures[i].Name = clean(r.Fixtures[i].Name)
		r.Fixtures[i].Logs = clean(r.Fixtures[i].Logs)
	}
}

func publishResult(dir string, p Plan, r AppResult) error {
	if err := BindResult(p, r); err != nil {
		return err
	}
	data, err := EncodeResult(r)
	if err != nil {
		return err
	}
	if len(data) > 16<<20 {
		return fmt.Errorf("result exceeds limit")
	}
	f, err := os.CreateTemp(dir, ".publish-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	// Link publishes atomically without replacing an earlier result or symlink.
	return os.Link(name, filepath.Join(dir, r.App+".json"))
}
