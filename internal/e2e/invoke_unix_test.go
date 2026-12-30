//go:build linux

package e2e

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/eumorphon/idapps/internal/update"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eumorphon/idapps/internal/engine"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("bounded launcher invocation", func() {
	It("preserves independent streams and nonzero status", func() {
		dir, err := os.MkdirTemp("", "invoke-")
		Expect(err).NotTo(HaveOccurred())
		defer os.RemoveAll(dir)
		binary := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(binary, []byte("#!/bin/sh\nread x\nprintf '%s' \"$x\"\nprintf error >&2\nexit 7\n"), 0700)).To(Succeed())
		state := newTestIsolation(dir)
		c := Checkout{Binary: binary, temporary: dir}
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: time.Second, Args: []string{"space argument"}, Stdin: []byte("input\n")})
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Stdout).To(Equal("input"))
		Expect(p.Stderr).To(Equal("error"))
		Expect(*p.ExitCode).To(Equal(7))
		Expect(p.Argv).To(Equal([]string{"idapps", "space argument"}))
	})
	It("returns partial output on timeout and redacts supplied secrets", func() {
		dir, err := os.MkdirTemp("", "timeout-")
		Expect(err).NotTo(HaveOccurred())
		defer os.RemoveAll(dir)
		binary := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(binary, []byte("#!/bin/sh\nprintf '%s' \"$TOKEN\"\nexec sleep 5\n"), 0700)).To(Succeed())
		c := Checkout{Binary: binary, temporary: dir}
		state := newTestIsolation(dir)
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: 100 * time.Millisecond, Env: map[string]string{"TOKEN": "sensitive-value"}, Redact: []string{"sensitive-value"}})
		Expect(err).To(MatchError(context.DeadlineExceeded))
		Expect(p.Stdout).To(Equal("[REDACTED]"))
		Expect(p.ExitCode).To(BeNil())
	})
	It("rejects an override of isolated Docker configuration", func() {
		dir, err := os.MkdirTemp("", "unsafe-env-")
		Expect(err).NotTo(HaveOccurred())
		defer os.RemoveAll(dir)
		c := Checkout{Binary: "/unused", temporary: dir}
		state := newTestIsolation(dir)
		_, _, err = c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: time.Second, Env: map[string]string{"DOCKER_HOST": "tcp://remote"}})
		Expect(err).To(HaveOccurred())
	})

})

// renovate: catalogue-image
const kubectlImage = "alpine/kubectl:1.38.0"

