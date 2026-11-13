package e2e

import (
	"bytes"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"strings"
)

func passed() Outcome { return Outcome{Status: StatusPassed, Diagnostics: []Diagnostic{}} }
func samplePlan() Plan {
	o := passed()
	return Plan{Version: 1, Invocation: Invocation{Kind: InvocationCI, RunID: "run", Attempt: 1}, Candidate: Candidate{Revision: "revision", ContentSHA256: strings.Repeat("a", 64)}, Selection: Selection{Kind: SelectionAll, Reason: "all"}, SelectedApps: []string{"alpha"}, Prerequisites: Prerequisites{o, o, o, o, o}}
}
func sampleResult(p Plan) AppResult {
	return AppResult{Version: 1, PlanID: p.PlanID, Invocation: p.Invocation, Candidate: p.Candidate, App: "alpha", Job: passed(), Cleanup: passed(), Scenarios: []Scenario{}, Diagnostics: []Diagnostic{}, Processes: []Process{}, Fixtures: []Fixture{}, AppImages: []Image{}, Platform: Platform{}}
}

var _ = Describe("versioned evidence", func() {
	var p Plan
	var r AppResult
	BeforeEach(func() {
		var err error
		p, err = SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		r = sampleResult(p)
	})
	It("round trips deterministic sealed plans and unsuccessful evidence", func() {
		d := Diagnostic{Kind: DiagnosticAssertion, Message: "failure"}
		r.Job = Outcome{Status: StatusFailed, Diagnostics: []Diagnostic{d}}
		r.Scenarios = []Scenario{{Name: "retry", App: "alpha", Status: StatusFailed, Diagnostics: []Diagnostic{d}}, {Name: "retry", App: "alpha", Status: StatusPassed, Diagnostics: []Diagnostic{}}}
		r.Processes = []Process{{Argv: []string{"idapps"}, Stdout: "partial"}}
		r.AppImages = []Image{{Declared: "image"}}
		r.Provenance = &Provenance{Build: &BuildProvenance{BinarySHA256: strings.Repeat("b", 64)}}
		b, err := EncodePlan(p)
		Expect(err).NotTo(HaveOccurred())
		again, err := EncodePlan(p)
		Expect(err).NotTo(HaveOccurred())
		Expect(again).To(Equal(b))
		decoded, err := DecodePlan(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(decoded).To(Equal(p))
		out, err := EncodeResult(r)
		Expect(err).NotTo(HaveOccurred())
		got, err := DecodeResult(out)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(r))
		Expect(BindResult(decoded, got)).To(Succeed())
	})
	It("detects mutations, different attempts, nonces and unselected apps", func() {
		p.Selection.Reason = "changed"
		Expect(VerifyPlan(p)).NotTo(Succeed())
		p, _ = SealPlan(samplePlan())
		other := samplePlan()
		other.Invocation.Attempt = 2
		other, _ = SealPlan(other)
		Expect(other.PlanID).NotTo(Equal(p.PlanID))
		Expect(BindResult(other, r)).NotTo(Succeed())
		r.App = "beta"
		Expect(BindResult(p, r)).NotTo(Succeed())
		a := samplePlan()
		a.Invocation = Invocation{Kind: InvocationLocal, Nonce: strings.Repeat("a", 32)}
		a, _ = SealPlan(a)
		b := samplePlan()
		b.Invocation = Invocation{Kind: InvocationLocal, Nonce: strings.Repeat("b", 32)}
		b, _ = SealPlan(b)
		Expect(a.PlanID).NotTo(Equal(b.PlanID))
	})
	It("represents only validated empty selections", func() {
		x := samplePlan()
		x.Selection.Kind = SelectionEmpty
		x.SelectedApps = []string{}
		sealed, err := SealPlan(x)
		Expect(err).NotTo(HaveOccurred())
		b, err := EncodePlan(sealed)
		Expect(err).NotTo(HaveOccurred())
		_, err = DecodePlan(b)
		Expect(err).NotTo(HaveOccurred())
		x.Prerequisites.Inventory = Outcome{Status: StatusFailed, Diagnostics: []Diagnostic{{Kind: DiagnosticInventory, Message: "failed"}}}
		_, err = SealPlan(x)
		Expect(err).To(HaveOccurred())
	})
	DescribeTable("rejects malformed plan JSON", func(old, replacement string) {
		b, err := EncodePlan(p)
		Expect(err).NotTo(HaveOccurred())
		_, err = DecodePlan(bytes.Replace(b, []byte(old), []byte(replacement), 1))
		Expect(err).To(HaveOccurred())
	},
		Entry("duplicate field", `"version":1`, `"version":1,"version":1`),
		Entry("unknown field", `"version":1`, `"version":1,"extra":1`),
		Entry("null array", `"selected_apps":["alpha"]`, `"selected_apps":null`),
		Entry("missing field", `"version":1,`, ``),
		Entry("trailing value", `"version":1`, `"version":1`+` } {`),
	)
	It("preserves all unsuccessful states and diagnostic categories", func() {
		kinds := []string{DiagnosticSelection, DiagnosticInventory, DiagnosticValidation, DiagnosticCompilation, DiagnosticBuild, DiagnosticPull, DiagnosticFixtureBuild, DiagnosticReadiness, DiagnosticAssertion, DiagnosticCleanup, DiagnosticExecution, DiagnosticCancellation, DiagnosticOther}
		for _, k := range kinds {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Kind: k, Message: "detail"})
		}
		for _, status := range []string{StatusFailed, StatusCancelled, StatusSkipped, StatusPending, StatusFocused} {
			r.Scenarios = append(r.Scenarios, Scenario{Name: status, App: r.App, Status: status, Diagnostics: []Diagnostic{{Kind: DiagnosticExecution, Message: "reason"}}})
		}
		r.Cleanup = Outcome{Status: StatusFailed, Diagnostics: []Diagnostic{{Kind: DiagnosticCleanup, Message: "failed"}}}
		b, err := EncodeResult(r)
		Expect(err).NotTo(HaveOccurred())
		got, err := DecodeResult(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(r))
	})
})

