package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/BabisK/idapps/internal/storage"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("candidate activation", func() {
	It("rejects malformed catalogues without producing provenance", func() {
		dir, err := os.MkdirTemp("", "activation-")
		Expect(err).NotTo(HaveOccurred())
		defer os.RemoveAll(dir)
		root := filepath.Join(dir, "source")
		Expect(os.Mkdir(root, 0700)).To(Succeed())
		source, err := filepath.Abs("../../catalogue")
		Expect(err).NotTo(HaveOccurred())
		_, err = inventory(source, filepath.Join(root, "catalogue"))
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(root, "catalogue", "redis-cli", "app.json"), []byte("{"), 0600)).To(Succeed())
		c := Checkout{Root: root, Binary: filepath.Join(dir, "idapps"), Candidate: Candidate{Revision: strings.Repeat("a", 40)}}
		c.Candidate.ContentSHA256, err = inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		paths := storage.Paths{Cache: filepath.Join(dir, "idapps", "cache"), Config: filepath.Join(dir, "idapps", "config"), Bin: filepath.Join(dir, "idapps", "bin")}
		Expect(os.MkdirAll(paths.Config, 0700)).To(Succeed())
		provenance, err := c.Activate(context.Background(), paths, "0.0.0")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("redis-cli"))
		Expect(provenance).To(BeNil())
	})
})
