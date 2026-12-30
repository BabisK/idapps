package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("sealed runner preparation boundaries", func() {
	var opt RunOptions
	BeforeEach(func() {
		GinkgoT().Setenv("IDAPPS_CATALOGUE_E2E", "1")
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		opt = RunOptions{Root: "/missing-candidate", ModuleCache: GinkgoT().TempDir(), Reports: filepath.Join(GinkgoT().TempDir(), "reports"), All: true, OptIn: true, Plan: &p, Expected: p.Invocation, Timeout: time.Second, AppTimeout: time.Second, CleanupTimeout: time.Second}
	})
	It("rejects a stale expected invocation before source preparation", func() {
		opt.Expected.Attempt++
		_, err := RunCatalogue(context.Background(), opt)
		Expect(err).To(MatchError(ContainSubstring("current invocation")))
	})
	It("rejects unselected apps without engine access", func() {
		opt.All = false
		opt.App = "beta"
		_, err := RunCatalogue(context.Background(), opt)
		Expect(err).To(MatchError(ContainSubstring("not selected")))
	})
	It("rejects a tampered seal", func() {
		opt.Plan.Candidate.ContentSHA256 = strings.Repeat("f", 64)
		_, err := RunCatalogue(context.Background(), opt)
		Expect(err).To(MatchError(ContainSubstring("plan ID")))
	})
	It("rejects failed prerequisites before preparation", func() {
		opt.Plan.PlanID = ""
		opt.Plan.Prerequisites.Build = failedOutcome(DiagnosticBuild, "build failed")
		p, err := SealPlan(*opt.Plan)
		Expect(err).NotTo(HaveOccurred())
		opt.Plan = &p
		_, err = RunCatalogue(context.Background(), opt)
		Expect(err).To(MatchError(ContainSubstring("prerequisites")))
	})
	It("requires external output and refuses an existing plan output", func() {
		root := GinkgoT().TempDir()
		_, err := externalReportPath(root, filepath.Join(root, "reports"))
		Expect(err).To(MatchError(ContainSubstring("outside checkout")))
		path := filepath.Join(GinkgoT().TempDir(), "reports")
		Expect(os.WriteFile(path+".plan.json", []byte("old"), 0600)).To(Succeed())
		_, err = externalReportPath(root, path)
		Expect(err).To(MatchError(ContainSubstring("already exists")))
	})
	It("detects changes to retained inputs and executable bytes independently", func() {
		root := GinkgoT().TempDir()
		binary := filepath.Join(GinkgoT().TempDir(), "idapps")
		Expect(os.WriteFile(filepath.Join(root, "input"), []byte("candidate"), 0600)).To(Succeed())
		Expect(os.WriteFile(binary, []byte("binary"), 0700)).To(Succeed())
		hash, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		c := Checkout{Root: root, Binary: binary, Candidate: Candidate{ContentSHA256: hash}, Build: &BuildProvenance{BinarySHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("binary")))}}
		Expect(c.verifyInputs(context.Background())).To(Succeed())
		Expect(os.WriteFile(binary, []byte("other"), 0700)).To(Succeed())
		Expect(c.verifyInputs(context.Background())).To(MatchError(ContainSubstring("binary changed")))
		Expect(os.WriteFile(filepath.Join(root, "input"), []byte("drift"), 0600)).To(Succeed())
		Expect(c.verifyInputs(context.Background())).To(MatchError(ContainSubstring("candidate changed")))
	})
})

