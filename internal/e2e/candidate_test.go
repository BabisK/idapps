package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("checkout inventory", func() {
	var root string
	BeforeEach(func() { var err error; root, err = os.MkdirTemp("", "inventory-"); Expect(err).NotTo(HaveOccurred()) })
	AfterEach(func() { Expect(os.RemoveAll(root)).To(Succeed()) })
	It("honors cancellation before inventory traversal and file reads", func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := inventoryContext(ctx, root, "")
		Expect(err).To(MatchError(context.Canceled))
		p := filepath.Join(root, "input")
		Expect(os.WriteFile(p, []byte("content"), 0600)).To(Succeed())
		_, err = readFileContext(ctx, p)
		Expect(err).To(MatchError(context.Canceled))
	})
	It("prioritizes cancellation over opening a missing file", func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := readFileContext(ctx, filepath.Join(root, "missing"))
		Expect(err).To(MatchError(context.Canceled))
	})
	It("streams file contents in bounded chunks and stops after cancellation", func() {
		p := filepath.Join(root, "large")
		Expect(os.WriteFile(p, bytes.Repeat([]byte("x"), 256*1024), 0600)).To(Succeed())
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		writer := &cancelAfterWrite{cancel: cancel}
		n, err := streamFileContext(ctx, p, writer)
		Expect(err).To(MatchError(context.Canceled))
		Expect(n).To(Equal(int64(32 * 1024)))
		Expect(writer.max).To(Equal(32 * 1024))
	})
	It("includes ignored and untracked content and deletion", func() {
		p := filepath.Join(root, "ignored")
		Expect(os.WriteFile(p, []byte("one"), 0600)).To(Succeed())
		a, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(p, []byte("two"), 0600)).To(Succeed())
		b, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(b).NotTo(Equal(a))
		Expect(os.Remove(p)).To(Succeed())
		c, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(c).NotTo(Equal(b))
	})
	It("includes changes to Unix executable bits", func() {
		if runtime.GOOS == "windows" {
			Skip("Windows os.Chmod cannot set Unix executable bits")
		}
		p := filepath.Join(root, "executable")
		Expect(os.WriteFile(p, []byte("content"), 0600)).To(Succeed())
		before, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Chmod(p, 0700)).To(Succeed())
		after, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(after).NotTo(Equal(before))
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

var _ = Describe("candidate build mutation guards", func() {
	DescribeTable("rejects changed build inputs without build provenance", func(change string) {
		root, cache := candidateFixture()
		started := make(chan string, 1)
		release := make(chan struct{})
		defer close(release)
		type result struct {
			c   *Checkout
			err error
		}
		done := make(chan result, 1)
		go func() {
			c, err := captureWithBuild(context.Background(), root, cache, func(cmd *exec.Cmd) error { started <- cmd.Dir; <-release; return nil })
			done <- result{c, err}
		}()
		var snapshot string
		Eventually(started, time.Second).Should(Receive(&snapshot))
		switch change {
		case "source":
			Expect(os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main(){println(1)}\n"), 0600)).To(Succeed())
		case "snapshot":
			Expect(os.WriteFile(filepath.Join(snapshot, "main.go"), []byte("package main\nfunc main(){println(2)}\n"), 0600)).To(Succeed())
		case "head":
			gitFixture(root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-qm", "new head")
		}
		release <- struct{}{}
		var got result
		Eventually(done, 5*time.Second).Should(Receive(&got))
		if got.c != nil {
			defer got.c.Close()
		}
		Expect(got.err).To(HaveOccurred())
		Expect(got.err.Error()).To(ContainSubstring("changed during capture or build"))
		Expect(got.c.Build).To(BeNil())
	}, Entry("checkout source", "source"), Entry("captured source", "snapshot"), Entry("HEAD", "head"))
	It("rejects an unavailable pinned toolchain", func() {
		root, cache := candidateFixture()
		Expect(os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.invalid/test\n\ngo 1.1.0\n"), 0600)).To(Succeed())
		c, err := Capture(context.Background(), root, cache)
		if c != nil {
			defer c.Close()
		}
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("requires Go"))
		Expect(c.Build).To(BeNil())
	})
	It("fails offline for an unavailable dependency in an empty cache", func() {
		root, cache := candidateFixture()
		mod := "module example.invalid/test\n\ngo " + strings.TrimPrefix(runtime.Version(), "go") + "\n\nrequire example.invalid/missing v1.0.0\n"
		Expect(os.WriteFile(filepath.Join(root, "go.mod"), []byte(mod), 0600)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nimport _ \"example.invalid/missing\"\nfunc main(){}\n"), 0600)).To(Succeed())
		c, err := Capture(context.Background(), root, cache)
		if c != nil {
			defer c.Close()
		}
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("build candidate"))
		Expect(c.Build).To(BeNil())
		entries, e := os.ReadDir(cache)
		Expect(e).NotTo(HaveOccurred())
		Expect(entries).To(BeEmpty())
	})
})

func gitFixture(root string, args ...string) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	b, err := cmd.CombinedOutput()
	Expect(err).NotTo(HaveOccurred(), string(b))
}
func candidateFixture() (string, string) {
	base := GinkgoT().TempDir()
	root := filepath.Join(base, "checkout")
	cache := filepath.Join(base, "cache")
	Expect(os.Mkdir(root, 0700)).To(Succeed())
	Expect(os.Mkdir(cache, 0700)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.invalid/test\n\ngo "+strings.TrimPrefix(runtime.Version(), "go")+"\n"), 0600)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main(){}\n"), 0600)).To(Succeed())
	gitFixture(root, "init", "-q")
	gitFixture(root, "add", ".")
	gitFixture(root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "initial")
	return root, cache
}

type cancelAfterWrite struct {
	cancel context.CancelFunc
	max    int
}

func (w *cancelAfterWrite) Write(p []byte) (int, error) {
	w.max = max(w.max, len(p))
	w.cancel()
	return len(p), nil
}