var _ = Describe("captured launcher", Ordered, ContinueOnFailure, func() {
	var root, revision, editedHash, personal, personalHash, socket, work, moduleCache string
	var checkout *Checkout
	var state *Isolation
	var generation *GenerationProvenance
	var ctx context.Context
	var creates chan map[string]any
	var stdinBytes chan string
	var blockInspect, foreignService atomic.Bool
	var removedContainer atomic.Bool
	var inspectStarted, releaseInspect chan struct{}
	var releaseInspectOnce sync.Once
	BeforeAll(func() {
		original, err := filepath.Abs("../..")
		Expect(err).NotTo(HaveOccurred())
		cacheBytes, err := exec.Command("go", "env", "GOMODCACHE").Output()
		Expect(err).NotTo(HaveOccurred())
		moduleCache = strings.TrimSpace(string(cacheBytes))
		fixture := GinkgoT().TempDir()
		root = filepath.Join(fixture, "checkout")
		_, err = inventory(original, root)
		Expect(err).NotTo(HaveOccurred())
		runGit := func(args ...string) string {
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + fixture, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
			out, e := cmd.CombinedOutput()
			Expect(e).NotTo(HaveOccurred(), string(out))
			return strings.TrimSpace(string(out))
		}
		runGit("init", "-q")
		runGit("add", "-f", ".")
		runGit("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "fixture")
		revision = runGit("rev-parse", "HEAD")
		originalHash, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		mainPath := filepath.Join(root, "main.go")
		f, err := os.OpenFile(mainPath, os.O_APPEND|os.O_WRONLY, 0)
		Expect(err).NotTo(HaveOccurred())
		_, err = f.WriteString("\nfunc init() { println(\"candidate-source-marker\") }\n")
		Expect(err).NotTo(HaveOccurred())
		Expect(f.Close()).To(Succeed())
		descriptor := filepath.Join(root, "catalogue", "redis-cli", "app.json")
		b, err := os.ReadFile(descriptor)
		Expect(err).NotTo(HaveOccurred())
		var config map[string]any
		Expect(json.Unmarshal(b, &config)).To(Succeed())
		config["image"].(map[string]any)["tag"] = "local-candidate1"
		config["environment"] = map[string]string{"CANDIDATE_SETTING": "changed"}
		b, err = json.Marshal(config)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(descriptor, b, 0600)).To(Succeed())
		beforeUntracked, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(root, "untracked-candidate"), []byte("untracked"), 0600)).To(Succeed())
		afterUntracked, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(afterUntracked).NotTo(Equal(beforeUntracked))
		ignore, err := os.OpenFile(filepath.Join(root, ".gitignore"), os.O_APPEND|os.O_WRONLY, 0)
		Expect(err).NotTo(HaveOccurred())
		_, err = ignore.WriteString("\nignored-candidate\n")
		Expect(err).NotTo(HaveOccurred())
		Expect(ignore.Close()).To(Succeed())
		beforeIgnored, err := inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(root, "ignored-candidate"), []byte("ignored"), 0600)).To(Succeed())
		editedHash, err = inventory(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(editedHash).NotTo(Equal(originalHash))
		Expect(editedHash).NotTo(Equal(beforeIgnored))
		runGit("check-ignore", "ignored-candidate")
		personal = filepath.Join(fixture, "personal")
		dockerConfig := filepath.Join(personal, ".docker")
		meta := filepath.Join(dockerConfig, "contexts", "meta", "fake")
		Expect(os.MkdirAll(meta, 0700)).To(Succeed())
		socket = filepath.Join(fixture, "fake.sock")
		data, _ := json.Marshal(map[string]any{"Name": "selected", "Endpoints": map[string]any{"docker": map[string]string{"Host": "unix://" + socket}}})
		Expect(os.WriteFile(filepath.Join(meta, "meta.json"), data, 0600)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(personal, "sentinel"), []byte("untouched"), 0600)).To(Succeed())
		personalHash, err = inventory(personal, "")
		Expect(err).NotTo(HaveOccurred())
		GinkgoT().Setenv("GOFLAGS", "-overlay=/nonexistent/hostile.json")
		GinkgoT().Setenv("GOWORK", "/nonexistent/go.work")
		GinkgoT().Setenv("GOENV", "/nonexistent/go.env")
		GinkgoT().Setenv("HOME", personal)
		GinkgoT().Setenv("DOCKER_HOST", "tcp://remote.invalid:2375")
		GinkgoT().Setenv("DOCKER_CONTEXT", "selected")
		GinkgoT().Setenv("DOCKER_CONFIG", dockerConfig)
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 2*time.Minute)
		DeferCleanup(cancel)
		checkout, err = Capture(ctx, root, moduleCache)
		if checkout != nil {
			DeferCleanup(checkout.Close)
		}
		Expect(err).NotTo(HaveOccurred())
		state, err = NewIsolation()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(state.Close)
		generation, err = checkout.Activate(ctx, state.Paths, "0.0.0")
		Expect(err).NotTo(HaveOccurred())
		listener, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		creates = make(chan map[string]any, 1)
		stdinBytes = make(chan string, 3)
		stdinDone := make(chan struct{})
		var stdinOnce sync.Once

		inspectStarted = make(chan struct{})
		releaseInspect = make(chan struct{})
		DeferCleanup(func() { releaseInspectOnce.Do(func() { close(releaseInspect) }) })
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/_ping":
				w.Header().Set("API-Version", "1.47")
				w.Header().Set("OSType", "linux")
			case strings.HasSuffix(r.URL.Path, "/info"):
				io.WriteString(w, `{"ID":"engine-id","OSType":"linux"}`)
			case strings.Contains(r.URL.Path, "/images/"):
				io.WriteString(w, `{"Id":"sha256:tag-image"}`)
			case strings.HasSuffix(r.URL.Path, "/containers/create"):
				var body map[string]any
				json.NewDecoder(r.Body).Decode(&body)
				select {
				case creates <- body:
				case <-r.Context().Done():
					return
				}
				io.WriteString(w, `{"Id":"fake-id1"}`)
			case strings.HasSuffix(r.URL.Path, "/containers/redis/json") && foreignService.Load():
				io.WriteString(w, `{"Id":"foreign-id","Config":{"Labels":{}},"State":{"Running":true}}`)
			case strings.HasSuffix(r.URL.Path, "/containers/fake-id1/json"):
				if blockInspect.Load() {
					close(inspectStarted)
					<-releaseInspect
				}
				io.WriteString(w, `{"Id":"fake-id1","Image":"sha256:actual-image1"}`)
			case strings.HasSuffix(r.URL.Path, "/attach"):
				conn, rw, e := w.(http.Hijacker).Hijack()
				if e != nil {
					return
				}
				defer conn.Close()
				fmt.Fprint(rw, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
				rw.Flush()
				if r.URL.Query().Get("stdout") == "1" {
					conn.Write([]byte{1, 0, 0, 0, 0, 0, 0, 2, 'o', 'k'})
				} else {
					select {
					case <-stdinDone:
					default:
						b := make([]byte, 5)
						n, _ := io.ReadFull(rw, b)
						stdinBytes <- string(b[:n])
						stdinOnce.Do(func() { close(stdinDone) })
					}
				}
			case strings.HasSuffix(r.URL.Path, "/wait"):
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
				<-stdinDone
				io.WriteString(w, `{"StatusCode":0}`)
			case strings.HasSuffix(r.URL.Path, "/start"):
				w.WriteHeader(http.StatusNoContent)
			case r.Method == "DELETE":
				if strings.HasSuffix(r.URL.Path, "/containers/fake-id1") {
					removedContainer.Store(true)
				}
				http.Error(w, "removed", http.StatusNotFound)
			default:
				http.Error(w, "unexpected", http.StatusNotFound)
			}
		})}
		go server.Serve(listener)
		DeferCleanup(server.Close)
		Expect(state.Endpoint.Host).To(Equal("unix://" + socket))
		work = filepath.Join(state.Root, "work")
		Expect(os.Mkdir(work, 0700)).To(Succeed())

	})
	AfterEach(func() {
		select {
		case <-creates:
		default:
		}
	})
	It("captures the edited checkout and executes its modified source", func() {
		Expect(checkout.Candidate.Revision).To(Equal(revision))
		Expect(checkout.Candidate.ContentSHA256).To(Equal(editedHash))
		p, _, err := checkout.Invoke(ctx, InvocationOptions{State: state, Dir: state.Root, Args: []string{"list"}, Timeout: 10 * time.Second})
		Expect(err).NotTo(HaveOccurred())
		Expect(p.ExitCode).NotTo(BeNil())
		Expect(*p.ExitCode).To(Equal(0))
		Expect(p.Stdout).NotTo(BeEmpty())
		Expect(p.Stderr).To(ContainSubstring("candidate-source-marker"))

	})
	It("activates the full catalogue with byte-for-byte archive content", func() {
		Expect(generation.Commit).To(Equal(checkout.Candidate.Revision))
		archived, err := zip.OpenReader(filepath.Join(state.Paths.Cache, generation.ArchiveSHA256+".zip"))
		Expect(err).NotTo(HaveOccurred())
		files := map[string][]byte{}
		err = filepath.WalkDir(filepath.Join(checkout.Root, "catalogue"), func(p string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() {
				return nil
			}
			rel, e := filepath.Rel(filepath.Join(checkout.Root, "catalogue"), p)
			if e != nil {
				return e
			}
			data, e := os.ReadFile(p)
			if e == nil {
				files["repo/catalogue/"+filepath.ToSlash(rel)] = data
			}
			return e
		})
		Expect(err).NotTo(HaveOccurred())
		seen := map[string][]byte{}
		for _, entry := range archived.File {
			if entry.FileInfo().IsDir() {
				continue
			}
			r, e := entry.Open()
			Expect(e).NotTo(HaveOccurred())
			content, e := io.ReadAll(r)
			r.Close()
			Expect(e).NotTo(HaveOccurred())
			seen[entry.Name] = content
		}
		archived.Close()
		Expect(seen).To(Equal(files))
		store, err := update.NewStore(state.Paths, "0.0.0")
		Expect(err).NotTo(HaveOccurred())
		catalog, _, err := store.Snapshot()
		Expect(err).NotTo(HaveOccurred())
		entries, err := os.ReadDir(filepath.Join(root, "catalogue"))
		Expect(err).NotTo(HaveOccurred())
		for _, entry := range entries {
			if entry.IsDir() {
				Expect(catalog.Apps).To(HaveKey(entry.Name()))
			}
		}

	})
	It("passes edited settings, stdin and the immutable image through Docker", func() {
		p, obs, err := checkout.Invoke(ctx, InvocationOptions{State: state, Dir: work, Args: []string{"run", "redis-cli", "space argument"}, Stdin: []byte("input"), Env: map[string]string{"FLAG": "1"}, Timeout: 10 * time.Second})
		Expect(err).NotTo(HaveOccurred())
		Expect(p.ExitCode).NotTo(BeNil())
		Expect(*p.ExitCode).To(Equal(0), p.Stderr)
		Expect(p.Stdout).To(Equal("ok"))
		Expect(obs).To(HaveLen(1))
		Expect(obs[0].ContainerID).To(Equal("fake-id1"))
		Expect(obs[0].Image.Declared).To(Equal("redis:local-candidate1"))
		Expect(*obs[0].Image.Resolved).To(Equal("sha256:actual-image1"))
		body := <-creates
		Expect(body["Image"]).To(Equal("redis:local-candidate1"))
		Expect(body["Cmd"]).To(Equal([]any{"redis-cli", "space argument"}))
		Expect(body["WorkingDir"]).To(Equal("/redis"))
		Expect(body["User"]).NotTo(BeEmpty())
		host := body["HostConfig"].(map[string]any)
		Expect(host["NetworkMode"]).To(Equal("host"))
		Expect(host["Mounts"]).NotTo(BeEmpty())
		mounts := host["Mounts"].([]any)
		Expect(mounts[0].(map[string]any)["Source"]).To(Equal(work))
		Expect(body["Env"]).To(ContainElement("CANDIDATE_SETTING=changed"))
		Eventually(stdinBytes, time.Second).Should(Receive(Equal("input")))

	})
	It("preserves another descriptor and its isolated home mount", func() {
		p, obs, err := checkout.Invoke(ctx, InvocationOptions{State: state, Dir: state.Root, Args: []string{"run", "kubectl", "version"}, Timeout: 10 * time.Second})
		Expect(err).NotTo(HaveOccurred())
		Expect(*p.ExitCode).To(Equal(0), p.Stderr)
		Expect(obs).To(HaveLen(1))
		expectedImage := kubectlImage
		if tagged, digest, pinned := strings.Cut(kubectlImage, "@"); pinned {
			expectedImage = tagged[:strings.LastIndexByte(tagged, ':')] + "@" + digest
		}
		Expect(obs[0].Image.Declared).To(Equal(expectedImage))
		body := <-creates
		Expect(body["Env"]).To(ContainElement("KUBECONFIG=/.kube/config"))
		Expect(body["Cmd"]).To(Equal([]any{"version"}))
		host := body["HostConfig"].(map[string]any)
		mounts := host["Mounts"].([]any)
		Expect(mounts[0].(map[string]any)["Source"]).To(Equal(filepath.Join(state.Root, "home", ".kube")))

	})
	It("composes a captured launcher invocation with session ownership and cleanup", func() {
		isolated, err := NewIsolation()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(isolated.Close)
		session, err := NewSession(ctx, isolated)
		Expect(err).NotTo(HaveOccurred())
		isolated.Endpoint.Host = "unix:///nonexistent-replacement-engine"
		_, err = checkout.Activate(ctx, isolated.Paths, "0.0.0")
		Expect(err).NotTo(HaveOccurred())
		sentinel := filepath.Join(isolated.Root, "foreign-sentinel")
		Expect(os.WriteFile(sentinel, []byte("untouched"), 0600)).To(Succeed())
		foreignService.Store(true)
		_, _, err = checkout.InvokeSession(ctx, session, InvocationOptions{State: isolated, Dir: isolated.Root, Args: []string{"redis", "start"}, Timeout: 10 * time.Second})
		foreignService.Store(false)
		Expect(err).To(MatchError(ContainSubstring("container collision")))
		b, err := os.ReadFile(sentinel)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal("untouched"))
		Expect(creates).To(BeEmpty())
		p, obs, err := checkout.InvokeSession(ctx, session, InvocationOptions{State: isolated, Dir: isolated.Root, Args: []string{"run", "redis-cli"}, Timeout: 10 * time.Second})
		Expect(err).NotTo(HaveOccurred())
		Expect(*p.ExitCode).To(Equal(0), p.Stderr)
		Expect(obs).To(HaveLen(1))
		Expect(obs[0].ContainerID).To(Equal("fake-id1"))
		Expect(session.containers).To(HaveKey("fake-id1"))
		Expect(session.containers["fake-id1"].anonymous).To(BeTrue())
		<-creates
		_, err = session.Cleanup(CleanupOptions{FenceTimeout: time.Second, DiagnosticTimeout: time.Second, RemovalTimeout: time.Second})
		Expect(err).NotTo(HaveOccurred())
	})
	It("retains and cleans the exact session container when inspection is cancelled", func() {
		isolated, err := NewIsolation()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(isolated.Close)
		session, err := NewSession(ctx, isolated)
		Expect(err).NotTo(HaveOccurred())
		_, err = checkout.Activate(ctx, isolated.Paths, "0.0.0")
		Expect(err).NotTo(HaveOccurred())
		blockInspect.Store(true)
		shortCtx, shortCancel := context.WithCancel(ctx)
		defer shortCancel()
		go func() { <-inspectStarted; shortCancel() }()
		started := time.Now()
		_, obs, err := checkout.InvokeSession(shortCtx, session, InvocationOptions{State: isolated, Dir: isolated.Root, Args: []string{"run", "redis-cli"}, Timeout: 5 * time.Second})
		Expect(err).To(MatchError(context.Canceled))
		Expect(time.Since(started)).To(BeNumerically("<", time.Second))
		Expect(obs).To(HaveLen(1))
		Expect(obs[0].ContainerID).To(Equal("fake-id1"))
		Expect(obs[0].Image.Resolved).To(BeNil())
		Expect(obs[0].Err).To(HaveOccurred())
		Expect(session.containers).To(HaveKey("fake-id1"))
		<-creates
		blockInspect.Store(false)
		removedContainer.Store(false)
		releaseInspectOnce.Do(func() { close(releaseInspect) })
		_, err = session.Cleanup(CleanupOptions{FenceTimeout: time.Second, DiagnosticTimeout: time.Second, RemovalTimeout: time.Second})
		Expect(err).NotTo(HaveOccurred())
		Expect(removedContainer.Load()).To(BeTrue())
	})

	It("leaves personal files untouched", func() {
		after, err := inventory(personal, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(after).To(Equal(personalHash))
	})
	It("rejects a changed executable before it can have side effects", func() {
		backup := checkout.Binary + ".original"
		Expect(os.Rename(checkout.Binary, backup)).To(Succeed())
		DeferCleanup(func() { Expect(os.Rename(backup, checkout.Binary)).To(Succeed()) })
		marker := filepath.Join(state.Root, "executed")
		Expect(os.WriteFile(checkout.Binary, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0700)).To(Succeed())
		p, _, err := checkout.Invoke(ctx, InvocationOptions{State: state, Dir: work, Timeout: time.Second})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("candidate binary changed"))
		Expect(p.ExitCode).To(BeNil())
		_, err = os.Stat(marker)
		Expect(os.IsNotExist(err)).To(BeTrue())
	})
	It("does not expose source literals in failed build diagnostics", func() {
		path := filepath.Join(root, "sensitive_build_failure.go")
		Expect(os.WriteFile(path, []byte("package main\nvar _ int = \"private-compiler-literal\"\n"), 0600)).To(Succeed())
		DeferCleanup(func() { os.Remove(path) })
		failed, err := Capture(ctx, root, moduleCache)
		if failed != nil {
			defer failed.Close()
		}
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("build candidate"))
		Expect(err.Error()).NotTo(ContainSubstring("private-compiler-literal"))
	})
})