var _ = Describe("contract validation", func() {
	DescribeTable("rejects invalid plan evidence", func(mutate func(*Plan)) {
		p := samplePlan()
		mutate(&p)
		_, err := SealPlan(p)
		Expect(err).To(HaveOccurred())
	},
		Entry("unsupported version", func(p *Plan) { p.Version = 2 }), Entry("invalid attempt", func(p *Plan) { p.Invocation.Attempt = 0 }), Entry("invalid hash", func(p *Plan) { p.Candidate.ContentSHA256 = strings.Repeat("A", 64) }), Entry("unsorted apps", func(p *Plan) { p.SelectedApps = []string{"beta", "alpha"} }), Entry("duplicate apps", func(p *Plan) { p.SelectedApps = []string{"alpha", "alpha"} }), Entry("reserved app", func(p *Plan) { p.SelectedApps = []string{"help"} }), Entry("missing manual app", func(p *Plan) { p.Selection.Kind = SelectionManualApp }), Entry("null diagnostics", func(p *Plan) { p.Prerequisites.Build.Diagnostics = nil }),
	)
	It("rejects malformed result evidence while permitting partial generation provenance", func() {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		r := sampleResult(p)
		r.Provenance = &Provenance{Generation: &GenerationProvenance{Commit: strings.Repeat("c", 40), ArchiveSHA256: strings.Repeat("d", 64)}}
		Expect(r.Validate()).To(Succeed())
		r.Provenance = &Provenance{}
		Expect(r.Validate()).NotTo(Succeed())
		r.Provenance = nil
		r.Scenarios = []Scenario{{Name: "x", App: "beta", Status: StatusPassed, Diagnostics: []Diagnostic{}}}
		Expect(r.Validate()).NotTo(Succeed())
		r.Scenarios = nil
		Expect(r.Validate()).NotTo(Succeed())
	})
	DescribeTable("rejects malformed invocation JSON", func(old, replacement string) {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		b, err := EncodePlan(p)
		Expect(err).NotTo(HaveOccurred())
		_, err = DecodePlan(bytes.Replace(b, []byte(old), []byte(replacement), 1))
		Expect(err).To(HaveOccurred())
	},
		Entry("nested duplicate", `"kind":"ci"`, `"kind":"ci","kind":"ci"`), Entry("forbidden nonce", `"kind":"ci"`, `"kind":"ci","nonce":""`), Entry("null attempt", `"attempt":1`, `"attempt":null`),
	)
})

