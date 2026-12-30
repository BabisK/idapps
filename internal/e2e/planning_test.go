package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("sealed planning", func() {
	var root, repo, cache, base, head string
	var inv Invocation
	var write func(string, string)
	var plan func(SelectionRequest) (Plan, error)
	var addApp func(string)
	var commit func(string) string
	BeforeEach(func() {
		_, file, _, _ := runtime.Caller(0)
		repo = filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
		root = GinkgoT().TempDir()
		copyManagedSupport(repo, root)
		for _, f := range []string{"go.mod", "go.sum", "catalogue/metadata.json", "catalogue/aws/app.json", "internal/e2e/catalogue_suite.go"} {
			data, e := os.ReadFile(filepath.Join(repo, f))
			Expect(e).NotTo(HaveOccurred())
			dest := filepath.Join(root, f)
			Expect(os.MkdirAll(filepath.Dir(dest), 0755)).To(Succeed())
			Expect(os.WriteFile(dest, data, 0644)).To(Succeed())
		}
		write = func(p, s string) {
			dest := filepath.Join(root, p)
			Expect(os.MkdirAll(filepath.Dir(dest), 0755)).To(Succeed())
			Expect(os.WriteFile(dest, []byte(s), 0644)).To(Succeed())
		}
		write("main.go", "package main\nfunc main(){}\n")
		write("e2e/catalogue/aws/suite_test.go", `package awstest
import("testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T){e2e.RunCatalogueSuite(t,"suite")}
var _ = Describe("behavior",Label("app:aws"),func(){It("works",func(){})})`)
		gitFixture(root, "init", "-q")
		gitFixture(root, "add", ".")
		gitFixture(root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
		rev := func() string {
			cmd := exec.Command("git", "-C", root, "rev-parse", "HEAD")
			b, e := cmd.Output()
			Expect(e).NotTo(HaveOccurred())
			return strings.TrimSpace(string(b))
		}
		base = rev()
		write("docs/note.md", "documentation")
		gitFixture(root, "add", ".")
		gitFixture(root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "docs")
		head = rev()
		b, e := exec.Command("go", "env", "GOMODCACHE").Output()
		Expect(e).NotTo(HaveOccurred())
		cache = strings.TrimSpace(string(b))
		commit = func(message string) string {
			gitFixture(root, "add", "-A")
			gitFixture(root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", message)
			out, e := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
			Expect(e).NotTo(HaveOccurred())
			return strings.TrimSpace(string(out))
		}
		addApp = func(name string) {
			data, e := os.ReadFile(filepath.Join(root, "catalogue/aws/app.json"))
			Expect(e).NotTo(HaveOccurred())
			write("catalogue/"+name+"/app.json", string(data))
			suite, e := os.ReadFile(filepath.Join(root, "e2e/catalogue/aws/suite_test.go"))
			Expect(e).NotTo(HaveOccurred())
			write("e2e/catalogue/"+name+"/suite_test.go", strings.ReplaceAll(string(suite), "app:aws", "app:"+name))
		}
		inv = Invocation{Kind: InvocationLocal, Nonce: "0123456789abcdef0123456789abcdef"}
		plan = func(request SelectionRequest) (Plan, error) {
			return PlanCandidate(context.Background(), root, cache, 3*time.Minute, inv, request)
		}
	})
	It("seals the scoped union of a divergent pull request", func() {
		addApp("newapp")
		branchBase := commit("add app")
		gitFixture(root, "checkout", "-qb", "other")
		write("docs/other.md", "other")
		other := commit("other branch")
		gitFixture(root, "checkout", "-q", "-")
		data, e := os.ReadFile(filepath.Join(root, "catalogue/aws/app.json"))
		Expect(e).NotTo(HaveOccurred())
		write("catalogue/aws/app.json", string(data)+"\n")
		write("e2e/catalogue/newapp/fixture", "seed")
		candidate := commit("app changes")
		p, e := plan(SelectionRequest{Mode: "pr", Base: other, Head: candidate})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.Selection.Kind).To(Equal(SelectionAffected))
		Expect(*p.Selection.BaseRevision).To(Equal(branchBase))
		Expect(p.SelectedApps).To(Equal([]string{"aws", "newapp"}))
	})
	It("omits a removed app after valid deletion", func() {
		addApp("newapp")
		previous := commit("add app")
		Expect(os.RemoveAll(filepath.Join(root, "catalogue/newapp"))).To(Succeed())
		Expect(os.RemoveAll(filepath.Join(root, "e2e/catalogue/newapp"))).To(Succeed())
		candidate := commit("delete app")
		p, e := plan(SelectionRequest{Mode: "push", Base: previous, Head: candidate})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.Selection.Kind).To(Equal(SelectionEmpty))
		Expect(p.SelectedApps).To(BeEmpty())
	})
	It("selects only the surviving identity after an app rename", func() {
		addApp("newapp")
		previous := commit("add app")
		Expect(os.Rename(filepath.Join(root, "catalogue/newapp"), filepath.Join(root, "catalogue/renamed"))).To(Succeed())
		Expect(os.Rename(filepath.Join(root, "e2e/catalogue/newapp"), filepath.Join(root, "e2e/catalogue/renamed"))).To(Succeed())
		data, e := os.ReadFile(filepath.Join(root, "e2e/catalogue/renamed/suite_test.go"))
		Expect(e).NotTo(HaveOccurred())
		write("e2e/catalogue/renamed/suite_test.go", strings.ReplaceAll(string(data), "app:newapp", "app:renamed"))
		candidate := commit("rename app")
		p, e := plan(SelectionRequest{Mode: "push", Base: previous, Head: candidate})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.Selection.Kind).To(Equal(SelectionAffected))
		Expect(p.SelectedApps).To(Equal([]string{"renamed"}))
	})
	It("selects shared changes across the current inventory", func() {
		addApp("newapp")
		previous := commit("add app")
		write("docs/helper.go", "package helper\n")
		gitFixture(root, "add", ".")
		gitFixture(root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "shared")
		out, e := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		Expect(e).NotTo(HaveOccurred())
		p, e := plan(SelectionRequest{Mode: "push", Base: previous, Head: strings.TrimSpace(string(out))})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.Selection.Kind).To(Equal(SelectionAll))
		Expect(p.SelectedApps).To(Equal([]string{"aws", "newapp"}))
	})
	It("seals fallback all for an unavailable comparison", func() {
		p, e := plan(SelectionRequest{Mode: "push", Base: strings.Repeat("f", 40), Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.Selection.Kind).To(Equal(SelectionFallbackAll))
		Expect(p.SelectedApps).To(Equal([]string{"aws"}))
	})
	It("seals fallback all for local candidate changes", func() {
		write("local-input", "dirty")
		p, e := plan(SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.Selection.Kind).To(Equal(SelectionFallbackAll))
		Expect(p.SelectedApps).To(Equal([]string{"aws"}))
	})
	It("discovers a newly added app without a selector edit", func() {
		data, e := os.ReadFile(filepath.Join(root, "catalogue/aws/app.json"))
		Expect(e).NotTo(HaveOccurred())
		write("catalogue/newapp/app.json", string(data))
		write("e2e/catalogue/newapp/suite_test.go", `package newapptest
import("testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T){e2e.RunCatalogueSuite(t,"suite")}
var _ = Describe("behavior",Label("app:newapp"),func(){It("works",func(){})})`)
		gitFixture(root, "add", ".")
		gitFixture(root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "addition")
		out, e := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		Expect(e).NotTo(HaveOccurred())
		p, e := plan(SelectionRequest{Mode: "push", Base: head, Head: strings.TrimSpace(string(out))})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.Selection.Kind).To(Equal(SelectionAffected))
		Expect(p.SelectedApps).To(Equal([]string{"newapp"}))
	})
	It("seals a validated documentation-only empty plan", func() {
		p, e := plan(SelectionRequest{Mode: "push", Base: base, Head: head})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.Selection.Kind).To(Equal(SelectionEmpty))
		Expect(p.SelectedApps).To(BeEmpty())
		Expect(p.Candidate.Revision).To(Equal(head))
	})
	It("seals an explicit manual app", func() {
		p, e := plan(SelectionRequest{Mode: "manual-app", App: "aws"})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
		Expect(p.SelectedApps).To(Equal([]string{"aws"}))
	})
	It("emits fresh identities through consecutive command invocations", func() {
		run := func() Plan {
			cmd := exec.Command("go", "run", "./tools/catalogue-plan", "-root", root, "-event", "manual-all", "-module-cache", cache, "-timeout", "3m")
			cmd.Dir = repo
			output, e := cmd.Output()
			Expect(e).NotTo(HaveOccurred())
			p, e := DecodePlan(output)
			Expect(e).NotTo(HaveOccurred())
			Expect(VerifyPlan(p)).To(Succeed())
			return p
		}
		first, second := run(), run()
		Expect(first.Invocation.Nonce).NotTo(Equal(second.Invocation.Nonce))
		Expect(first.Candidate).To(Equal(second.Candidate))
		Expect(first.PlanID).NotTo(Equal(second.PlanID))
	})
	It("emits no plan when suite coverage is invalid", func() {
		Expect(os.Remove(filepath.Join(root, "e2e/catalogue/aws/suite_test.go"))).To(Succeed())
		p, e := plan(SelectionRequest{Mode: "manual-all"})
		Expect(e).To(HaveOccurred())
		Expect(p).To(Equal(Plan{}))
	})
	It("emits no plan when the captured launcher cannot build", func() {
		write("main.go", "package main\nfunc main(){ missing() }\n")
		p, e := plan(SelectionRequest{Mode: "manual-all"})
		Expect(e).To(MatchError(ContainSubstring("build candidate")))
		Expect(p).To(Equal(Plan{}))
	})
	It("uses the explicitly supplied cache despite a different empty ambient cache", func() {
		GinkgoT().Setenv("GOMODCACHE", GinkgoT().TempDir())
		p, e := plan(SelectionRequest{Mode: "manual-all"})
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
	})
	It("rejects captured content drift after discovery", func() {
		check := func(ctx context.Context, captured string, timeout time.Duration, cache string) ([]Coverage, error) {
			c, e := checkCatalogueCoverage(ctx, captured, timeout, cache)
			if e == nil {
				e = os.WriteFile(filepath.Join(captured, "docs/note.md"), []byte("capture changed"), 0644)
			}
			return c, e
		}
		p, e := planCandidateWithCoverage(context.Background(), root, cache, 3*time.Minute, inv, SelectionRequest{Mode: "manual-all"}, check)
		Expect(e).To(MatchError(ContainSubstring("captured checkout changed")))
		Expect(p).To(Equal(Plan{}))
	})
	It("expires the overall planner deadline inside coverage", func() {
		caller, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		reached := false
		check := func(ctx context.Context, _ string, _ time.Duration, _ string) ([]Coverage, error) {
			reached = true
			<-ctx.Done()
			return nil, ctx.Err()
		}
		start := time.Now()
		p, e := planCandidateWithCoverage(caller, root, cache, 20*time.Second, inv, SelectionRequest{Mode: "manual-all"}, check)
		Expect(reached).To(BeTrue())
		Expect(e).To(MatchError(ContainSubstring("deadline exceeded")))
		Expect(time.Since(start)).To(BeNumerically("<", 45*time.Second))
		Expect(p).To(Equal(Plan{}))
	})
	It("preserves cancellation during final source inspection", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		check := func(ctx context.Context, captured string, timeout time.Duration, cache string) ([]Coverage, error) {
			c, e := checkCatalogueCoverage(ctx, captured, timeout, cache)
			cancel()
			return c, e
		}
		p, e := planCandidateWithCoverage(ctx, root, cache, 3*time.Minute, inv, SelectionRequest{Mode: "manual-all"}, check)
		Expect(errors.Is(e, context.Canceled)).To(BeTrue())
		Expect(p).To(Equal(Plan{}))
	})
	It("keeps using the resolved cache if its alias is retargeted", func() {
		alias := filepath.Join(GinkgoT().TempDir(), "cache")
		createCoverageSymlink(cache, alias)
		empty := GinkgoT().TempDir()
		check := func(ctx context.Context, captured string, timeout time.Duration, physical string) ([]Coverage, error) {
			Expect(os.Remove(alias)).To(Succeed())
			createCoverageSymlink(empty, alias)
			Expect(physical).To(Equal(cache))
			return checkCatalogueCoverage(ctx, captured, timeout, physical)
		}
		p, e := planCandidateWithCoverage(context.Background(), root, alias, 3*time.Minute, inv, SelectionRequest{Mode: "manual-all"}, check)
		Expect(e).NotTo(HaveOccurred())
		Expect(VerifyPlan(p)).To(Succeed())
	})
	It("rejects source drift after captured coverage", func() {
		check := func(ctx context.Context, captured string, timeout time.Duration, cache string) ([]Coverage, error) {
			c, e := checkCatalogueCoverage(ctx, captured, timeout, cache)
			if e == nil {
				write("docs/note.md", "changed during planning")
			}
			return c, e
		}
		p, e := planCandidateWithCoverage(context.Background(), root, cache, 3*time.Minute, inv, SelectionRequest{Mode: "manual-all"}, check)
		Expect(e).To(MatchError(ContainSubstring("checkout changed during planning")))
		Expect(p).To(Equal(Plan{}))
	})
})