var _ = Describe("invocation failures and work directory isolation", func() {
	It("returns a start failure with argv and no fabricated exit status", func() {
		dir := GinkgoT().TempDir()
		c := Checkout{Binary: filepath.Join(dir, "absent"), temporary: dir}
		state := newTestIsolation(dir)
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Args: []string{"argument"}, Timeout: time.Second})
		Expect(err).To(HaveOccurred())
		Expect(p.Argv).To(Equal([]string{"idapps", "argument"}))
		Expect(p.ExitCode).To(BeNil())
	})
	It("retains output when an invocation is explicitly cancelled", func() {
		dir := GinkgoT().TempDir()
		bin := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(bin, []byte("#!/bin/sh\nprintf partial\nexec sleep 5\n"), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		state := newTestIsolation(dir)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() { time.Sleep(200 * time.Millisecond); cancel() }()
		p, _, err := c.Invoke(ctx, InvocationOptions{State: state, Dir: dir, Timeout: 5 * time.Second})
		Expect(err).To(MatchError(context.Canceled))
		Expect(p.Stdout).To(Equal("partial"))
		Expect(p.ExitCode).To(BeNil())
	})
	It("rejects foreign and symlinked working directories without touching them", func() {
		dir := GinkgoT().TempDir()
		foreign := GinkgoT().TempDir()
		sentinel := filepath.Join(foreign, "sentinel")
		Expect(os.WriteFile(sentinel, []byte("untouched"), 0600)).To(Succeed())
		c := Checkout{Binary: "/unused", temporary: dir}
		state := newTestIsolation(dir)
		for _, work := range []string{foreign, filepath.Join(dir, "escape")} {
			if work != foreign {
				Expect(os.Symlink(foreign, work)).To(Succeed())
			}
			_, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: work, Timeout: time.Second})
			Expect(err).To(HaveOccurred())
		}
		b, err := os.ReadFile(sentinel)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal("untouched"))
	})
})