var _ = Describe("v1 wire compatibility", func() {
	It("matches independent fixed plan and result JSON", func() {
		const planJSON = `{"version":1,"invocation":{"kind":"ci","run_id":"run","attempt":1},"candidate":{"revision":"revision","content_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"selection":{"kind":"all","reason":"all"},"selected_apps":["alpha"],"prerequisites":{"discovery":{"status":"passed","diagnostics":[]},"inventory":{"status":"passed","diagnostics":[]},"validation":{"status":"passed","diagnostics":[]},"compilation":{"status":"passed","diagnostics":[]},"build":{"status":"passed","diagnostics":[]}},"plan_id":"sha256:b06a3fc4823519d3e35d0a64c683601bafa3c7d762deec5bf08b517b263ed191"}`
		const resultJSON = `{"version":1,"plan_id":"sha256:b06a3fc4823519d3e35d0a64c683601bafa3c7d762deec5bf08b517b263ed191","invocation":{"kind":"ci","run_id":"run","attempt":1},"candidate":{"revision":"revision","content_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"app":"alpha","job":{"status":"failed","diagnostics":[{"kind":"pull","message":"unavailable"}]},"scenarios":[],"cleanup":{"status":"cancelled","diagnostics":[{"kind":"cancellation","message":"interrupted"}]},"diagnostics":[],"processes":[{"argv":["launch"],"stdout":"partial","stderr":""}],"fixtures":[{"name":"db","logs":"","images":[{"declared":"fixture:latest"}]}],"app_images":[{"declared":"app:latest"}],"platform":{"os":"linux","arch":"amd64","docker_version":""},"provenance":{"generation":{"commit":"cccccccccccccccccccccccccccccccccccccccc","archive_sha256":"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}}}`
		p, err := DecodePlan([]byte(planJSON))
		Expect(err).NotTo(HaveOccurred())
		b, err := EncodePlan(p)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal(planJSON))
		r, err := DecodeResult([]byte(resultJSON))
		Expect(err).NotTo(HaveOccurred())
		b, err = EncodeResult(r)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal(resultJSON))
		Expect(BindResult(p, r)).To(Succeed())
		Expect(r.Processes[0].ExitCode).To(BeNil())
		Expect(r.AppImages[0].Resolved).To(BeNil())
	})
	DescribeTable("rejects malformed result JSON", func(old, replacement string) {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		r := sampleResult(p)
		r.Processes = []Process{{Argv: []string{}, Stdout: "", Stderr: ""}}
		b, err := EncodeResult(r)
		Expect(err).NotTo(HaveOccurred())
		_, err = DecodeResult(bytes.Replace(b, []byte(old), []byte(replacement), 1))
		Expect(err).To(HaveOccurred())
	},
		Entry("missing stdout", `"stdout":"",`, ``), Entry("null argv", `"argv":[]`, `"argv":null`), Entry("unknown field", `"stdout":""`, `"stdout":"","unknown":1`), Entry("duplicate field", `"stdout":""`, `"stdout":"","stdout":""`), Entry("unsupported version", `"version":1`, `"version":2`), Entry("trailing value", `"version":1`, `"version":1 } true`),
	)
	It("enforces optional fields, diagnostic completeness and evidence identity", func() {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		r := sampleResult(p)
		empty := " "
		r.AppImages = []Image{{Declared: "app", Resolved: &empty}}
		Expect(r.Validate()).NotTo(Succeed())
		r.AppImages = []Image{}
		r.Fixtures = []Fixture{{Name: "db", Images: nil}}
		Expect(r.Validate()).NotTo(Succeed())
		r.Fixtures = []Fixture{}
		r.Job = Outcome{Status: StatusFailed, Diagnostics: []Diagnostic{}}
		Expect(r.Validate()).NotTo(Succeed())
		r.Job = passed()
		r.Diagnostics = []Diagnostic{{Kind: "unknown", Message: "x"}}
		Expect(r.Validate()).NotTo(Succeed())
		r.Diagnostics = []Diagnostic{}
		r.Candidate.Revision = "other"
		Expect(BindResult(p, r)).NotTo(Succeed())
		r.Candidate = p.Candidate
		r.PlanID = "sha256:" + strings.Repeat("0", 64)
		Expect(BindResult(p, r)).NotTo(Succeed())
	})
	It("enforces manual selection and local invocation rules", func() {
		p := samplePlan()
		app := "alpha"
		p.Selection = Selection{Kind: SelectionManualApp, Reason: "requested", RequestedApp: &app}
		p.Invocation = Invocation{Kind: InvocationLocal, Nonce: strings.Repeat("a", 32)}
		sealed, err := SealPlan(p)
		Expect(err).NotTo(HaveOccurred())
		r := sampleResult(sealed)
		Expect(BindResult(sealed, r)).To(Succeed())
		p.Invocation.Nonce = strings.Repeat("A", 32)
		_, err = SealPlan(p)
		Expect(err).To(HaveOccurred())
		p.Invocation.Nonce = strings.Repeat("a", 32)
		p.Selection.Kind = SelectionAll
		_, err = SealPlan(p)
		Expect(err).To(HaveOccurred())
		p.Selection.Kind = SelectionManualApp
		app = "beta"
		_, err = SealPlan(p)
		Expect(err).To(HaveOccurred())
	})
})

