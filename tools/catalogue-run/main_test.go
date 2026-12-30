package main

import (
	"context"
	"io"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestCatalogueRun(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Catalogue runner command")
}

var _ = Describe("explicit catalogue execution", func() {
	It("requires opt-in before candidate or Docker contact", func() {
		GinkgoT().Setenv("IDAPPS_CATALOGUE_E2E", "")
		Expect(run(context.Background(), []string{"-app", "aws", "-root", "/absent"}, io.Discard)).To(MatchError(ContainSubstring("opt-in")))
	})
	It("rejects current identity flags on fresh local planning", func() {
		Expect(run(context.Background(), []string{"-all", "-nonce", "old"}, io.Discard)).To(MatchError(ContainSubstring("existing plan")))
	})
	It("rejects contradictory selection and budgets before preparation", func() {
		GinkgoT().Setenv("IDAPPS_CATALOGUE_E2E", "1")
		Expect(run(context.Background(), []string{"-app", "aws", "-all"}, io.Discard)).To(MatchError(ContainSubstring("mutually exclusive")))
		Expect(run(context.Background(), []string{"-all", "-timeout", "0"}, io.Discard)).To(MatchError(ContainSubstring("positive")))
	})
})
