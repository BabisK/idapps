package e2e

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSuite(t *testing.T) { RegisterFailHandler(Fail); RunSpecs(t, "E2E contract suite") }

// Synthetic checkouts compile the real shared support and its production
// dependencies, so bootstrap tests exercise the same execution boundary.
func copyManagedSupport(repo, root string) {
	for _, name := range []string{"catalogue/schema_embed.go", "catalogue/catalogue.schema.json"} {
		data, err := os.ReadFile(filepath.Join(repo, name))
		Expect(err).NotTo(HaveOccurred())
		target := filepath.Join(root, name)
		Expect(os.MkdirAll(filepath.Dir(target), 0755)).To(Succeed())
		Expect(os.WriteFile(target, data, 0644)).To(Succeed())
	}
	Expect(filepath.WalkDir(filepath.Join(repo, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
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
}