var _ = Describe("evidence integrity", func() {
	DescribeTable("rejects invocation mismatch independently of the plan ID", func(kind string) {
		p := samplePlan()
		if kind == "local nonce" {
			p.Invocation = Invocation{Kind: InvocationLocal, Nonce: strings.Repeat("a", 32)}
		}
		sealed, err := SealPlan(p)
		Expect(err).NotTo(HaveOccurred())
		r := sampleResult(sealed)
		switch kind {
		case "CI run ID":
			r.Invocation.RunID = "different"
		case "CI attempt":
			r.Invocation.Attempt++
		case "local nonce":
			r.Invocation.Nonce = strings.Repeat("b", 32)
		}
		Expect(BindResult(sealed, r)).NotTo(Succeed())
	}, Entry("CI run ID", "CI run ID"), Entry("CI attempt", "CI attempt"), Entry("local nonce", "local nonce"))
	DescribeTable("detects mutation of sealed content", func(mutate func(*Plan)) {
		p := samplePlan()
		p.Prerequisites.Build = Outcome{Status: StatusFailed, Diagnostics: []Diagnostic{{Kind: DiagnosticBuild, Message: "original"}}}
		base := "base"
		p.Selection.BaseRevision = &base
		sealed, err := SealPlan(p)
		Expect(err).NotTo(HaveOccurred())
		b, err := EncodePlan(sealed)
		Expect(err).NotTo(HaveOccurred())
		decoded, err := DecodePlan(b)
		Expect(err).NotTo(HaveOccurred())
		mutate(&decoded)
		Expect(VerifyPlan(decoded)).NotTo(Succeed())
	}, Entry("nested diagnostic", func(p *Plan) { p.Prerequisites.Build.Diagnostics[0].Message = "changed" }), Entry("selected app", func(p *Plan) { p.SelectedApps[0] = "beta" }), Entry("optional selection field", func(p *Plan) { *p.Selection.BaseRevision = "changed" }))
	DescribeTable("round trips unsuccessful prerequisites with a nonempty selection", func(status string) {
		p := samplePlan()
		p.Prerequisites.Build = Outcome{Status: status, Diagnostics: []Diagnostic{{Kind: DiagnosticBuild, Message: "interrupted"}}}
		sealed, err := SealPlan(p)
		Expect(err).NotTo(HaveOccurred())
		b, err := EncodePlan(sealed)
		Expect(err).NotTo(HaveOccurred())
		decoded, err := DecodePlan(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(decoded.Prerequisites.Build).To(Equal(p.Prerequisites.Build))
		Expect(BindResult(decoded, sampleResult(decoded))).To(Succeed())
	}, Entry("failed", StatusFailed), Entry("cancelled", StatusCancelled))
	DescribeTable("preserves unsuccessful outcome status", func(status string) {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		r := sampleResult(p)
		r.Job = Outcome{Status: status, Diagnostics: []Diagnostic{{Kind: DiagnosticExecution, Message: "reason"}}}
		b, err := EncodeResult(r)
		Expect(err).NotTo(HaveOccurred())
		got, err := DecodeResult(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(got.Job).To(Equal(r.Job))
	}, Entry("failed", StatusFailed), Entry("cancelled", StatusCancelled), Entry("skipped", StatusSkipped), Entry("not run", StatusNotRun))
	DescribeTable("preserves unsuccessful scenario status", func(status string) {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		r := sampleResult(p)
		r.Scenarios = []Scenario{{Name: "case", App: r.App, Status: status, Diagnostics: []Diagnostic{{Kind: DiagnosticExecution, Message: "reason"}}}}
		b, err := EncodeResult(r)
		Expect(err).NotTo(HaveOccurred())
		got, err := DecodeResult(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(got.Scenarios).To(Equal(r.Scenarios))
	}, Entry("failed", StatusFailed), Entry("cancelled", StatusCancelled), Entry("skipped", StatusSkipped), Entry("pending", StatusPending), Entry("focused", StatusFocused))
	It("rejects malformed UTF-8 in candidate identity before sealing", func() {
		p := samplePlan()
		p.Candidate.Revision = "rev\xff"
		Expect(p.Validate()).NotTo(Succeed())
		_, err := SealPlan(p)
		Expect(err).To(HaveOccurred())
	})
	It("rejects malformed UTF-8 in captured output before encoding", func() {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		r := sampleResult(p)
		r.Processes = []Process{{Argv: []string{}, Stdout: "output\xff"}}
		Expect(r.Validate()).NotTo(Succeed())
		_, err = EncodeResult(r)
		Expect(err).To(HaveOccurred())
	})
	It("rejects malformed UTF-8 in JSON without repairing it", func() {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		b, err := EncodePlan(p)
		Expect(err).NotTo(HaveOccurred())
		b = bytes.Replace(b, []byte("revision"), []byte{'r', 0xff}, 1)
		_, err = DecodePlan(b)
		Expect(err).To(HaveOccurred())
		r := sampleResult(p)
		r.Processes = []Process{{Argv: []string{}, Stdout: "output"}}
		b, err = EncodeResult(r)
		Expect(err).NotTo(HaveOccurred())
		b = bytes.Replace(b, []byte("output"), []byte{'o', 0xff}, 1)
		_, err = DecodeResult(b)
		Expect(err).To(HaveOccurred())
	})
	It("rejects a complete trailing JSON value", func() {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		b, err := EncodePlan(p)
		Expect(err).NotTo(HaveOccurred())
		_, err = DecodePlan(append(b, []byte(` {}`)...))
		Expect(err).To(HaveOccurred())
		result, err := EncodeResult(sampleResult(p))
		Expect(err).NotTo(HaveOccurred())
		_, err = DecodeResult(append(result, []byte(` true`)...))
		Expect(err).To(HaveOccurred())
	})
	It("reports the first invalid prerequisite consistently", func() {
		p := samplePlan()
		p.Prerequisites.Discovery.Status = "bad"
		p.Prerequisites.Inventory.Status = "bad"
		Expect(p.Validate()).To(MatchError(ContainSubstring("prerequisites.discovery")))
	})
})
