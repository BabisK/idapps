package e2e

import (
	"context"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

var _ = Describe("catalogue suite bootstrap", func() {
	var root, repo, suite, sentinel string
	BeforeEach(func() {
		_, file, _, ok := runtime.Caller(0)
		Expect(ok).To(BeTrue())
		repo = filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
		root = GinkgoT().TempDir()
		copyManagedSupport(repo, root)
		for _, f := range []string{"go.mod", "go.sum", "catalogue/metadata.json", "catalogue/aws/app.json", "internal/e2e/catalogue_suite.go"} {
			data, err := os.ReadFile(filepath.Join(repo, f))
			Expect(err).NotTo(HaveOccurred())
			dest := filepath.Join(root, f)
			Expect(os.MkdirAll(filepath.Dir(dest), 0755)).To(Succeed())
			Expect(os.WriteFile(dest, data, 0644)).To(Succeed())
		}
		suite = filepath.Join(root, "e2e/catalogue/aws")
		Expect(os.MkdirAll(suite, 0755)).To(Succeed())
		sentinel = filepath.Join(root, "sentinel")
	})
	writeSuite := func(label string) {
		source := `package awstest
import ("os"; "testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T) { e2e.RunCatalogueSuite(t,"suite") }
var _ = BeforeSuite(func(){ _ = os.WriteFile(os.Getenv("SENTINEL")+"-suite", []byte("ran"), 0600) })
var _ = Describe("behavior", ` + label + `, func() { BeforeEach(func() { _ = os.WriteFile(os.Getenv("SENTINEL")+"-each", []byte("ran"), 0600) }); It("works", func(){ _ = os.WriteFile(os.Getenv("SENTINEL")+"-body", []byte("ran"), 0600) }); It("also works", func(){}) })
`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
	}
	It("discovers inherited identity offline and refuses incomplete execution flags", func() {
		writeSuite(`Label("app:aws")`)
		GinkgoT().Setenv("SENTINEL", sentinel)
		GinkgoT().Setenv("GOFLAGS", "-overlay=/missing-overlay.json")
		GinkgoT().Setenv("IDAPPS_CATALOGUE_E2E", "1")
		GinkgoT().Setenv("GINKGO_LABEL_FILTER", "app:other")
		GinkgoT().Setenv("GINKGO_JSON_REPORT", filepath.Join(root, "hostile-report.json"))
		goenv := filepath.Join(root, "goenv")
		Expect(os.WriteFile(goenv, []byte("GOFLAGS=-overlay=/missing-overlay.json\n"), 0600)).To(Succeed())
		GinkgoT().Setenv("GOENV", goenv)
		result, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(HaveLen(1))
		Expect(result[0].Scenarios).To(Equal([]string{"behavior also works", "behavior works"}))
		Expect(os.Unsetenv("GOFLAGS")).To(Succeed())
		result, err = CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).NotTo(HaveOccurred())
		Expect(result[0].Scenarios).To(Equal([]string{"behavior also works", "behavior works"}))
		for _, suffix := range []string{"-suite", "-each", "-body"} {
			Expect(sentinel + suffix).NotTo(BeAnExistingFile())
		}
		cmd := exec.Command("go", "test", "-count=1", "./e2e/catalogue/aws")
		cmd.Dir = root
		cmd.Env = cleanCoverageEnv()
		out, err := cmd.CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), string(out))
		for _, suffix := range []string{"-suite", "-each", "-body"} {
			Expect(sentinel + suffix).NotTo(BeAnExistingFile())
		}
		cmd = exec.Command("go", "test", "-count=1", "./e2e/catalogue/aws")
		cmd.Dir = root
		cmd.Env = append(cleanCoverageEnv(), "IDAPPS_CATALOGUE_E2E=1")
		out, err = cmd.CombinedOutput()
		Expect(err).To(HaveOccurred())
		Expect(string(out)).To(ContainSubstring("exact app label and fail-on-empty"))
		for _, suffix := range []string{"-suite", "-each", "-body"} {
			Expect(sentinel + suffix).NotTo(BeAnExistingFile())
		}
	})
	It("refuses discovery without dry-run", func() {
		writeSuite(`Label("app:aws")`)
		cmd := exec.Command("go", "test", "-count=1", "./e2e/catalogue/aws")
		cmd.Dir = root
		cmd.Env = append(cleanCoverageEnv(), "IDAPPS_CATALOGUE_DISCOVERY=1")
		out, err := cmd.CombinedOutput()
		Expect(err).To(HaveOccurred())
		Expect(string(out)).To(ContainSubstring("requires dry-run"))
	})
	It("rejects simultaneous discovery and execution opt-in", func() {
		writeSuite(`Label("app:aws")`)
		cmd := exec.Command("go", "test", "-count=1", "./e2e/catalogue/aws", "-args", "-ginkgo.dry-run")
		cmd.Dir = root
		cmd.Env = append(cleanCoverageEnv(), "IDAPPS_CATALOGUE_DISCOVERY=1", "IDAPPS_CATALOGUE_E2E=1")
		out, err := cmd.CombinedOutput()
		Expect(err).To(HaveOccurred())
		Expect(string(out)).To(ContainSubstring("requires dry-run"))
	})

})
