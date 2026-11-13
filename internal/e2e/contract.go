// Package e2e defines offline evidence contracts for catalogue tests.
package e2e

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const Version = 1
const (
	InvocationCI           = "ci"
	InvocationLocal        = "local"
	StatusPassed           = "passed"
	StatusFailed           = "failed"
	StatusCancelled        = "cancelled"
	StatusSkipped          = "skipped"
	StatusNotRun           = "not_run"
	StatusPending          = "pending"
	StatusFocused          = "focused"
	SelectionAffected      = "affected"
	SelectionAll           = "all"
	SelectionFallbackAll   = "fallback_all"
	SelectionManualApp     = "manual_app"
	SelectionManualAll     = "manual_all"
	SelectionEmpty         = "empty"
	DiagnosticSelection    = "selection"
	DiagnosticInventory    = "inventory"
	DiagnosticValidation   = "validation"
	DiagnosticCompilation  = "compilation"
	DiagnosticBuild        = "build"
	DiagnosticPull         = "pull"
	DiagnosticFixtureBuild = "fixture_build"
	DiagnosticReadiness    = "readiness"
	DiagnosticAssertion    = "assertion"
	DiagnosticCleanup      = "cleanup"
	DiagnosticExecution    = "execution"
	DiagnosticCancellation = "cancellation"
	DiagnosticOther        = "other"
)

type Invocation struct {
	Kind    string `json:"kind"`
	RunID   string `json:"run_id,omitempty"`
	Attempt int    `json:"attempt,omitempty"`
	Nonce   string `json:"nonce,omitempty"`
}
type Candidate struct {
	Revision      string `json:"revision"`
	ContentSHA256 string `json:"content_sha256"`
}
type Diagnostic struct {
	Kind    string  `json:"kind"`
	Message string  `json:"message"`
	Details *string `json:"details,omitempty"`
}
type Outcome struct {
	Status      string       `json:"status"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}
type Selection struct {
	Kind         string  `json:"kind"`
	Reason       string  `json:"reason"`
	BaseRevision *string `json:"base_revision,omitempty"`
	HeadRevision *string `json:"head_revision,omitempty"`
	RequestedApp *string `json:"requested_app,omitempty"`
}
type Prerequisites struct {
	Discovery   Outcome `json:"discovery"`
	Inventory   Outcome `json:"inventory"`
	Validation  Outcome `json:"validation"`
	Compilation Outcome `json:"compilation"`
	Build       Outcome `json:"build"`
}
type Plan struct {
	Version       int           `json:"version"`
	Invocation    Invocation    `json:"invocation"`
	Candidate     Candidate     `json:"candidate"`
	Selection     Selection     `json:"selection"`
	SelectedApps  []string      `json:"selected_apps"`
	Prerequisites Prerequisites `json:"prerequisites"`
	PlanID        string        `json:"plan_id,omitempty"`
}
type Scenario struct {
	Name        string       `json:"name"`
	App         string       `json:"app"`
	Status      string       `json:"status"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}
