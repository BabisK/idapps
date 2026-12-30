package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("offline catalogue coverage", func() {
	var root, repo, suite string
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
	})
	writeSuite := func(label string) {
		source := `package awstest
import ("os"; "testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T) { e2e.RunCatalogueSuite(t,"suite") }
var _ = Describe("behavior", ` + label + `, func() { BeforeEach(func() { _ = os.WriteFile(os.Getenv("SENTINEL"), []byte("ran"), 0600) }); It("works", func(){}) })
`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
	}
	It("uses the pinned Go executable when PATH contains a hostile compiler", func() {
		writeSuite(`Label("app:aws")`)
		dir := GinkgoT().TempDir()
		marker := filepath.Join(dir, "invoked")
		fake := filepath.Join(dir, "go")
		Expect(os.WriteFile(fake, []byte("#!/bin/sh\ntouch "+marker+"\nexit 1\n"), 0755)).To(Succeed())
		GinkgoT().Setenv("PATH", dir)
		result, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(HaveLen(1))
		_, err = os.Stat(marker)
		Expect(os.IsNotExist(err)).To(BeTrue())
	})
	It("accepts a checkout reached through a symlink", func() {
		writeSuite(`Label("app:aws")`)
		alias := filepath.Join(GinkgoT().TempDir(), "checkout")
		createCoverageSymlink(root, alias)
		results, err := CheckCatalogueCoverage(context.Background(), alias, time.Minute)
		Expect(err).NotTo(HaveOccurred())
		Expect(results).To(HaveLen(1))
		Expect(results[0].App).To(Equal("aws"))
		Expect(results[0].Scenarios).To(Equal([]string{"behavior works"}))
	})
	It("rejects a direct RunSpecs bootstrap without the canonical marker", func() {
		source := `package awstest
import("testing"; . "github.com/onsi/ginkgo/v2"; . "github.com/onsi/gomega")
func TestCatalogueE2E(t *testing.T){RegisterFailHandler(Fail); RunSpecs(t,"suite")}
var _ = Describe("behavior",Label("app:aws"),func(){It("works",func(){})})`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("missing canonical bootstrap marker")))
	})
	It("checks report size limits", func() {
		path := filepath.Join(root, "report")
		const max = 16 * 1024 * 1024
		Expect(os.WriteFile(path, make([]byte, max), 0600)).To(Succeed())
		data, err := ReadEvidenceFile(context.Background(), path)
		Expect(err).NotTo(HaveOccurred())
		Expect(data).To(HaveLen(max))
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		Expect(err).NotTo(HaveOccurred())
		_, err = f.Write([]byte{0})
		Expect(err).NotTo(HaveOccurred())
		Expect(f.Close()).To(Succeed())
		_, err = ReadEvidenceFile(context.Background(), path)
		Expect(err).To(MatchError(ContainSubstring("exceeds size limit")))
	})
	It("rejects symlinked reports", func() {
		path := filepath.Join(root, "report")
		Expect(os.WriteFile(path, []byte("report"), 0600)).To(Succeed())
		alias := filepath.Join(root, "report-link")
		createCoverageSymlink(path, alias)
		_, err := ReadEvidenceFile(context.Background(), alias)
		Expect(err).To(MatchError(ContainSubstring("not a regular file")))
	})
	It("compiles every app before any discovery and discovers both after repair", func() {
		sentinel := filepath.Join(root, "discovery-started")
		GinkgoT().Setenv("DISCOVERY_SENTINEL", sentinel)
		descriptor := filepath.Join(root, "catalogue/etcd/app.json")
		Expect(os.MkdirAll(filepath.Dir(descriptor), 0755)).To(Succeed())
		data, err := os.ReadFile(filepath.Join(repo, "catalogue/etcd/app.json"))
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(descriptor, data, 0644)).To(Succeed())
		aws := `package awstest
import("os"; "testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T){_ = os.WriteFile(os.Getenv("DISCOVERY_SENTINEL"),[]byte("started"),0600); e2e.RunCatalogueSuite(t,"suite")}
var _ = Describe("behavior",Label("app:aws"),func(){It("works",func(){})})`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(aws), 0644)).To(Succeed())
		etcd := filepath.Join(root, "e2e/catalogue/etcd")
		Expect(os.MkdirAll(etcd, 0755)).To(Succeed())
		testfile := filepath.Join(etcd, "suite_test.go")
		Expect(os.WriteFile(testfile, []byte("package invalid\nthis is invalid"), 0644)).To(Succeed())
		_, err = CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("etcd compilation")))
		Expect(sentinel).NotTo(BeAnExistingFile())
		fixed := `package etcdtest
import("testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T){e2e.RunCatalogueSuite(t,"suite")}
var _ = Describe("behavior",Label("app:etcd"),func(){It("works",func(){})})`
		Expect(os.WriteFile(testfile, []byte(fixed), 0644)).To(Succeed())
		results, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).NotTo(HaveOccurred())
		Expect(results).To(HaveLen(2))
		Expect(results[0].App).To(Equal("aws"))
		Expect(results[1].App).To(Equal("etcd"))
		Expect(results[0].Scenarios).To(Equal([]string{"behavior works"}))
		Expect(results[1].Scenarios).To(Equal([]string{"behavior works"}))
		Expect(sentinel).To(BeAnExistingFile())
	})

	It("rejects missing and orphan suites deterministically", func() {
		Expect(os.Remove(suite)).To(Succeed())
		Expect(os.Mkdir(filepath.Join(root, "e2e/catalogue/orphan"), 0755)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("missing suite aws")))
		Expect(err.Error()).To(ContainSubstring("orphan suite orphan"))
	})
	It("rejects wrong app labels", func() {
		writeSuite(`Label("app:other")`)
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("invalid app labels")))
	})
	It("rejects compilation failures", func() {
		Expect(os.WriteFile(filepath.Join(suite, "bad_test.go"), []byte("package broken\nthis is invalid"), 0644)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("compilation")))
	})
	DescribeTable("rejects hidden or incorrectly scoped scenarios", func(source, diagnostic string) {
		source = `package awstest
import ("testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T) { e2e.RunCatalogueSuite(t,"suite") }
` + source
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring(diagnostic)))
	},
		Entry("leaf-only label", `var _ = Describe("behavior", func(){ It("works", Label("app:aws"), func(){}) })`, "invalid app labels"),
		Entry("conflicting identities", `var _ = Describe("behavior", Label("app:aws", "app:other"), func(){ It("works", func(){}) })`, "invalid app labels"),
		Entry("focus", `var _ = FDescribe("behavior", Label("app:aws"), func(){ It("works", func(){}) })`, "focused"),
		Entry("pending", `var _ = Describe("behavior", Label("app:aws"), func(){ PIt("works", func(){}) })`, "pending"),
		Entry("structurally skipped", `var _ = XDescribe("behavior", Label("app:aws"), func(){ It("works", func(){}) })`, "pending"),
		Entry("empty suite", `var _ = Describe("behavior", Label("app:aws"), func(){})`, "no It scenarios"),
	)
	It("accepts repeated identical inherited identities", func() {
		writeSuite(`Label("app:aws", "app:aws", "descriptive")`)
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).NotTo(HaveOccurred())
	})
	It("rejects a package without the bootstrap", func() {
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte("package awstest\nimport \"testing\"\nfunc TestOther(t *testing.T) {}\n"), 0644)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("missing report")))
	})
	It("reports bounded compilation timeout", func() {
		writeSuite(`Label("app:aws")`)
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Nanosecond)
		Expect(err).To(MatchError(ContainSubstring("deadline exceeded")))
	})
	It("validates the catalogue before compilation", func() {
		Expect(os.WriteFile(filepath.Join(root, "catalogue/metadata.json"), []byte("{}"), 0644)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("catalogue validation")))
	})

	It("allows nested testdata while rejecting nested packages", func() {
		writeSuite(`Label("app:aws")`)
		data := filepath.Join(suite, "testdata", "seed")
		Expect(os.MkdirAll(data, 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(data, "fixture.go"), []byte("fixture data"), 0644)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).NotTo(HaveOccurred())
		nested := filepath.Join(suite, "nested")
		Expect(os.Mkdir(nested, 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(nested, "suite_test.go"), []byte("package nested"), 0644)).To(Succeed())
		_, err = CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("nested suite package")))
	})

	DescribeTable("rejects invalid discovery reports", func(report, diagnostic string) {
		source := `package awstest
import ("os"; "strings"; "testing"; _ "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T) { for _,arg:=range os.Args { if strings.HasPrefix(arg,"-ginkgo.json-report=") { _ = os.WriteFile(strings.TrimPrefix(arg,"-ginkgo.json-report="), []byte(` + "`" + report + "`" + `),0600) } } }
`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring(diagnostic)))
	}, Entry("malformed", "{", "invalid report"), Entry("empty", "[]", "invalid report"), Entry("multiple", "[{},{}]", "invalid report"), Entry("mismatched path", "[{}]", "suite path mismatch"))

	It("rejects a suite file at the catalogue package root", func() {
		Expect(os.WriteFile(filepath.Join(root, "e2e/catalogue/suite_test.go"), []byte("package catalogue"), 0644)).To(Succeed())
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("orphan suite file")))
	})
	It("rejects a symlinked suite parent", func() {
		Expect(os.RemoveAll(filepath.Join(root, "e2e/catalogue"))).To(Succeed())
		createCoverageSymlink(root, filepath.Join(root, "e2e/catalogue"))
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("symlink suite root")))
	})
	It("bounds interrupted subprocesses", func() {
		if runtime.GOOS == "windows" {
			Skip("requires a POSIX shell")
		}
		start := time.Now()
		_, err := coverageCommand(context.Background(), 50*time.Millisecond, root, cleanCoverageEnv(), "sh", "-c", "sleep 10 & wait")
		Expect(err).To(MatchError(ContainSubstring("deadline exceeded")))
		Expect(time.Since(start)).To(BeNumerically("<", 3*time.Second))
	})

	It("orders diagnostics for multiple invalid scenarios deterministically", func() {
		source := `package awstest
import("testing"; "github.com/eumorphon/idapps/internal/e2e"; . "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T){e2e.RunCatalogueSuite(t,"suite")}
var _ = Describe("zeta", Label("app:other"), func(){It("bad",func(){})})
var _ = Describe("alpha", Label("app:other"), func(){It("bad",func(){})})`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
		var previous string
		for i := 0; i < 4; i++ {
			_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
			Expect(err).To(HaveOccurred())
			if i > 0 {
				Expect(err.Error()).To(Equal(previous))
			}
			previous = err.Error()
		}
		Expect(strings.Index(previous, "alpha bad")).To(BeNumerically("<", strings.Index(previous, "zeta bad")))
	})
	It("does not route private dependencies to VCS", func() {
		if runtime.GOOS == "windows" {
			Skip("fake VCS executable requires POSIX shell")
		}
		mod := filepath.Join(root, "go.mod")
		f, err := os.OpenFile(mod, os.O_APPEND|os.O_WRONLY, 0)
		Expect(err).NotTo(HaveOccurred())
		_, err = f.WriteString("\nrequire github.com/idapps-offline-regression/uncached v1.0.0\n")
		Expect(err).NotTo(HaveOccurred())
		Expect(f.Close()).To(Succeed())
		sums, err := os.OpenFile(filepath.Join(root, "go.sum"), os.O_APPEND|os.O_WRONLY, 0)
		Expect(err).NotTo(HaveOccurred())
		_, err = sums.WriteString("\ngithub.com/idapps-offline-regression/uncached v1.0.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\ngithub.com/idapps-offline-regression/uncached v1.0.0/go.mod h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n")
		Expect(err).NotTo(HaveOccurred())
		Expect(sums.Close()).To(Succeed())
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte("package awstest\nimport _ \"github.com/idapps-offline-regression/uncached\"\n"), 0644)).To(Succeed())
		bin := filepath.Join(root, "bin")
		Expect(os.Mkdir(bin, 0755)).To(Succeed())
		sentinel := filepath.Join(root, "git-called")
		Expect(os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\ntouch \"$VCS_SENTINEL\"\nexit 1\n"), 0755)).To(Succeed())
		GinkgoT().Setenv("VCS_SENTINEL", sentinel)
		GinkgoT().Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		GinkgoT().Setenv("GOPRIVATE", "github.com/idapps-offline-regression/*")
		GinkgoT().Setenv("GONOPROXY", "github.com/idapps-offline-regression/*")
		control := exec.Command("go", "test", "-mod=readonly", "-c", "-o", filepath.Join(root, "control"), "./e2e/catalogue/aws")
		control.Dir = root
		control.Env = append(cleanCoverageEnv(), "GOPRIVATE=github.com/idapps-offline-regression/*", "GONOPROXY=github.com/idapps-offline-regression/*")
		_, err = control.CombinedOutput()
		Expect(err).To(HaveOccurred())
		Expect(sentinel).To(BeAnExistingFile())
		Expect(os.Remove(sentinel)).To(Succeed())
		_, err = CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("module lookup disabled by GOPROXY=off"))
		Expect(sentinel).NotTo(BeAnExistingFile())
	})
	It("rejects a nonregular discovery report without blocking", func() {
		if runtime.GOOS == "windows" {
			Skip("FIFO requires a POSIX host")
		}
		source := `package awstest
import("os"; "os/exec"; "strings"; "testing"; _ "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T){for _,a:=range os.Args {if strings.HasPrefix(a,"-ginkgo.json-report="){_ = exec.Command("mkfifo",strings.TrimPrefix(a,"-ginkgo.json-report=")).Run()}}}`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
		start := time.Now()
		_, err := CheckCatalogueCoverage(context.Background(), root, time.Minute)
		Expect(err).To(MatchError(ContainSubstring("not a regular file")))
		Expect(time.Since(start)).To(BeNumerically("<", 30*time.Second))
	})
	DescribeTable("stops a hanging discovery after compilation", func(cancelParent bool) {
		sentinel := filepath.Join(root, "discovery-started")
		GinkgoT().Setenv("DISCOVERY_SENTINEL", sentinel)
		source := `package awstest
import("os"; "testing"; "time"; _ "github.com/onsi/ginkgo/v2")
func TestCatalogueE2E(t *testing.T){_ = os.WriteFile(os.Getenv("DISCOVERY_SENTINEL"),[]byte("started"),0600); time.Sleep(time.Minute)}`
		Expect(os.WriteFile(filepath.Join(suite, "suite_test.go"), []byte(source), 0644)).To(Succeed())
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		timeout := 15 * time.Second
		if cancelParent {
			timeout = time.Minute
		}
		go func() { _, err := CheckCatalogueCoverage(ctx, root, timeout); done <- err }()
		Eventually(sentinel, 12*time.Second, 50*time.Millisecond).Should(BeAnExistingFile())
		if cancelParent {
			cancel()
		}
		var err error
		Eventually(done, 20*time.Second).Should(Receive(&err))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("discovery"))
		if cancelParent {
			Expect(err.Error()).To(ContainSubstring("canceled"))
		} else {
			Expect(err.Error()).To(ContainSubstring("deadline exceeded"))
		}
	}, Entry("phase timeout", false), Entry("parent cancellation", true))

})

// createCoverageSymlink skips setup only where Windows denies creating symlinks.
func createCoverageSymlink(target, link string) {
	err := os.Symlink(target, link)
	if err != nil && runtime.GOOS == "windows" && (os.IsPermission(err) || errors.Is(err, syscall.Errno(1314)) || errors.Is(err, syscall.Errno(50)) || errors.Is(err, syscall.Errno(1))) {
		Skip("symlink creation unavailable: " + err.Error())
	}
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
}