var _ = Describe("synthetic scoped catalogue execution", Ordered, func() {
	var root, cache, toolsRoot string
	var mu sync.Mutex
	var acquisitions []string
	var removed int
	var cancelDuringCleanup context.CancelFunc
	var run func(string, bool) (RunResult, error)
	BeforeAll(func() {
		if runtime.GOOS != "linux" {
			Skip("initial managed runtime is Linux")
		}
		_, file, _, _ := runtime.Caller(0)
		repo := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
		root = GinkgoT().TempDir()
		copyManagedSupport(repo, root)
		write := func(path string, data []byte) {
			dest := filepath.Join(root, path)
			Expect(os.MkdirAll(filepath.Dir(dest), 0755)).To(Succeed())
			Expect(os.WriteFile(dest, data, 0644)).To(Succeed())
		}
		for _, p := range []string{"go.mod", "go.sum", "catalogue/metadata.json", "tools/catalogue-run/main.go", "tools/catalogue-gate/main.go"} {
			data, err := os.ReadFile(filepath.Join(repo, p))
			Expect(err).NotTo(HaveOccurred())
			write(p, data)
		}
		descriptor, err := os.ReadFile(filepath.Join(repo, "catalogue/aws/app.json"))
		Expect(err).NotTo(HaveOccurred())
		for _, app := range []string{"alpha", "beta"} {
			write("catalogue/"+app+"/app.json", descriptor)
			suite := strings.ReplaceAll(syntheticManagedSuite, "APP", app)
			write("e2e/catalogue/"+app+"/suite_test.go", []byte(suite))
		}
		write("main.go", []byte(syntheticManagedLauncher))
		gitFixture(root, "init", "-q")
		gitFixture(root, "add", ".")
		gitFixture(root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "test: synthetic candidate")
		out, err := exec.Command("go", "env", "GOMODCACHE").Output()
		Expect(err).NotTo(HaveOccurred())
		cache = strings.TrimSpace(string(out))
		toolsRoot = GinkgoT().TempDir()
		for _, tool := range []string{"catalogue-run", "catalogue-gate"} {
			cmd := exec.Command("go", "build", "-o", filepath.Join(toolsRoot, tool), "./tools/"+tool)
			cmd.Dir = root
			out, err := cmd.CombinedOutput()
			Expect(err).NotTo(HaveOccurred(), string(out))
		}
		dir, err := os.MkdirTemp("", "idapps-fake-engine-")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(os.RemoveAll, dir)
		socket := filepath.Join(dir, "docker.sock")
		listener, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			switch {
			case r.URL.Path == "/info":
				fmt.Fprint(w, `{"ID":"synthetic-engine"}`)
			case r.URL.Path == "/version":
				fmt.Fprint(w, `{"Version":"synthetic-1"}`)
			case r.URL.Path == "/images/create":
				fmt.Fprint(w, `{"status":"ok"}`)
			case strings.HasPrefix(r.URL.Path, "/images/"):
				fmt.Fprint(w, `{"Id":"sha256:`+strings.Repeat("a", 64)+`"}`)
			case r.URL.Path == "/containers/create":
				var body struct{ Env []string }
				_ = json.NewDecoder(r.Body).Decode(&body)
				acquisitions = append(acquisitions, strings.Join(body.Env, ","))
				fmt.Fprint(w, `{"Id":"owned-synthetic"}`)
			case strings.HasSuffix(r.URL.Path, "/json"):
				fmt.Fprint(w, `{"Id":"owned-synthetic","Image":"sha256:`+strings.Repeat("a", 64)+`","NetworkSettings":{"Ports":{"8080/tcp":[{"HostIp":"127.0.0.1","HostPort":"12345"}]}}}`)
			case strings.HasSuffix(r.URL.Path, "/logs"):
				fmt.Fprint(w, "fixture logs")
			case r.Method == http.MethodDelete:
				removed++
				if cancelDuringCleanup != nil {
					cancelDuringCleanup()
				}
				w.WriteHeader(204)
			default:
				fmt.Fprint(w, `{}`)
			}
		})}
		go srv.Serve(listener)
		DeferCleanup(srv.Close)
		GinkgoT().Setenv("DOCKER_HOST", "unix://"+socket)
		GinkgoT().Setenv("DOCKER_CONTEXT", "")
		GinkgoT().Setenv("IDAPPS_CATALOGUE_E2E", "1")
		run = func(app string, all bool) (RunResult, error) {
			return RunCatalogue(context.Background(), RunOptions{Root: root, ModuleCache: cache, Reports: filepath.Join(GinkgoT().TempDir(), "reports"), App: app, All: all, OptIn: true, Timeout: 5 * time.Minute, AppTimeout: time.Minute, CleanupTimeout: time.Second})
		}
	})
	BeforeEach(func() { mu.Lock(); acquisitions = nil; removed = 0; cancelDuringCleanup = nil; mu.Unlock() })
	It("runs only the selected app freshly through local and existing-plan commands, then rejects replay", func() {
		first, err := run("alpha", false)
		Expect(err).NotTo(HaveOccurred())
		Expect(first.Results).To(HaveLen(1))
		Expect(first.Results[0].App).To(Equal("alpha"))
		Expect(*first.Results[0].Processes[0].ExitCode).To(Equal(7))
		mu.Lock()
		seen := append([]string{}, acquisitions...)
		deletes := removed
		mu.Unlock()
		Expect(strings.Join(seen, " ")).NotTo(ContainSubstring("beta"))
		Expect(deletes).To(BeNumerically(">=", 1))
		reports := filepath.Join(GinkgoT().TempDir(), "reports")
		cmd := exec.Command(filepath.Join(toolsRoot, "catalogue-run"), "-root", root, "-module-cache", cache, "-reports", reports, "-plan", first.Reports+".plan.json", "-app", "alpha", "-nonce", first.Plan.Invocation.Nonce)
		out, err := cmd.CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), string(out))
		data, err := os.ReadFile(filepath.Join(reports, "alpha.json"))
		Expect(err).NotTo(HaveOccurred())
		result, err := DecodeResult(data)
		Expect(err).NotTo(HaveOccurred())
		Expect(BindResult(first.Plan, result)).To(Succeed())
		gate := func(nonce, status string) error {
			cmd := exec.Command(filepath.Join(toolsRoot, "catalogue-gate"), "-plan", first.Reports+".plan.json", "-reports", reports, "-nonce", nonce, "-planner-status", "passed", "-execution-status", status)
			out, err := cmd.CombinedOutput()
			if err != nil {
				return fmt.Errorf("%w: %s", err, out)
			}
			return nil
		}
		Expect(gate(first.Plan.Invocation.Nonce, "passed")).To(Succeed())
		Expect(gate(strings.Repeat("f", 32), "passed")).To(HaveOccurred())
		Expect(gate(first.Plan.Invocation.Nonce, "cancelled")).To(HaveOccurred())
		second, err := run("alpha", false)
		Expect(err).NotTo(HaveOccurred())
		Expect(second.Plan.Invocation).NotTo(Equal(first.Plan.Invocation))
	})
	It("delegates the canonical Go command without starting another app's callbacks", func() {
		cmd := exec.Command("go", "test", "-count=1", "./e2e/catalogue/alpha", "-args", "-ginkgo.label-filter=app:alpha", "-ginkgo.fail-on-empty")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), string(out))
		mu.Lock()
		seen := strings.Join(acquisitions, " ")
		mu.Unlock()
		Expect(seen).To(ContainSubstring("alpha"))
		Expect(seen).NotTo(ContainSubstring("beta"))
	})
	It("cannot pass when the caller cancels during the final cleanup", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		mu.Lock()
		cancelDuringCleanup = cancel
		mu.Unlock()
		result, err := RunCatalogue(ctx, RunOptions{Root: root, ModuleCache: cache, Reports: filepath.Join(GinkgoT().TempDir(), "reports"), App: "alpha", OptIn: true, Timeout: 5 * time.Minute, AppTimeout: time.Minute, CleanupTimeout: time.Second})
		Expect(err).To(HaveOccurred())
		Expect(result.Results).To(HaveLen(1))
		Expect(result.Results[0].Job.Status).To(Equal(StatusFailed))
		Expect(result.Results[0].Cleanup.Status).To(Equal(StatusPassed))
	})
	It("reports each selected app independently after an assertion failure or child death", func() {
		mode := filepath.Join(root, "e2e/catalogue/alpha/mode")
		Expect(os.WriteFile(mode, []byte("fail"), 0600)).To(Succeed())
		result, err := run("", true)
		Expect(err).To(HaveOccurred())
		Expect(result.Results).To(HaveLen(2))
		Expect(result.Results[0].Job.Status).To(Equal(StatusFailed))
		Expect(result.Results[1].Job.Status).To(Equal(StatusPassed))
		Expect(result.Results[0].Cleanup.Status).To(Equal(StatusPassed))
		Expect(os.WriteFile(mode, []byte("crash"), 0600)).To(Succeed())
		result, err = run("alpha", false)
		Expect(err).To(HaveOccurred())
		Expect(result.Results).To(HaveLen(1))
		Expect(result.Results[0].Job.Status).To(Equal(StatusFailed))
		Expect(result.Results[0].Cleanup.Status).To(Equal(StatusPassed))
		mu.Lock()
		deletes := removed
		mu.Unlock()
		Expect(deletes).To(BeNumerically(">=", 1))
	})
})