type Process struct {
	Argv     []string `json:"argv"`
	Stdout   string   `json:"stdout"`
	Stderr   string   `json:"stderr"`
	ExitCode *int     `json:"exit_code,omitempty"`
}
type Image struct {
	Declared string  `json:"declared"`
	Resolved *string `json:"resolved,omitempty"`
}
type Fixture struct {
	Name   string  `json:"name"`
	Logs   string  `json:"logs"`
	Images []Image `json:"images"`
}
type Platform struct {
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	DockerVersion string `json:"docker_version"`
}
type BuildProvenance struct {
	BinarySHA256 string `json:"binary_sha256"`
}
type GenerationProvenance struct {
	Commit        string `json:"commit"`
	ArchiveSHA256 string `json:"archive_sha256"`
}
type Provenance struct {
	Build      *BuildProvenance      `json:"build,omitempty"`
	Generation *GenerationProvenance `json:"generation,omitempty"`
}
type AppResult struct {
	Version     int          `json:"version"`
	PlanID      string       `json:"plan_id"`
	Invocation  Invocation   `json:"invocation"`
	Candidate   Candidate    `json:"candidate"`
	App         string       `json:"app"`
	Job         Outcome      `json:"job"`
	Scenarios   []Scenario   `json:"scenarios"`
	Cleanup     Outcome      `json:"cleanup"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Processes   []Process    `json:"processes"`
	Fixtures    []Fixture    `json:"fixtures"`
	AppImages   []Image      `json:"app_images"`
	Platform    Platform     `json:"platform"`
	Provenance  *Provenance  `json:"provenance,omitempty"`
}

var appPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,62}$`)
var hex32 = regexp.MustCompile(`^[0-9a-f]{32}$`)
var hex40 = regexp.MustCompile(`^[0-9a-f]{40}$`)
var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)
var planID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var reserved = map[string]bool{"idapps": true, "update": true, "run": true, "list": true, "version": true, "help": true, "con": true, "prn": true, "aux": true, "nul": true, "com1": true, "com2": true, "com3": true, "com4": true, "com5": true, "com6": true, "com7": true, "com8": true, "com9": true, "lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true}

func nonempty(s string) bool { return strings.TrimSpace(s) != "" }
func appOK(s string) bool    { return appPattern.MatchString(s) && !reserved[s] }
func oneOf(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}
func (i Invocation) validate() error {
	switch i.Kind {
	case InvocationCI:
		if !nonempty(i.RunID) || i.Attempt <= 0 || i.Nonce != "" {
			return fmt.Errorf("invalid CI invocation")
		}
	case InvocationLocal:
		if i.RunID != "" || i.Attempt != 0 || !hex32.MatchString(i.Nonce) {
			return fmt.Errorf("invalid local invocation")
		}
	default:
		return fmt.Errorf("invalid invocation kind %q", i.Kind)
	}
	return nil
}
func (c Candidate) validate() error {
	if !nonempty(c.Revision) || !hex64.MatchString(c.ContentSHA256) {
		return fmt.Errorf("invalid candidate")
	}
	return nil
}
func diagnostics(ds []Diagnostic) error {
	if ds == nil {
		return fmt.Errorf("diagnostics must be an array")
	}
	for index, d := range ds {
		if !oneOf(d.Kind, DiagnosticSelection, DiagnosticInventory, DiagnosticValidation, DiagnosticCompilation, DiagnosticBuild, DiagnosticPull, DiagnosticFixtureBuild, DiagnosticReadiness, DiagnosticAssertion, DiagnosticCleanup, DiagnosticExecution, DiagnosticCancellation, DiagnosticOther) {
			return fmt.Errorf("diagnostics[%d].kind is invalid", index)
		}
		if !nonempty(d.Message) {
			return fmt.Errorf("diagnostics[%d].message is empty", index)
		}
	}
	return nil
}
func (o Outcome) validate() error {
	if !oneOf(o.Status, StatusPassed, StatusFailed, StatusCancelled, StatusSkipped, StatusNotRun) {
		return fmt.Errorf("invalid outcome status %q", o.Status)
	}
	if err := diagnostics(o.Diagnostics); err != nil {
		return err
	}
	if o.Status != StatusPassed && len(o.Diagnostics) == 0 {
		return fmt.Errorf("non-passed outcome requires diagnostics")
	}
	return nil
}

// validStrings checks every piece of evidence before encoding/json can replace malformed bytes.
func validStrings(v reflect.Value, path string) error {
	switch v.Kind() {
	case reflect.String:
		if !utf8.ValidString(v.String()) {
			return fmt.Errorf("%s contains invalid UTF-8", path)
		}
	case reflect.Pointer:
		if !v.IsNil() {
			return validStrings(v.Elem(), path)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if err := validStrings(v.Field(i), path+"."+v.Type().Field(i).Name); err != nil {
				return err
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if err := validStrings(v.Index(i), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}
func (p Plan) Validate() error {
	if err := validStrings(reflect.ValueOf(p), "plan"); err != nil {
		return err
	}
	if p.Version != Version {
		return fmt.Errorf("unsupported plan version %d", p.Version)
	}
	if err := p.Invocation.validate(); err != nil {
		return err
	}
	if err := p.Candidate.validate(); err != nil {
		return err
	}
	if p.PlanID != "" && !planID.MatchString(p.PlanID) {
		return fmt.Errorf("invalid plan ID")
	}
	s := p.Selection
	if !oneOf(s.Kind, SelectionAffected, SelectionAll, SelectionFallbackAll, SelectionManualApp, SelectionManualAll, SelectionEmpty) || !nonempty(s.Reason) {
		return fmt.Errorf("invalid selection")
	}
	for _, v := range []*string{s.BaseRevision, s.HeadRevision, s.RequestedApp} {
		if v != nil && !nonempty(*v) {
			return fmt.Errorf("empty optional selection field")
		}
	}
	if p.SelectedApps == nil {
		return fmt.Errorf("selected_apps must be an array")
	}
	for i, a := range p.SelectedApps {
		if !appOK(a) || (i > 0 && p.SelectedApps[i-1] >= a) {
			return fmt.Errorf("selected_apps must contain sorted unique valid names")
		}
	}
	if s.Kind == SelectionManualApp {
		if s.RequestedApp == nil || len(p.SelectedApps) != 1 || p.SelectedApps[0] != *s.RequestedApp {
			return fmt.Errorf("manual app selection mismatch")
		}
	} else if s.RequestedApp != nil {
		return fmt.Errorf("requested_app only allowed for manual_app")
	}
	if s.Kind == SelectionEmpty {
		if len(p.SelectedApps) != 0 || p.Prerequisites.Inventory.Status != StatusPassed || p.Prerequisites.Validation.Status != StatusPassed {
			return fmt.Errorf("empty selection requires successful inventory and validation")
		}
	} else if len(p.SelectedApps) == 0 {
		return fmt.Errorf("selection must contain apps")
	}
	for _, item := range []struct {
		name    string
		outcome Outcome
	}{{"discovery", p.Prerequisites.Discovery}, {"inventory", p.Prerequisites.Inventory}, {"validation", p.Prerequisites.Validation}, {"compilation", p.Prerequisites.Compilation}, {"build", p.Prerequisites.Build}} {
		if err := item.outcome.validate(); err != nil {
			return fmt.Errorf("prerequisites.%s: %w", item.name, err)
		}
	}
	return nil
}
func images(is []Image) error {
	if is == nil {
		return fmt.Errorf("images must be an array")
	}
	for index, i := range is {
		if !nonempty(i.Declared) {
			return fmt.Errorf("images[%d].declared is empty", index)
		}
		if i.Resolved != nil && !nonempty(*i.Resolved) {
			return fmt.Errorf("images[%d].resolved is empty", index)
		}
	}
	return nil
}
func (r AppResult) Validate() error {
	if err := validStrings(reflect.ValueOf(r), "result"); err != nil {
		return err
	}
	if r.Version != Version {
		return fmt.Errorf("unsupported result version %d", r.Version)
	}
	if !planID.MatchString(r.PlanID) {
		return fmt.Errorf("invalid plan ID")
	}
	if err := r.Invocation.validate(); err != nil {
		return err
	}
	if err := r.Candidate.validate(); err != nil {
		return err
	}
	if !appOK(r.App) {
		return fmt.Errorf("invalid app")
	}
	if err := r.Job.validate(); err != nil {
		return fmt.Errorf("job: %w", err)
	}
	if err := r.Cleanup.validate(); err != nil {
		return fmt.Errorf("cleanup: %w", err)
	}
	if err := diagnostics(r.Diagnostics); err != nil {
		return err
	}
	if r.Scenarios == nil || r.Processes == nil || r.Fixtures == nil {
		return fmt.Errorf("result arrays must not be null")
	}
	for index, s := range r.Scenarios {
		if !nonempty(s.Name) || s.App != r.App || !oneOf(s.Status, StatusPassed, StatusFailed, StatusCancelled, StatusSkipped, StatusPending, StatusFocused) {
			return fmt.Errorf("invalid scenario")
		}
		if err := diagnostics(s.Diagnostics); err != nil {
			return fmt.Errorf("scenarios[%d].%w", index, err)
		}
		if s.Status != StatusPassed && len(s.Diagnostics) == 0 {
			return fmt.Errorf("non-passed scenario requires diagnostics")
		}
	}
	for _, p := range r.Processes {
		if p.Argv == nil {
			return fmt.Errorf("process argv must be an array")
		}
	}
	for index, f := range r.Fixtures {
		if !nonempty(f.Name) {
			return fmt.Errorf("invalid fixture name")
		}
		if err := images(f.Images); err != nil {
			return fmt.Errorf("fixtures[%d].%w", index, err)
		}
	}
	if err := images(r.AppImages); err != nil {
		return fmt.Errorf("app_%w", err)
	}
	if p := r.Provenance; p != nil {
		if p.Build == nil && p.Generation == nil {
			return fmt.Errorf("empty provenance")
		}
		if p.Build != nil && !hex64.MatchString(p.Build.BinarySHA256) {
			return fmt.Errorf("invalid binary hash")
		}
		if p.Generation != nil && (!hex40.MatchString(p.Generation.Commit) || !hex64.MatchString(p.Generation.ArchiveSHA256)) {
			return fmt.Errorf("invalid generation")
		}
	}
	return nil
}

// SealPlan hashes the v1 compact encoding/json representation in struct field order,
// with plan_id omitted, standard encoding/json escaping, and no trailing newline.
// The resulting ID is sha256: followed by the lowercase hexadecimal SHA-256 digest.
func SealPlan(p Plan) (Plan, error) {
	if p.PlanID != "" {
		return Plan{}, fmt.Errorf("plan already sealed")
	}
	if err := p.Validate(); err != nil {
		return Plan{}, err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return Plan{}, err
	}
	h := sha256.Sum256(b)
	p.PlanID = fmt.Sprintf("sha256:%x", h)
	return p, nil
}
func VerifyPlan(p Plan) error {
	if p.PlanID == "" {
		return fmt.Errorf("plan is not sealed")
	}
	if err := p.Validate(); err != nil {
		return err
	}
	id := p.PlanID
	p.PlanID = ""
	sealed, err := SealPlan(p)
	if err != nil {
		return err
	}
	if id != sealed.PlanID {
		return fmt.Errorf("plan ID does not match content")
	}
	return nil
}
func BindResult(p Plan, r AppResult) error {
	if err := VerifyPlan(p); err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	if err := r.Validate(); err != nil {
		return fmt.Errorf("result: %w", err)
	}
	if r.PlanID != p.PlanID || r.Invocation != p.Invocation || r.Candidate != p.Candidate {
		return fmt.Errorf("result does not match plan identity")
	}
	i := sort.SearchStrings(p.SelectedApps, r.App)
	if i == len(p.SelectedApps) || p.SelectedApps[i] != r.App {
		return fmt.Errorf("app %q not selected", r.App)
	}
	return nil
}
