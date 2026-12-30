package e2e

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Catalogue result acceptance", func() {
	var plan Plan
	var result AppResult
	var current Invocation
	var failed Outcome

	BeforeEach(func() {
		var err error
		input := samplePlan()
		input.Candidate.Revision = strings.Repeat("d", 40)
		plan, err = SealPlan(input)
		Expect(err).NotTo(HaveOccurred())
		current = plan.Invocation
		failed = Outcome{Status: StatusFailed, Diagnostics: []Diagnostic{{Kind: DiagnosticExecution, Message: "job failed"}}}
		result = sampleResult(plan)
		result.Scenarios = []Scenario{{Name: "rejects an invalid command", App: "alpha", Status: StatusPassed, Diagnostics: []Diagnostic{}}}
		exitCode := 1
		result.Processes = []Process{{Argv: []string{"idapps", "alpha"}, ExitCode: &exitCode}}
		resolved := "sha256:" + strings.Repeat("c", 64)
		result.AppImages = []Image{{Declared: "example:1", Resolved: &resolved}}
		result.Platform = Platform{OS: "linux", Arch: "amd64", DockerVersion: "29.0"}
		result.Provenance = &Provenance{
			Build:      &BuildProvenance{BinarySHA256: strings.Repeat("b", 64)},
			Generation: &GenerationProvenance{Commit: strings.Repeat("d", 40), ArchiveSHA256: strings.Repeat("e", 64)},
		}
	})

	When("an app was selected", func() {
		DescribeTable("rejects unsuccessful prerequisites independently", func(stage string) {
			p := plan
			p.PlanID = ""
			switch stage {
			case "discovery":
				p.Prerequisites.Discovery = failed
			case "inventory":
				p.Prerequisites.Inventory = failed
			case "validation":
				p.Prerequisites.Validation = failed
			case "compilation":
				p.Prerequisites.Compilation = failed
			case "build":
				p.Prerequisites.Build = failed
			}
			var err error
			p, err = SealPlan(p)
			Expect(err).NotTo(HaveOccurred())
			Expect(VerifyResults(p, current, passed(), passed(), []AppResult{result})).To(MatchError(ContainSubstring(stage)))
		}, Entry("discovery", "discovery"), Entry("inventory", "inventory"), Entry("validation", "validation"), Entry("compilation", "compilation"), Entry("build", "build"))
		DescribeTable("rejects incomplete or unsuccessful app evidence", func(mutate func(*AppResult)) {
			mutate(&result)
			Expect(VerifyResults(plan, current, passed(), passed(), []AppResult{result})).To(HaveOccurred())
		},
			Entry("job failed", func(r *AppResult) { r.Job = failed }),
			Entry("no scenarios", func(r *AppResult) { r.Scenarios = []Scenario{} }),
			Entry("required skip", func(r *AppResult) {
				r.Scenarios[0].Status = StatusSkipped
				r.Scenarios[0].Diagnostics = failed.Diagnostics
			}),
			Entry("focused", func(r *AppResult) {
				r.Scenarios[0].Status = StatusFocused
				r.Scenarios[0].Diagnostics = failed.Diagnostics
			}),
			Entry("pending", func(r *AppResult) {
				r.Scenarios[0].Status = StatusPending
				r.Scenarios[0].Diagnostics = failed.Diagnostics
			}),
			Entry("missing build", func(r *AppResult) { r.Provenance.Build = nil }),
			Entry("missing generation", func(r *AppResult) { r.Provenance.Generation = nil }),
			Entry("missing Docker version", func(r *AppResult) { r.Platform.DockerVersion = "" }),
			Entry("missing exit observation", func(r *AppResult) { r.Processes[0].ExitCode = nil }),
			Entry("wrong app invocation", func(r *AppResult) { r.Processes[0].Argv = []string{"idapps", "update"} }),
			Entry("missing resolution", func(r *AppResult) { r.AppImages[0].Resolved = nil }),
			Entry("wrong candidate", func(r *AppResult) { r.Candidate.ContentSHA256 = strings.Repeat("f", 64) }),
		)
		It("allows informational diagnostics on successful evidence", func() {
			result.Job.Diagnostics = []Diagnostic{{Kind: DiagnosticExecution, Message: "validated seed inputs"}}
			result.Diagnostics = []Diagnostic{{Kind: DiagnosticOther, Message: "expected nonzero app operation"}}
			Expect(VerifyResults(plan, current, passed(), passed(), []AppResult{result})).To(Succeed())
		})
		It("accepts a complete result containing an asserted nonzero exit", func() {
			Expect(VerifyResults(plan, current, passed(), passed(), []AppResult{result})).To(Succeed())
		})

		It("rejects a matching plan and report from a previous attempt", func() {
			current.Attempt++
			Expect(VerifyResults(plan, current, passed(), passed(), []AppResult{result})).To(MatchError(ContainSubstring("current invocation")))
		})

		It("rejects a passing report from a job cancelled after upload", func() {
			cancelled := Outcome{Status: StatusCancelled, Diagnostics: []Diagnostic{{Kind: DiagnosticCancellation, Message: "cancelled after upload"}}}
			Expect(VerifyResults(plan, current, passed(), cancelled, []AppResult{result})).To(MatchError(ContainSubstring("execution")))
		})

		It("requires exactly one report per app", func() {
			Expect(VerifyResults(plan, current, passed(), passed(), nil)).To(MatchError(ContainSubstring("missing report")))
			Expect(VerifyResults(plan, current, passed(), passed(), []AppResult{result, result})).To(MatchError(ContainSubstring("duplicate report")))
		})

		It("rejects a cleanup failure even if the scenario passed", func() {
			result.Cleanup = failed
			Expect(VerifyResults(plan, current, passed(), passed(), []AppResult{result})).To(MatchError(ContainSubstring("cleanup")))
		})

		It("rejects a failed attempt followed by a passing attempt", func() {
			attempt := result.Scenarios[0]
			attempt.Status, attempt.Diagnostics = failed.Status, failed.Diagnostics
			result.Scenarios = append([]Scenario{attempt}, result.Scenarios...)
			Expect(VerifyResults(plan, current, passed(), passed(), []AppResult{result})).To(MatchError(ContainSubstring("scenario")))
		})
	})

	When("the verified selection is empty", func() {
		It("requires successful planning and explicitly absent execution", func() {
			empty := samplePlan()
			empty.Selection = Selection{Kind: SelectionEmpty, Reason: "no affected apps"}
			empty.SelectedApps = []string{}
			empty, err := SealPlan(empty)
			Expect(err).NotTo(HaveOccurred())
			noJob := Outcome{Status: StatusNotRun, Diagnostics: []Diagnostic{{Kind: DiagnosticSelection, Message: "no apps selected"}}}
			Expect(VerifyResults(empty, current, passed(), noJob, nil)).To(Succeed())
			Expect(VerifyResults(empty, current, failed, noJob, nil)).To(MatchError(ContainSubstring("planner")))
			Expect(VerifyResults(empty, current, passed(), passed(), nil)).To(MatchError(ContainSubstring("execution")))
		})
	})
})
