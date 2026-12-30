package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eumorphon/idapps/internal/e2e"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestCatalogueGate(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Catalogue Gate")
}

var _ = Describe("Catalogue gate command", func() {
	var args []string
	var reports string

	BeforeEach(func() {
		root := GinkgoT().TempDir()
		reports = filepath.Join(root, "reports")
		Expect(os.Mkdir(reports, 0700)).To(Succeed())
		planPath := filepath.Join(root, "plan.json")
		pass := e2e.Outcome{Status: e2e.StatusPassed, Diagnostics: []e2e.Diagnostic{}}
		plan, err := e2e.SealPlan(e2e.Plan{
			Version:      e2e.Version,
			Invocation:   e2e.Invocation{Kind: e2e.InvocationCI, RunID: "123", Attempt: 2},
			Candidate:    e2e.Candidate{Revision: "revision", ContentSHA256: strings.Repeat("a", 64)},
			Selection:    e2e.Selection{Kind: e2e.SelectionEmpty, Reason: "documentation only"},
			SelectedApps: []string{},
			Prerequisites: e2e.Prerequisites{
				Discovery: pass, Inventory: pass, Validation: pass, Compilation: pass, Build: pass,
			},
		})
		Expect(err).NotTo(HaveOccurred())
		data, err := e2e.EncodePlan(plan)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(planPath, data, 0600)).To(Succeed())
		args = []string{"-plan", planPath, "-reports", reports, "-run-id", "123", "-attempt", "2",
			"-planner-status", "passed", "-execution-status", "not_run"}
	})

	When("the plan explicitly selected no apps", func() {
		It("accepts an empty reports directory", func() {
			Expect(run(args, io.Discard)).To(Succeed())
		})

		It("rejects unexpected reports", func() {
			Expect(os.WriteFile(filepath.Join(reports, "alpha.json"), []byte("{}"), 0600)).To(Succeed())
			Expect(run(args, io.Discard)).To(MatchError(ContainSubstring("unexpected report")))
		})

		It("rejects a stale attempt", func() {
			args[7] = "3"
			Expect(run(args, io.Discard)).To(MatchError(ContainSubstring("current invocation")))
		})
	})
})
