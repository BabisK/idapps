package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	"github.com/onsi/ginkgo/v2/types"
	. "github.com/onsi/gomega"
)

var _ = Describe("fresh runtime result reconciliation", func() {
	var result AppResult
	var coverage Coverage
	var path string
	var report types.Report
	var events []attemptEvent
	var write func()
	BeforeEach(func() {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		result = newAppResult(p, "alpha")
		path = filepath.Join(GinkgoT().TempDir(), "final.json")
		spec := types.SpecReport{ContainerHierarchyTexts: []string{"behavior"}, ContainerHierarchyLabels: [][]string{{"app:alpha"}}, LeafNodeText: "does work", LeafNodeType: types.NodeTypeIt, State: types.SpecStatePassed, NumAttempts: 1, LeafNodeLocation: types.CodeLocation{FileName: "app_test.go", LineNumber: 12}}
		cfg := types.NewDefaultSuiteConfig()
		cfg.LabelFilter = "app:alpha"
		cfg.FailOnEmpty = true
		report = types.Report{SuitePath: "/captured/e2e/catalogue/alpha", SuiteSucceeded: true, SuiteLabels: []string{"idapps:catalogue-bootstrap"}, SuiteConfig: cfg, SpecReports: types.SpecReports{spec}}
		coverage = Coverage{App: "alpha", Package: report.SuitePath, Scenarios: []string{"behavior does work"}, specs: []types.SpecReport{spec}}
		events = []attemptEvent{{Sequence: 1, Report: spec}}
		write = func() {
			data, err := json.Marshal([]types.Report{report})
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(path, data, 0600)).To(Succeed())
		}
	})
	It("requires complete scenario and attempt evidence", func() {
		write()
		Expect(reconcileExecution(&result, coverage, path, events)).To(Succeed())
		Expect(result.Scenarios).To(HaveLen(1))
	})
	It("retains received attempts when the final report is missing", func() {
		Expect(reconcileExecution(&result, coverage, path, events)).To(MatchError(ContainSubstring("final report")))
		Expect(result.Scenarios).To(HaveLen(1))
	})
	It("rejects runtime skip and retains its reason", func() {
		report.SpecReports[0].State = types.SpecStateSkipped
		report.SpecReports[0].Failure.Message = "missing required work"
		write()
		Expect(reconcileExecution(&result, coverage, path, events)).To(HaveOccurred())
		Expect(result.Scenarios).To(ContainElement(HaveField("Status", StatusSkipped)))
	})
	It("rejects retry success even when the final report passed", func() {
		report.SpecReports[0].NumAttempts = 2
		write()
		Expect(reconcileExecution(&result, coverage, path, events)).To(MatchError(ContainSubstring("attempt evidence")))
	})
	It("rejects missing and duplicate events", func() {
		write()
		Expect(reconcileExecution(&result, coverage, path, nil)).To(HaveOccurred())
		Expect(reconcileExecution(&result, coverage, path, append(events, events...))).To(HaveOccurred())
	})
	It("checks scenario locations independently of their descriptions", func() {
		report.SpecReports[0].LeafNodeLocation.LineNumber++
		events[0].Report = report.SpecReports[0]
		write()
		Expect(reconcileExecution(&result, coverage, path, events)).To(MatchError(ContainSubstring("locations")))
	})
	It("retains suite hook failures", func() {
		report.SuiteSucceeded = false
		report.SpecReports = append(report.SpecReports, types.SpecReport{LeafNodeType: types.NodeTypeAfterSuite, State: types.SpecStateFailed, Failure: types.Failure{Message: "teardown failed"}})
		write()
		Expect(reconcileExecution(&result, coverage, path, events)).To(HaveOccurred())
		Expect(result.Diagnostics).To(ContainElement(HaveField("Message", ContainSubstring("teardown failed"))))
	})
	It("publishes once without overwriting existing evidence", func() {
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		result.Cleanup = passedOutcome()
		dir := GinkgoT().TempDir()
		Expect(publishResult(dir, p, result)).To(Succeed())
		Expect(publishResult(dir, p, result)).To(HaveOccurred())
		data, err := os.ReadFile(filepath.Join(dir, "alpha.json"))
		Expect(err).NotTo(HaveOccurred())
		_, err = DecodeResult(data)
		Expect(err).NotTo(HaveOccurred())
	})
	It("redacts free text while preserving current candidate identity", func() {
		result.Diagnostics = []Diagnostic{{Kind: DiagnosticAssertion, Message: "failed password"}}
		result.Processes = []Process{{Argv: []string{"idapps", "alpha", "password"}, Stdout: "password"}}
		candidate := result.Candidate
		sanitizeResult(&result, []string{"password"})
		Expect(result.Candidate).To(Equal(candidate))
		Expect(result.Diagnostics[0].Message).To(Equal("failed [REDACTED]"))
		Expect(strings.Join(result.Processes[0].Argv, " ")).NotTo(ContainSubstring("password"))
	})
})
