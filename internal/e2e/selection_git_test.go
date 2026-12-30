package e2e

import (
	"context"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var _ = Describe("Git change evidence", func() {
	It("parses both rename and copy paths including unusual names", func() {
		p, e := parseGitPaths([]byte("R100\x00old\nname\x00new\x00C75\x00source\x00copy\x00"))
		Expect(e).NotTo(HaveOccurred())
		Expect(p).To(Equal([]string{"old\nname", "new", "source", "copy"}))
	})
	DescribeTable("rejects malformed status streams", func(input string) { _, e := parseGitPaths([]byte(input)); Expect(e).To(HaveOccurred()) }, Entry("truncated path", "M\x00file"), Entry("incomplete rename", "R100\x00one\x00"), Entry("unknown status", "X\x00file\x00"), Entry("invalid score", "Cabc\x00x\x00y\x00"), Entry("rename score above 100", "R101\x00x\x00y\x00"), Entry("copy score above 100", "C999999\x00x\x00y\x00"))
})

var _ = Describe("comparison history and local changes", func() {
	var root, original, base, head string
	var run func(...string) string
	var write func(string, string)
	BeforeEach(func() {
		root = GinkgoT().TempDir()
		run = func(args ...string) string {
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.com")
			b, e := cmd.CombinedOutput()
			Expect(e).NotTo(HaveOccurred(), string(b))
			return strings.TrimSpace(string(b))
		}
		write = func(p, s string) {
			f := filepath.Join(root, p)
			Expect(os.MkdirAll(filepath.Dir(f), 0755)).To(Succeed())
			Expect(os.WriteFile(f, []byte(s), 0644)).To(Succeed())
		}
		run("init", "-q")
		run("config", "core.autocrlf", "false")
		write(".gitignore", "ignored\n")
		write("catalogue/postgres/app.json", "old\n")
		run("add", ".")
		run("commit", "-qm", "base")
		original = run("rev-parse", "HEAD")
		run("checkout", "-qb", "feature")
		write("catalogue/postgres/app.json", "new\n")
		run("add", ".")
		run("commit", "-qm", "descriptor")
		write("e2e/catalogue/psql/fixture", "fixture")
		run("add", ".")
		run("commit", "-qm", "suite")
		head = run("rev-parse", "HEAD")
		run("checkout", "-qb", "other", original)
		write("docs/other.md", "other")
		run("add", ".")
		run("commit", "-qm", "other")
		base = run("rev-parse", "HEAD")
		run("checkout", "-q", "feature")
	})
	It("uses the merge base across divergent multi-commit history", func() {
		req, paths, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "pr", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).To(BeEmpty())
		Expect(req.Base).To(Equal(original))
		_, apps, e := SelectApps([]string{"postgres", "psql"}, req, paths, why)
		Expect(e).NotTo(HaveOccurred())
		Expect(apps).To(Equal([]string{"postgres", "psql"}))
	})
	It("compares complete multi-commit push trees", func() {
		req, paths, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: original, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).To(BeEmpty())
		_, apps, e := SelectApps([]string{"postgres", "psql"}, req, paths, why)
		Expect(e).NotTo(HaveOccurred())
		Expect(apps).To(Equal([]string{"postgres", "psql"}))
	})
	It("falls back for ignored input", func() {
		write("ignored", "content")
		_, _, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "pr", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("falls back for untracked input", func() {
		write("untracked", "content")
		_, _, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "pr", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("falls back for staged input", func() {
		write("catalogue/postgres/app.json", "staged\n")
		run("add", ".")
		_, _, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "pr", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("falls back for an event head mismatch", func() {
		_, _, why, e := CompareChanges(context.Background(), root, original, SelectionRequest{Mode: "pr", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("falls back for a zero revision", func() {
		_, _, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: strings.Repeat("0", 40), Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("falls back for missing revisions", func() {
		_, _, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "pr"})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("returns cancellation as an error", func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, _, _, e := CompareChanges(ctx, root, head, SelectionRequest{Mode: "pr", Base: base, Head: head})
		Expect(e).To(MatchError(context.Canceled))
	})
})

var _ = Describe("conservative Git comparisons", func() {
	var root, base, head string
	var run func(...string) string
	BeforeEach(func() {
		root = GinkgoT().TempDir()
		run = func(args ...string) string {
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.com")
			b, e := cmd.CombinedOutput()
			Expect(e).NotTo(HaveOccurred(), string(b))
			return strings.TrimSpace(string(b))
		}
		run("init", "-q")
		run("config", "core.autocrlf", "false")
		Expect(os.MkdirAll(filepath.Join(root, "catalogue/old"), 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(root, "catalogue/old/app.json"), []byte("unchanged content\n"), 0644)).To(Succeed())
		run("add", ".")
		run("commit", "-qm", "base")
		base = run("rev-parse", "HEAD")
		Expect(os.MkdirAll(filepath.Join(root, "catalogue/new"), 0755)).To(Succeed())
		run("mv", "catalogue/old/app.json", "catalogue/new/app.json")
		Expect(os.Remove(filepath.Join(root, "catalogue/old"))).To(Succeed())
		run("commit", "-qm", "rename")
		head = run("rev-parse", "HEAD")
	})
	It("includes both paths of an actual rename", func() {
		_, paths, why, err := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).To(BeEmpty())
		Expect(paths).To(ConsistOf("catalogue/old/app.json", "catalogue/new/app.json"))
	})
	It("selects only the destination owner of an actual copy", func() {
		run("checkout", "-q", "--detach", base)
		Expect(os.MkdirAll(filepath.Join(root, "catalogue/new"), 0755)).To(Succeed())
		data, err := os.ReadFile(filepath.Join(root, "catalogue/old/app.json"))
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(root, "catalogue/new/app.json"), data, 0644)).To(Succeed())
		run("add", ".")
		run("commit", "-qm", "copy")
		copied := run("rev-parse", "HEAD")
		req, paths, why, err := CompareChanges(context.Background(), root, copied, SelectionRequest{Mode: "push", Base: base, Head: copied})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).To(BeEmpty())
		Expect(paths).To(ConsistOf("catalogue/new/app.json"))
		_, apps, err := SelectApps([]string{"old", "new"}, req, paths, why)
		Expect(err).NotTo(HaveOccurred())
		Expect(apps).To(Equal([]string{"new"}))
	})
	It("falls back when a comparison revision is unavailable", func() {
		_, _, why, err := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: strings.Repeat("f", 40), Head: head})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	DescribeTable("falls back for hidden index entries", func(flag string) {
		run("update-index", flag, "catalogue/new/app.json")
		Expect(os.WriteFile(filepath.Join(root, "catalogue/new/app.json"), []byte("hidden"), 0644)).To(Succeed())
		_, _, why, err := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).To(ContainSubstring("index"))
	}, Entry("assume unchanged", "--assume-unchanged"), Entry("skip worktree", "--skip-worktree"))
	It("detects executable mode changes even when repository config disables them", func() {
		if runtime.GOOS == "windows" {
			Skip("Windows os.Chmod cannot set Unix executable bits")
		}
		run("config", "core.fileMode", "false")
		Expect(os.Chmod(filepath.Join(root, "catalogue/new/app.json"), 0755)).To(Succeed())
		_, _, why, err := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("detects raw bytes hidden by Git line-ending normalization", func() {
		run("config", "core.autocrlf", "true")
		Expect(os.WriteFile(filepath.Join(root, "catalogue/new/app.json"), []byte("unchanged content\r\n"), 0644)).To(Succeed())
		_, _, why, err := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).To(ContainSubstring("bytes"))
	})
	It("does not execute configured clean filters", func() {
		marker := filepath.Join(GinkgoT().TempDir(), "sentinel")
		run("config", "filter.hostile.clean", "touch "+marker)
		Expect(os.WriteFile(filepath.Join(root, ".gitattributes"), []byte("* filter=hostile\n"), 0644)).To(Succeed())
		_, _, why, err := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).To(ContainSubstring("filter"))
		_, err = os.Stat(marker)
		Expect(os.IsNotExist(err)).To(BeTrue())
	})
	It("does not execute worktree-configured clean filters after a tracked file timestamp changes", func() {
		Expect(os.WriteFile(filepath.Join(root, ".gitattributes"), []byte("catalogue/new/app.json filter=hostile\n"), 0644)).To(Succeed())
		run("add", ".gitattributes")
		run("commit", "-qm", "add attributes")
		head = run("rev-parse", "HEAD")
		marker := filepath.Join(GinkgoT().TempDir(), "sentinel")
		run("config", "extensions.worktreeConfig", "true")
		run("config", "--worktree", "filter.hostile.clean", "touch "+marker)
		file := filepath.Join(root, "catalogue/new/app.json")
		modified := time.Now().Add(2 * time.Minute)
		Expect(os.Chtimes(file, modified, modified)).To(Succeed())
		_, _, why, err := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).To(ContainSubstring("filter"))
		_, err = os.Stat(marker)
		Expect(os.IsNotExist(err)).To(BeTrue())
	})
	It("ignores grafts when calculating ancestry", func() {
		graft := filepath.Join(root, ".git", "info", "grafts")
		Expect(os.WriteFile(graft, []byte(head+"\n"), 0644)).To(Succeed())
		req, _, why, err := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "pr", Base: base, Head: head})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).To(BeEmpty())
		Expect(req.Base).To(Equal(base))
	})
	It("falls back for multiple merge bases", func() {
		tree := run("rev-parse", base+"^{tree}")
		a := run("commit-tree", tree, "-p", base, "-m", "branch a")
		b := run("commit-tree", tree, "-p", base, "-m", "branch b")
		first := run("commit-tree", tree, "-p", a, "-p", b, "-m", "merge one")
		second := run("commit-tree", tree, "-p", b, "-p", a, "-m", "merge two")
		run("checkout", "-q", "--detach", first)
		_, _, why, err := CompareChanges(context.Background(), root, first, SelectionRequest{Mode: "pr", Base: second, Head: first})
		Expect(err).NotTo(HaveOccurred())
		Expect(why).To(ContainSubstring("ambiguous"))
	})
	It("detects case-colliding untracked files despite ignoreCase configuration", func() {
		source := filepath.Join(root, "catalogue/new/app.json")
		extra := filepath.Join(root, "catalogue/new/APP.json")
		if _, e := os.Stat(extra); e == nil {
			Skip("filesystem does not distinguish case")
		}
		Expect(os.WriteFile(extra, []byte("different"), 0644)).To(Succeed())
		a, e := os.Stat(source)
		Expect(e).NotTo(HaveOccurred())
		b, e := os.Stat(extra)
		Expect(e).NotTo(HaveOccurred())
		if os.SameFile(a, b) {
			Skip("filesystem does not distinguish case")
		}
		run("config", "core.ignoreCase", "true")
		_, _, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("falls back for nonempty nested Git metadata", func() {
		p := filepath.Join(root, "docs/.git/input")
		Expect(os.MkdirAll(filepath.Dir(p), 0755)).To(Succeed())
		Expect(os.WriteFile(p, []byte("hidden"), 0644)).To(Succeed())
		_, _, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).NotTo(BeEmpty())
	})
	It("does not lazily fetch missing promisor objects", func() {
		if runtime.GOOS == "windows" {
			Skip("sentinel transport uses a shell script")
		}
		blob := run("rev-parse", base+"^{tree}")
		Expect(os.Remove(filepath.Join(root, ".git/objects", blob[:2], blob[2:]))).To(Succeed())
		marker := filepath.Join(GinkgoT().TempDir(), "transport")
		script := filepath.Join(GinkgoT().TempDir(), "transport.sh")
		Expect(os.WriteFile(script, []byte("#!/bin/sh\ntouch "+marker+"\nexit 1\n"), 0755)).To(Succeed())
		run("config", "extensions.partialClone", "origin")
		run("config", "remote.origin.promisor", "true")
		run("config", "remote.origin.partialclonefilter", "blob:none")
		run("config", "remote.origin.url", "ext::"+script)
		run("config", "protocol.ext.allow", "always")
		_, _, why, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).To(ContainSubstring("comparison unavailable"))
		_, e = os.Stat(marker)
		Expect(os.IsNotExist(e)).To(BeTrue())
	})
	It("falls back for a shallow repository", func() {
		dest := filepath.Join(GinkgoT().TempDir(), "shallow")
		cmd := exec.Command("git", "clone", "-q", "--depth=1", "file://"+root, dest)
		b, e := cmd.CombinedOutput()
		Expect(e).NotTo(HaveOccurred(), string(b))
		_, _, why, e := CompareChanges(context.Background(), dest, head, SelectionRequest{Mode: "pr", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(why).To(ContainSubstring("shallow"))
	})
})

var _ = Describe("descriptor byte changes", func() {
	DescribeTable("selects and seals its owner from a real comparison", func(content string) {
		root := GinkgoT().TempDir()
		run := func(args ...string) string {
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.com")
			b, e := cmd.CombinedOutput()
			Expect(e).NotTo(HaveOccurred(), string(b))
			return strings.TrimSpace(string(b))
		}
		run("init", "-q")
		dir := filepath.Join(root, "catalogue", "postgres")
		Expect(os.MkdirAll(dir, 0755)).To(Succeed())
		file := filepath.Join(dir, "app.json")
		Expect(os.WriteFile(file, []byte(`{"image":{"tag":"1"},"environment":{"A":"1"}}`), 0644)).To(Succeed())
		run("add", ".")
		run("commit", "-qm", "base")
		base := run("rev-parse", "HEAD")
		Expect(os.WriteFile(file, []byte(content), 0644)).To(Succeed())
		run("add", ".")
		run("commit", "-qm", "edit")
		head := run("rev-parse", "HEAD")
		req, paths, reason, e := CompareChanges(context.Background(), root, head, SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		selection, apps, e := SelectApps([]string{"postgres", "psql"}, req, paths, reason)
		Expect(e).NotTo(HaveOccurred())
		Expect(selection.Kind).To(Equal(SelectionAffected))
		Expect(apps).To(Equal([]string{"postgres"}))
		passed := Outcome{Status: StatusPassed, Diagnostics: []Diagnostic{}}
		p, e := SealPlan(Plan{Version: Version, Invocation: Invocation{Kind: InvocationLocal, Nonce: "0123456789abcdef0123456789abcdef"}, Candidate: Candidate{Revision: head, ContentSHA256: strings.Repeat("a", 64)}, Selection: selection, SelectedApps: apps, Prerequisites: Prerequisites{Discovery: passed, Inventory: passed, Validation: passed, Compilation: passed, Build: passed}})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
	}, Entry("format only", "{\n  \"image\": {\"tag\":\"1\"}, \"environment\": {\"A\":\"1\"}\n}"), Entry("environment", `{"image":{"tag":"1"},"environment":{"A":"2"}}`), Entry("image tag", `{"image":{"tag":"2"},"environment":{"A":"1"}}`), Entry("image digest", `{"image":{"tag":"1","digest":"sha256:abc"},"environment":{"A":"1"}}`))
})
