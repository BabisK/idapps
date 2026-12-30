package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestCommand(t *testing.T) { RegisterFailHandler(Fail); RunSpecs(t, "coverage command") }

var _ = Describe("catalogue coverage command", func() {
	It("reports synthetic coverage and rejects missing suites", func() {
		_, file, _, ok := runtime.Caller(0)
		Expect(ok).To(BeTrue())
		repo := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
		root := GinkgoT().TempDir()
		for _, f := range []string{"go.mod", "go.sum", "catalogue/metadata.json", "catalogue/aws/app.json", "catalogue/schema_embed.go", "catalogue/catalogue.schema.json"} {
			data, err := os.ReadFile(filepath.Join(repo, f))
			Expect(err).NotTo(HaveOccurred())
			dest := filepath.Join(root, f)
			Expect(os.MkdirAll(filepath.Dir(dest), 0755)).To(Succeed())
			Expect(os.WriteFile(dest, data, 0644)).To(Succeed())
		}
		// Compile the actual managed bootstrap and its dependencies in the
		// synthetic candidate rather than an incomplete single-file copy.
		Expect(filepath.WalkDir(filepath.Join(repo, "internal"), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(repo, path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			target := filepath.Join(root, rel)
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			return os.WriteFile(target, data, 0644)
		})).To(Succeed())
		suite := filepath.Join(root, "e2e/catalogue/aws")
		Expect(os.MkdirAll(suite, 0755)).To(Succeed())
		source := `package awstest
import("testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T){e2e.RunCatalogueSuite(t,"suite")}
var _ = Describe("behavior",Label("app:aws"),func(){It("works",func(){})})`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
		cmd := exec.Command("go", "run", ".", "-root", root)
		cmd.Dir = filepath.Join(repo, "tools/catalogue-coverage")
		out, err := cmd.CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), string(out))
		Expect(string(out)).To(ContainSubstring("aws e2e/catalogue/aws (1 scenarios; structural discovery)"))
		Expect(os.RemoveAll(suite)).To(Succeed())
		cmd = exec.Command("go", "run", ".", "-root", root)
		cmd.Dir = filepath.Join(repo, "tools/catalogue-coverage")
		out, err = cmd.CombinedOutput()
		Expect(err).To(HaveOccurred())
		Expect(string(out)).To(ContainSubstring("missing suite aws"))
	})
})
