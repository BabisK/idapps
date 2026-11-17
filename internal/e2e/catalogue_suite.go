package e2e

import (
	"os"
	"testing"

	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
)

// RunCatalogueSuite is the canonical bootstrap for a catalogue app suite.
func RunCatalogueSuite(t *testing.T, description string) {
	t.Helper()
	if mode := os.Getenv("IDAPPS_CATALOGUE_DISCOVERY"); mode != "" {
		if mode != "1" {
			t.Fatal("invalid catalogue discovery mode")
		}
		config, _ := ginkgo.GinkgoConfiguration()
		if !config.DryRun || os.Getenv("IDAPPS_CATALOGUE_E2E") != "" {
			t.Fatal("catalogue discovery requires dry-run and no execution opt-in")
		}
	} else if os.Getenv("IDAPPS_CATALOGUE_E2E") != "1" {
		t.Skip("catalogue execution requires IDAPPS_CATALOGUE_E2E=1")
	}
	gomega.RegisterFailHandler(ginkgo.Fail)
	ginkgo.RunSpecs(t, description, ginkgo.Label("idapps:catalogue-bootstrap"))
}