var _ = Describe("invocation inputs", func() {
	It("supplies the isolated home, chosen work directory and explicit environment", func() {
		dir := GinkgoT().TempDir()
		work := filepath.Join(dir, "work")
		Expect(os.Mkdir(work, 0700)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(dir, "home"), 0700)).To(Succeed())
		bin := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n%s\\n%s' \"$PWD\" \"$HOME\" \"$TOKEN\"\n"), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		state := newTestIsolation(dir)
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: work, Env: map[string]string{"TOKEN": "secret-value"}, Redact: []string{"secret-value"}, Timeout: time.Second})
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Stdout).To(Equal(work + "\n" + filepath.Join(dir, "home") + "\n[REDACTED]"))
		Expect(*p.ExitCode).To(Equal(0))
	})
	It("rejects a remote selected engine before creating isolated state", func() {
		GinkgoT().Setenv("DOCKER_CONTEXT", "")
		GinkgoT().Setenv("DOCKER_HOST", "tcp://example.invalid:2375")
		state, err := NewIsolation()
		Expect(err).To(HaveOccurred())
		Expect(state).To(BeNil())
	})
})

var _ = Describe("explicit evidence redaction", func() {
	It("matches overlapping and non-UTF-8 secrets before sanitizing, without rescanning markers", func() {
		dir := GinkgoT().TempDir()
		bin := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(bin, []byte("#!/bin/sh\ncat\n"), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		state := newTestIsolation(dir)
		input := []byte("prefix-long prefix [REDACTED] multi\nline \xffsecret")
		opts := InvocationOptions{State: state, Dir: dir, Timeout: time.Second, Stdin: input, Env: map[string]string{"FLAG": "1"}, Redact: []string{"prefix", "prefix-long", "prefix", "multi\nline", string([]byte{0xff}) + "secret", "REDACTED"}}
		p, _, err := c.Invoke(context.Background(), opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Stdout).To(Equal("[REDACTED] [REDACTED] [[REDACTED]] [REDACTED] [REDACTED]"))
		opts.Redact = []string{"prefix-long", "prefix", "REDACTED", string([]byte{0xff}) + "secret", "multi\nline"}
		again, _, err := c.Invoke(context.Background(), opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(again.Stdout).To(Equal(p.Stdout))
	})
	It("redacts designated values in operational errors", func() {
		dir := GinkgoT().TempDir()
		c := Checkout{Binary: filepath.Join(dir, "secret-path"), temporary: dir}
		state := newTestIsolation(dir)
		_, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: time.Second, Redact: []string{"secret-path"}})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).NotTo(ContainSubstring("secret-path"))
	})
})