const syntheticManagedSuite = `package apptest
import("context";"os";"testing";"time";"github.com/eumorphon/idapps/internal/e2e";. "github.com/onsi/ginkgo/v2";. "github.com/onsi/gomega")
func TestCatalogueE2E(t *testing.T){e2e.RunCatalogueSuite(t,"synthetic")}
var _=Describe("APP behavior",Label("app:APP"),func(){
 It("executes observable work",func(){
  s,err:=e2e.CurrentSuite();Expect(err).NotTo(HaveOccurred())
  _,err=s.StartFixture(context.Background(),e2e.FixtureSpec{Name:"db",Image:"docker.io/library/alpine@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",Port:"8080",Env:[]string{"APP"},Timeout:time.Second,Seed:func(ctx context.Context,_ string,_ map[string][]byte)error{return nil},Ready:func(ctx context.Context,endpoint string)error{Expect(endpoint).To(Equal("127.0.0.1:12345"));return nil}});Expect(err).NotTo(HaveOccurred())
  mode,_:=os.ReadFile("mode");if string(mode)=="crash"{os.Exit(9)}
  p,err:=s.Invoke(context.Background(),e2e.InvocationOptions{Args:[]string{"work"},Timeout:time.Second});Expect(err).NotTo(HaveOccurred());Expect(*p.ExitCode).To(Equal(7));Expect(p.Stdout).To(Equal("APP work"))
  Expect(string(mode)).NotTo(Equal("fail"))
 })
})`

const syntheticManagedLauncher = `package main
import("os";"strings";"syscall")
func main(){
 fd,err:=syscall.Socket(syscall.AF_UNIX,syscall.SOCK_STREAM,0);if err!=nil{os.Exit(8)}
 defer syscall.Close(fd)
 if err=syscall.Connect(fd,&syscall.SockaddrUnix{Name:strings.TrimPrefix(os.Getenv("DOCKER_HOST"),"unix://")});err!=nil{os.Exit(8)}
 request:="POST /containers/create HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\nContent-Length: 23\r\nConnection: close\r\n\r\n{\"Image\":\"candidate:1\"}"
 if _,err=syscall.Write(fd,[]byte(request));err!=nil{os.Exit(8)}
 reply:=make([]byte,4096);n,err:=syscall.Read(fd,reply);if err!=nil||!strings.HasPrefix(string(reply[:n]),"HTTP/1.1 200"){os.Exit(8)}
 os.Stdout.WriteString(strings.Join(os.Args[1:]," "));os.Exit(7)
}`
