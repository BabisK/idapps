package main

import (
	"os/exec"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestCataloguePlan(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Catalogue plan command")
}

var _ = Describe("catalogue plan command", func() {
	It("rejects incomplete CI identity without emitting a plan", func() {
		cmd := exec.Command("go", "run", ".", "-event", "manual-all", "-module-cache", GinkgoT().TempDir(), "-run-id", "123")
		output, err := cmd.Output()
		Expect(err).To(HaveOccurred())
		Expect(output).To(BeEmpty())
		exit, ok := err.(*exec.ExitError)
		Expect(ok).To(BeTrue())
		Expect(string(exit.Stderr)).To(ContainSubstring("positive attempt"))
	})
})
