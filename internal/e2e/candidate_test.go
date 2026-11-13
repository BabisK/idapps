package e2e

import (
	"os"
	"path/filepath"
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("checkout inventory", func() {
	var root string
	BeforeEach(func() { var err error; root, err = os.MkdirTemp("", "inventory-"); Expect(err).NotTo(HaveOccurred()) })
	AfterEach(func() { Expect(os.RemoveAll(root)).To(Succeed()) })
	It("includes ignored and untracked content, deletion, and executable mode", func() {
		p := filepath.Join(root, "ignored")
		Expect(os.WriteFile(p, []byte("one"), 0600)).To(Succeed())
		a, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(p, []byte("two"), 0600)).To(Succeed())
		b, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(b).NotTo(Equal(a))
		Expect(os.Chmod(p, 0700)).To(Succeed())
		c, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(c).NotTo(Equal(b))
		Expect(os.Remove(p)).To(Succeed())
		d, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(d).NotTo(Equal(c))
	})
	It("rejects symlinks rather than following them", func() {
		if runtime.GOOS == "windows" {
			Skip("creating symlinks requires Windows privileges")
		}
		Expect(os.Symlink("/tmp", filepath.Join(root, "link"))).To(Succeed())
		_, err := inventory(root, "")
		Expect(err).To(HaveOccurred())
	})
	It("rejects a local replacement outside the capture", func() {
		Expect(os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/a\n\ngo 1.26\n\nreplace example.com/b => ../b\n"), 0600)).To(Succeed())
		Expect(checkReplacements(root)).NotTo(Succeed())
	})
})
