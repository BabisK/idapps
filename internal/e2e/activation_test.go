package e2e

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/eumorphon/idapps/internal/storage"
	"github.com/eumorphon/idapps/internal/update"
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

var _ = Describe("activation safety", func() {
	It("rejects unexpected catalogue entries", func() {
		c, paths := activationFixture()
		Expect(os.WriteFile(filepath.Join(c.Root, "catalogue", "unexpected.txt"), []byte("unexpected"), 0600)).To(Succeed())
		var err error
		c.Candidate.ContentSHA256, err = inventory(c.Root, "")
		Expect(err).NotTo(HaveOccurred())
		generation, err := c.Activate(context.Background(), paths, "0.0.0")
		Expect(err).To(HaveOccurred())
		Expect(generation).To(BeNil())
	})
	It("preserves the active generation and links when a foreign file blocks activation", func() {
		c, paths := activationFixture()
		previous, err := c.Activate(context.Background(), paths, "0.0.0")
		Expect(err).NotTo(HaveOccurred())
		suffix := ""
		if runtime.GOOS == "windows" {
			suffix = ".exe"
		}
		link := filepath.Join(paths.Bin, "redis-cli"+suffix)
		target, err := os.Readlink(link)
		Expect(err).NotTo(HaveOccurred())
		sentinel := filepath.Join(paths.Bin, "newapp"+suffix)
		Expect(os.WriteFile(sentinel, []byte("foreign"), 0600)).To(Succeed())
		app := filepath.Join(c.Root, "catalogue", "newapp")
		Expect(os.Mkdir(app, 0700)).To(Succeed())
		descriptor, err := os.ReadFile(filepath.Join(c.Root, "catalogue", "redis-cli", "app.json"))
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(app, "app.json"), descriptor, 0600)).To(Succeed())
		c.Candidate.ContentSHA256, err = inventory(c.Root, "")
		Expect(err).NotTo(HaveOccurred())
		c.Candidate.Revision = strings.Repeat("b", 40)
		next, err := c.Activate(context.Background(), paths, "0.0.0")
		Expect(err).To(HaveOccurred())
		Expect(next).To(BeNil())
		store, err := update.NewStore(paths, "0.0.0")
		Expect(err).NotTo(HaveOccurred())
		_, revision, err := store.Snapshot()
		Expect(err).NotTo(HaveOccurred())
		Expect(revision).To(Equal(previous.Commit))
		got, err := os.Readlink(link)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(target))
		b, err := os.ReadFile(sentinel)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal("foreign"))
	})
})

func activationFixture() (*Checkout, storage.Paths) {
	dir := GinkgoT().TempDir()
	root := filepath.Join(dir, "source")
	Expect(os.Mkdir(root, 0700)).To(Succeed())
	source, err := filepath.Abs("../../catalogue")
	Expect(err).NotTo(HaveOccurred())
	_, err = inventory(source, filepath.Join(root, "catalogue"))
	Expect(err).NotTo(HaveOccurred())
	c := &Checkout{Root: root, Binary: filepath.Join(dir, "idapps-bin"), Candidate: Candidate{Revision: strings.Repeat("a", 40)}}
	c.Candidate.ContentSHA256, err = inventory(root, "")
	Expect(err).NotTo(HaveOccurred())
	paths := storage.Paths{Cache: filepath.Join(dir, "idapps", "cache"), Config: filepath.Join(dir, "idapps", "config"), Bin: filepath.Join(dir, "idapps", "bin")}
	return c, paths
}