var _ = Describe("explicit redaction boundaries", func() {
	It("keeps benign environment values observable", func() {
		dir := GinkgoT().TempDir()
		bin := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s' \"$FLAG\"\n"), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		state := newTestIsolation(dir)
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: time.Second, Env: map[string]string{"FLAG": "1"}})
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Stdout).To(Equal("1"))
	})
	It("redacts individual credentials echoed separately from multiline stdin", func() {
		dir := GinkgoT().TempDir()
		bin := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(bin, []byte("#!/bin/sh\nread first\nread second\nprintf '%s' \"$first\"\nprintf '%s' \"$second\" >&2\n"), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		state := newTestIsolation(dir)
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: time.Second, Stdin: []byte("first-credential\nsecond-credential\n"), Redact: []string{"first-credential", "second-credential"}})
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Stdout).To(Equal("[REDACTED]"))
		Expect(p.Stderr).To(Equal("[REDACTED]"))
	})
})

func newTestIsolation(dir string) *Isolation {
	for _, name := range []string{"home", "cache", "config", "data", "docker"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0700); err != nil {
			panic(err)
		}
	}
	return &Isolation{Root: dir, ownedRoot: dir, Endpoint: engine.Endpoint{Host: "unix:///unused"}}
}

var _ = Describe("bounded subprocess safety", func() {
	It("drains oversized output, reports truncation, and retains exit status", func() {
		dir := GinkgoT().TempDir()
		state := newTestIsolation(dir)
		marker := filepath.Join(dir, "drained")
		bin := filepath.Join(dir, "idapps")
		script := "#!/bin/sh\nhead -c 1100000 /dev/zero\nhead -c 1100000 /dev/zero >&2\nprintf done > " + marker + "\n"
		Expect(os.WriteFile(bin, []byte(script), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: 5 * time.Second})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("truncated"))
		Expect(p.Stdout).To(HaveSuffix("[output truncated]"))
		Expect(p.Stderr).To(HaveSuffix("[output truncated]"))
		Expect(len(p.Stdout)).To(BeNumerically("<", streamLimit+100))
		Expect(*p.ExitCode).To(Equal(0))
		Expect(marker).To(BeAnExistingFile())
	})
	It("redacts a secret that crosses the output retention boundary", func() {
		dir := GinkgoT().TempDir()
		state := newTestIsolation(dir)
		bin := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(bin, []byte("#!/bin/sh\nhead -c 1048573 /dev/zero | tr '\\000' x\nprintf private-value\n"), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: 5 * time.Second, Redact: []string{"private-value"}})
		Expect(err).To(HaveOccurred())
		Expect(p.Stdout).NotTo(ContainSubstring("private"))
		Expect(p.Stdout).To(HaveSuffix("[output truncated]"))
	})
	It("withholds a partial secret at the raw capture boundary after earlier secrets shrink", func() {
		secret := strings.Repeat("s", 5000) + "z"
		output := strings.Repeat(secret, (streamLimit+len(secret))/len(secret)+2)
		var captured cappedOutput
		captured.lookahead = len(secret)
		_, err := captured.Write([]byte(output))
		Expect(err).NotTo(HaveOccurred())
		result := captured.redacted([]string{secret})
		Expect(result).To(ContainSubstring("[REDACTED]"))
		Expect(result).NotTo(ContainSubstring(strings.Repeat("s", 100)))
		Expect(result).To(HaveSuffix("[output truncated]"))
	})
	It("redacts complete secrets even when their suffix is also a secret prefix", func() {
		secret := "aba"
		var captured cappedOutput
		captured.lookahead = len(secret)
		_, err := captured.Write([]byte(strings.Repeat(secret, (streamLimit+len(secret))/len(secret)+2)))
		Expect(err).NotTo(HaveOccurred())
		Expect(captured.redacted([]string{secret})).NotTo(ContainSubstring("ab"))
	})
	It("stops descendants on cancellation", func() {
		dir := GinkgoT().TempDir()
		state := newTestIsolation(dir)
		marker := filepath.Join(dir, "descendant")
		bin := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(bin, []byte("#!/bin/sh\n(sleep 0.5; printf unsafe > "+marker+") &\nwait\n"), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		_, _, err := c.Invoke(ctx, InvocationOptions{State: state, Dir: dir, Timeout: 2 * time.Second})
		Expect(err).To(MatchError(context.DeadlineExceeded))
		Consistently(func() bool { _, e := os.Stat(marker); return os.IsNotExist(e) }, 700*time.Millisecond, 50*time.Millisecond).Should(BeTrue())
	})
	DescribeTable("rejects symlinked isolation directories without touching the target", func(name string) {
		dir := GinkgoT().TempDir()
		state := newTestIsolation(dir)
		personal := GinkgoT().TempDir()
		sentinel := filepath.Join(personal, "sentinel")
		Expect(os.WriteFile(sentinel, []byte("safe"), 0600)).To(Succeed())
		Expect(os.Remove(filepath.Join(dir, name))).To(Succeed())
		Expect(os.Symlink(personal, filepath.Join(dir, name))).To(Succeed())
		c := Checkout{Binary: "/unused", temporary: dir}
		_, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: time.Second})
		Expect(err).To(HaveOccurred())
		b, e := os.ReadFile(sentinel)
		Expect(e).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal("safe"))
	}, Entry("home", "home"), Entry("config", "config"))
	It("passes secret arguments unchanged while redacting process evidence", func() {
		dir := GinkgoT().TempDir()
		state := newTestIsolation(dir)
		marker := filepath.Join(dir, "arg")
		bin := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s' \"$1\" > "+marker+"\n"), 0700)).To(Succeed())
		c := Checkout{Binary: bin, temporary: dir}
		p, _, err := c.Invoke(context.Background(), InvocationOptions{State: state, Dir: dir, Timeout: time.Second, Args: []string{"private-argument"}, Redact: []string{"private-argument"}})
		Expect(err).NotTo(HaveOccurred())
		b, e := os.ReadFile(marker)
		Expect(e).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal("private-argument"))
		Expect(p.Argv).To(Equal([]string{"idapps", "[REDACTED]"}))
	})
})

