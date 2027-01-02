package e2e

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("supervised catalogue broker", func() {
	var broker *executionBroker
	var child *SuiteContext
	var result AppResult
	var session *Session
	var removed atomic.Bool
	var ctx context.Context
	var cancel context.CancelFunc
	var stopCallbacks func()
	BeforeEach(func() {
		if runtime.GOOS != "linux" {
			Skip("managed runtime requires Linux")
		}
		GinkgoT().Setenv("DOCKER_HOST", "unix:///unused-test-engine.sock")
		GinkgoT().Setenv("DOCKER_CONTEXT", "")
		state, err := NewIsolation()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(state.Close)
		removed.Store(false)
		session = &Session{State: state, EngineID: "engine", Installation: strings.Repeat("a", 32), drained: make(chan struct{}), containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}, transport: &http.Transport{}}
		session.client = &http.Client{Transport: fixtureRoundTrip(func(r *http.Request) (*http.Response, error) {
			status, body := 200, `{}`
			switch {
			case r.URL.Path == "/info":
				body = `{"ID":"engine"}`
			case r.URL.Path == "/images/create":
				body = `{"status":"ok"}`
			case strings.HasPrefix(r.URL.Path, "/images/"):
				body = `{"Id":"sha256:` + strings.Repeat("b", 64) + `"}`
			case r.URL.Path == "/containers/create":
				body = `{"Id":"fixture-owned"}`
			case r.URL.Path == "/containers/fixture-owned/json":
				body = `{"Id":"fixture-owned","NetworkSettings":{"Ports":{"8080/tcp":[{"HostIp":"127.0.0.1","HostPort":"12345"}]}}}`
			case r.URL.Path == "/containers/fixture-owned/logs":
				body = "private-secret logs"
			case r.Method == http.MethodDelete && r.URL.Path == "/containers/fixture-owned":
				removed.Store(true)
				status = 204
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})}
		p, err := SealPlan(samplePlan())
		Expect(err).NotTo(HaveOccurred())
		result = newAppResult(p, "alpha")
		ctx, cancel = context.WithCancel(context.Background())
		DeferCleanup(cancel)
		broker, err = startExecutionBroker(ctx, &Checkout{}, session, p, "alpha", &result, 2*time.Second)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { broker.close() })
		DeferCleanup(func() { _ = os.RemoveAll(broker.dir) })
		child = newSuiteContext(broker.manifest)
		DeferCleanup(child.client.CloseIdleConnections)
		var reply operationReply
		Expect(child.request(ctx, "/hello", broker.manifest, &reply)).To(Succeed())
		Expect(reply.Error).To(BeEmpty())
	})
	startCallbacks := func() {
		callbackCtx, cancelCallbacks := context.WithCancel(ctx)
		callbacksDone := make(chan struct{})
		go func() {
			defer close(callbacksDone)
			child.serveCallbacks(callbackCtx)
		}()
		stopCallbacks = func() {
			cancelCallbacks()
			<-callbacksDone
		}
		DeferCleanup(stopCallbacks)
	}
	It("runs seed and readiness while the fixture request is outstanding and retains parent cleanup authority", func() {
		// Once the next poll starts, the child has received both reply acknowledgements.
		transport := child.client.Transport.(*http.Transport)
		repliesReceived := make(chan struct{})
		polls := 0
		child.client.Transport = fixtureRoundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/callback/next" {
				polls++
				if polls == 3 {
					close(repliesReceived)
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
			}
			return transport.RoundTrip(r)
		})
		DeferCleanup(transport.CloseIdleConnections)
		startCallbacks()

		var callbacks atomic.Int32
		fixture, err := child.StartFixture(ctx, FixtureSpec{Name: "db", Image: "docker.io/library/alpine@sha256:" + strings.Repeat("a", 64), Port: "8080", Timeout: time.Second, Redact: []string{"private-secret"}, Seed: func(ctx context.Context, endpoint string, _ map[string][]byte) error { callbacks.Add(1); return nil }, Ready: func(ctx context.Context, endpoint string) error {
			callbacks.Add(1)
			if endpoint != "127.0.0.1:12345" {
				return fmt.Errorf("bad endpoint")
			}
			return nil
		}})
		Expect(err).NotTo(HaveOccurred())
		Expect(callbacks.Load()).To(Equal(int32(2)))
		Expect(fixture.Fixture.Logs).To(Equal("[REDACTED] logs"))
		Eventually(repliesReceived, time.Second).Should(BeClosed())
		// End child callback polling before closing the parent broker.
		stopCallbacks()
		broker.close()
		cleanup, err := session.Cleanup(CleanupOptions{FenceTimeout: time.Second, DiagnosticTimeout: time.Second, RemovalTimeout: time.Second, Redact: broker.knownSecrets()})
		Expect(err).NotTo(HaveOccurred())
		Expect(removed.Load()).To(BeTrue())
		Expect(cleanup.Diagnostics).NotTo(BeEmpty())
		Expect(result.Fixtures).To(HaveLen(1))
		Expect(result.Job.Status).To(Equal(StatusPassed), "%v", result.Job.Diagnostics)
	})
	It("latches an ignored setup error without trusting the child outcome", func() {
		_, err := child.StartFixture(ctx, FixtureSpec{Name: "invalid", Timeout: time.Second})
		Expect(err).To(HaveOccurred())
		broker.close()
		Expect(result.Job.Status).To(Equal(StatusFailed))
		Expect(result.Job.Diagnostics).NotTo(BeEmpty())
	})
	It("cancels a hung callback and drains acquisition before cleanup", func() {
		startCallbacks()
		_, err := child.StartFixture(ctx, FixtureSpec{Name: "db", Image: "docker.io/library/alpine@sha256:" + strings.Repeat("a", 64), Port: "8080", Timeout: 50 * time.Millisecond, Ready: func(ctx context.Context, _ string) error { <-ctx.Done(); return ctx.Err() }})
		Expect(err).To(HaveOccurred())
		broker.close()
		_, err = session.Cleanup(CleanupOptions{FenceTimeout: time.Second, DiagnosticTimeout: time.Second, RemovalTimeout: time.Second})
		Expect(err).NotTo(HaveOccurred())
		Expect(removed.Load()).To(BeTrue())
		Expect(result.Job.Status).To(Equal(StatusFailed))
	})
	It("rejects an incorrect capability before any acquisition", func() {
		invalid := newSuiteContext(broker.manifest)
		defer invalid.client.CloseIdleConnections()
		invalid.manifest.Capability = strings.Repeat("f", 32)
		var reply operationReply
		Expect(invalid.request(ctx, "/fixture", wireFixture{}, &reply)).To(MatchError(ContainSubstring("403")))
		broker.close()
		Expect(result.Fixtures).To(BeEmpty())
		Expect(result.Job.Status).To(Equal(StatusFailed))
	})
})
