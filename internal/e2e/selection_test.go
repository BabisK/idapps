package e2e

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("affected app selection", func() {
	apps := []string{"postgres", "psql", "pg_dump"}
	DescribeTable("selects app-owned bytes without dependencies", func(changed string) {
		s, a, e := SelectApps(apps, SelectionRequest{Mode: "push"}, []string{changed}, "")
		Expect(e).NotTo(HaveOccurred())
		Expect(s.Kind).To(Equal(SelectionAffected))
		Expect(a).To(Equal([]string{"postgres"}))
	},
		Entry("descriptor content", "catalogue/postgres/app.json"), Entry("app documentation", "catalogue/postgres/README.md"), Entry("suite fixture", "e2e/catalogue/postgres/testdata/seed.sql"))
	DescribeTable("returns a validated empty scope", func(paths []string) {
		s, a, e := SelectApps(apps, SelectionRequest{Mode: "pr"}, paths, "")
		Expect(e).NotTo(HaveOccurred())
		Expect(s.Kind).To(Equal(SelectionEmpty))
		Expect(a).To(BeEmpty())
		Expect(a).NotTo(BeNil())
	}, Entry("documentation only", []string{"docs/readme.md"}), Entry("removed app", []string{"catalogue/old/app.json", "e2e/catalogue/old/suite_test.go"}))
	DescribeTable("selects all for shared or uncertain evidence", func(paths []string, reason string) {
		_, a, e := SelectApps(apps, SelectionRequest{Mode: "push"}, paths, reason)
		Expect(e).NotTo(HaveOccurred())
		Expect(a).To(Equal([]string{"pg_dump", "postgres", "psql"}))
	}, Entry("shared input", []string{"go.mod"}, ""), Entry("executable under docs", []string{"docs/helper.go"}, ""), Entry("malformed path", []string{"../escape"}, ""), Entry("missing diff", nil, "missing diff"))
	It("selects exactly the requested manual app", func() {
		_, a, e := SelectApps(apps, SelectionRequest{Mode: "manual-app", App: "postgres"}, nil, "")
		Expect(e).NotTo(HaveOccurred())
		Expect(a).To(Equal([]string{"postgres"}))
	})
	It("rejects an unknown manual app", func() {
		_, _, e := SelectApps(apps, SelectionRequest{Mode: "manual-app", App: "unknown"}, nil, "")
		Expect(e).To(HaveOccurred())
	})
	It("rejects contradictory manual all flags", func() {
		_, _, e := SelectApps(apps, SelectionRequest{Mode: "manual-all", Head: "x"}, nil, "")
		Expect(e).To(HaveOccurred())
	})
})