var _ = Describe("session invocation deadline", func() {
	It("bounds a stalled engine identity check with the invocation timeout", func() {
		dir := GinkgoT().TempDir()
		state := newTestIsolation(dir)
		transport := stallingInfoTransport{}
		session := &Session{State: state, EngineID: "engine", client: &http.Client{Transport: transport}, drained: make(chan struct{})}
		checkout := Checkout{Binary: filepath.Join(dir, "unused"), temporary: dir}
		started := time.Now()
		_, _, err := checkout.InvokeSession(context.Background(), session, InvocationOptions{State: state, Dir: dir, Timeout: 100 * time.Millisecond})
		Expect(err).To(MatchError(ContainSubstring("deadline exceeded")))
		Expect(time.Since(started)).To(BeNumerically("<", time.Second))
	})
})

type stallingInfoTransport struct{}

func (stallingInfoTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

type secretCancelTransport struct{}

func (secretCancelTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, errors.Join(context.Canceled, errors.New("private-value"))
}

var _ = Describe("session error redaction", func() {
	It("redacts joined cancellation errors while retaining their cause", func() {
		dir := GinkgoT().TempDir()
		state := newTestIsolation(dir)
		session := &Session{State: state, EngineID: "engine", client: &http.Client{Transport: secretCancelTransport{}}, drained: make(chan struct{})}
		c := Checkout{Binary: filepath.Join(dir, "unused"), temporary: dir}
		_, _, err := c.InvokeSession(context.Background(), session, InvocationOptions{State: state, Dir: dir, Timeout: time.Second, Redact: []string{"private-value"}})
		Expect(errors.Is(err, context.Canceled)).To(BeTrue())
		Expect(err.Error()).NotTo(ContainSubstring("private-value"))
		Expect(err.Error()).To(ContainSubstring("[REDACTED]"))
	})
})
