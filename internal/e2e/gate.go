package e2e

import (
	"fmt"
	"reflect"
)

// VerifyResults checks that the current invocation produced a complete passing
// result set. The caller supplies the planner and execution outcomes separately
// from the reports so an uploaded report cannot mask a failed job.
func VerifyResults(plan Plan, expected Invocation, planner, execution Outcome, results []AppResult) error {
	if err := VerifyPlan(plan); err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	if err := expected.validate(); err != nil {
		return fmt.Errorf("expected invocation: %w", err)
	}
	if plan.Invocation != expected {
		return fmt.Errorf("plan does not match the current invocation")
	}
	if err := checkExternalOutcome("planner", planner, StatusPassed); err != nil {
		return err
	}
	for _, stage := range []struct {
		name    string
		outcome Outcome
	}{
		{"discovery", plan.Prerequisites.Discovery},
		{"inventory", plan.Prerequisites.Inventory},
		{"validation", plan.Prerequisites.Validation},
		{"compilation", plan.Prerequisites.Compilation},
		{"build", plan.Prerequisites.Build},
	} {
		if stage.outcome.Status != StatusPassed {
			return fmt.Errorf("plan prerequisite %s: %s", stage.name, stage.outcome.Status)
		}
	}
	expectedExecution := StatusPassed
	if plan.Selection.Kind == SelectionEmpty {
		expectedExecution = StatusNotRun
	}
	if err := checkExternalOutcome("execution", execution, expectedExecution); err != nil {
		return err
	}

	seen := make(map[string]bool, len(plan.SelectedApps))
	for index, result := range results {
		if err := BindResult(plan, result); err != nil {
			return fmt.Errorf("report %d for %q: %w", index+1, result.App, err)
		}
		if seen[result.App] {
			return fmt.Errorf("duplicate report for %q", result.App)
		}
		seen[result.App] = true
		if err := verifySuccessfulApp(result); err != nil {
			return fmt.Errorf("app %q: %w", result.App, err)
		}
	}
	for _, app := range plan.SelectedApps {
		if !seen[app] {
			return fmt.Errorf("missing report for %q", app)
		}
	}
	return nil
}

func checkExternalOutcome(stage string, outcome Outcome, expected string) error {
	if err := validStrings(reflect.ValueOf(outcome), stage); err != nil {
		return err
	}
	if err := outcome.validate(); err != nil {
		return fmt.Errorf("%s: %w", stage, err)
	}
	if outcome.Status != expected {
		return fmt.Errorf("%s: expected %s, got %s", stage, expected, outcome.Status)
	}
	return nil
}

func verifySuccessfulApp(result AppResult) error {
	if result.Job.Status != StatusPassed {
		return fmt.Errorf("job: %s", result.Job.Status)
	}
	if result.Cleanup.Status != StatusPassed {
		return fmt.Errorf("cleanup: %s", result.Cleanup.Status)
	}
	if len(result.Scenarios) == 0 {
		return fmt.Errorf("no required scenarios ran")
	}
	for _, scenario := range result.Scenarios {
		if scenario.Status != StatusPassed {
			return fmt.Errorf("scenario %q: %s", scenario.Name, scenario.Status)
		}
	}
	if result.Provenance == nil || result.Provenance.Build == nil || result.Provenance.Generation == nil {
		return fmt.Errorf("missing build or catalogue generation provenance")
	}
	if result.Provenance.Generation.Commit != result.Candidate.Revision {
		return fmt.Errorf("catalogue generation does not match the candidate revision")
	}
	if !nonempty(result.Platform.OS) || !nonempty(result.Platform.Arch) || !nonempty(result.Platform.DockerVersion) {
		return fmt.Errorf("missing platform evidence")
	}
	if len(result.Processes) == 0 || len(result.AppImages) == 0 {
		return fmt.Errorf("missing launcher invocation or app image evidence")
	}
	for _, process := range result.Processes {
		if len(process.Argv) == 0 || process.ExitCode == nil {
			return fmt.Errorf("incomplete launcher invocation evidence")
		}
		app, _ := serviceInvocation("idapps", process.Argv[1:])
		if process.Argv[0] != "idapps" || app != result.App {
			return fmt.Errorf("launcher invocation does not match the selected app")
		}
	}
	for _, image := range result.AppImages {
		if image.Resolved != nil {
			return nil
		}
	}
	return fmt.Errorf("missing resolved app image evidence")
}
