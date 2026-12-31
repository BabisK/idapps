//go:build linux

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/eumorphon/idapps/internal/engine"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Docker observation", func() {
	It("inspects the created container before forwarding its response", func() {
		dir, err := os.MkdirTemp("", "observe-")
		Expect(err).NotTo(HaveOccurred())
		defer os.RemoveAll(dir)
		physical := filepath.Join(dir, "physical.sock")
		listener, err := net.Listen("unix", physical)
		Expect(err).NotTo(HaveOccurred())
		inspected := false
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/containers/abc/json" {
				inspected = true
				io.WriteString(w, `{"Image":"sha256:immutable"}`)
				return
			}
			io.WriteString(w, `{"Id":"abc"}`)
		})}
		go server.Serve(listener)
		defer server.Close()
		proxyDir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(proxyDir, 0700)).To(Succeed())
		observer, host, err := startObserver(proxyDir, engine.Endpoint{Host: "unix://" + physical})
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) { return net.Dial("unix", host[len("unix://"):]) }}}
		resp, err := client.Post("http://docker/containers/create", "application/json", bytes.NewBufferString(`{"Image":"example:tag"}`))
		Expect(err).NotTo(HaveOccurred())
		resp.Body.Close()
		Expect(inspected).To(BeTrue())
		observed := observer.close()
		Expect(observed).To(HaveLen(1))
		Expect(observed[0].ContainerID).To(Equal("abc"))
		Expect(observed[0].Image.Declared).To(Equal("example:tag"))
		Expect(*observed[0].Image.Resolved).To(Equal("sha256:immutable"))
	})
})

var _ = Describe("Docker proxy streams and errors", func() {
	It("forwards upgraded full-duplex data", func() {
		dir, err := os.MkdirTemp("", "upgrade-")
		Expect(err).NotTo(HaveOccurred())
		defer os.RemoveAll(dir)
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, rw, e := w.(http.Hijacker).Hijack()
			if e != nil {
				return
			}
			defer c.Close()
			rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
			rw.Flush()
			b := make([]byte, 4)
			if _, e = io.ReadFull(rw, b); e == nil {
				c.Write(b)
			}
		})}
		go server.Serve(l)
		defer server.Close()
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserver(pdir, engine.Endpoint{Host: "unix://" + socket})
		Expect(err).NotTo(HaveOccurred())
		defer o.close()
		c, err := net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		Expect(err).NotTo(HaveOccurred())
		defer c.Close()
		Expect(c.SetDeadline(time.Now().Add(time.Second))).To(Succeed())
		_, err = io.WriteString(c, "POST /containers/abc/attach HTTP/1.1\r\nHost: docker\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: 0\r\n\r\n")
		Expect(err).NotTo(HaveOccurred())
		reader := bufio.NewReader(c)
		response, err := http.ReadResponse(reader, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.StatusCode).To(Equal(101))
		_, err = c.Write([]byte("ping"))
		Expect(err).NotTo(HaveOccurred())
		b := make([]byte, 4)
		_, err = io.ReadFull(reader, b)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal("ping"))
	})
	It("retains a create ID and unresolved image when inspection fails", func() {
		dir, err := os.MkdirTemp("", "unresolved-")
		Expect(err).NotTo(HaveOccurred())
		defer os.RemoveAll(dir)
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/json") {
				http.Error(w, "gone", 404)
				return
			}
			io.WriteString(w, `{"Id":"gone"}`)
		})}
		go server.Serve(l)
		defer server.Close()
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserver(pdir, engine.Endpoint{Host: "unix://" + socket})
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		resp, err := client.Post("http://docker/containers/create", "application/json", strings.NewReader(`{"Image":"candidate:tag"}`))
		Expect(err).NotTo(HaveOccurred())
		body, err := io.ReadAll(resp.Body)
		Expect(err).NotTo(HaveOccurred())
		resp.Body.Close()
		Expect(string(body)).To(Equal(`{"Id":"gone"}`))
		got := o.close()
		Expect(got).To(HaveLen(1))
		Expect(got[0].ContainerID).To(Equal("gone"))
		Expect(got[0].Image.Resolved).To(BeNil())
		Expect(got[0].Err).To(HaveOccurred())
	})
})

var _ = Describe("interrupted Docker observation", func() {
	It("retains the created ID and cancels a blocked inspection during shutdown", func() {
		dir, err := os.MkdirTemp("", "blocked-observation-")
		Expect(err).NotTo(HaveOccurred())
		defer os.RemoveAll(dir)
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		inspectStarted := make(chan struct{})
		release := make(chan struct{})
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/json") {
				close(inspectStarted)
				<-release
				return
			}
			io.WriteString(w, `{"Id":"retained-id"}`)
		})}
		go server.Serve(l)
		defer func() { close(release); server.Close() }()
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		observer, host, err := startObserver(pdir, engine.Endpoint{Host: "unix://" + socket})
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		done := make(chan struct{})
		go func() {
			defer close(done)
			r, _ := client.Post("http://docker/containers/create", "application/json", strings.NewReader(`{"Image":"candidate:tag"}`))
			if r != nil {
				r.Body.Close()
			}
		}()
		Eventually(inspectStarted, time.Second).Should(BeClosed())
		started := time.Now()
		got := observer.close()
		Expect(time.Since(started)).To(BeNumerically("<", time.Second))
		Expect(got).To(HaveLen(1))
		Expect(got[0].ContainerID).To(Equal("retained-id"))
		Expect(got[0].Image.Resolved).To(BeNil())
		Expect(got[0].Err).To(HaveOccurred())
		Eventually(done, time.Second).Should(BeClosed())
	})
	It("rejects remote endpoints", func() {
		dir := GinkgoT().TempDir()
		_, _, err := startObserver(dir, engine.Endpoint{Host: "tcp://example.invalid:2375"})
		Expect(err).To(HaveOccurred())
	})
})

var _ = Describe("unsuccessful Docker creates", func() {
	DescribeTable("retains unresolved declaration and forwards the original response", func(status int, body string) {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status); io.WriteString(w, body) })}
		go server.Serve(l)
		defer server.Close()
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		observer, host, err := startObserver(pdir, engine.Endpoint{Host: "unix://" + socket})
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		response, err := client.Post("http://docker/containers/create", "application/json", strings.NewReader(`{"Image":"candidate:tag"}`))
		Expect(err).NotTo(HaveOccurred())
		gotBody, err := io.ReadAll(response.Body)
		Expect(err).NotTo(HaveOccurred())
		response.Body.Close()
		Expect(response.StatusCode).To(Equal(status))
		Expect(string(gotBody)).To(Equal(body))
		got := observer.close()
		Expect(got).To(HaveLen(1))
		Expect(got[0].ContainerID).To(BeEmpty())
		Expect(got[0].Image.Declared).To(Equal("candidate:tag"))
		Expect(got[0].Image.Resolved).To(BeNil())
		Expect(got[0].Err).To(HaveOccurred())
	}, Entry("rejected create", 500, `{"message":"rejected"}`), Entry("malformed response", 201, `{`), Entry("missing ID", 201, `{}`))
})

var _ = Describe("failed Docker create transport", func() {
	DescribeTable("records a single unresolved observation", func(mode string) {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		if mode != "refused" {
			l, err := net.Listen("unix", socket)
			Expect(err).NotTo(HaveOccurred())
			defer l.Close()
			go func() {
				c, e := l.Accept()
				if e != nil {
					return
				}
				defer c.Close()
				req, e := http.ReadRequest(bufio.NewReader(c))
				if e != nil {
					return
				}
				io.Copy(io.Discard, req.Body)
				req.Body.Close()
				if mode == "truncated" {
					io.WriteString(c, "HTTP/1.1 201 Created\r\nContent-Length: 100\r\n\r\n{\"Id\":\"partial-id\"}")
				}
			}()
		}
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		observer, host, err := startObserver(pdir, engine.Endpoint{Host: "unix://" + socket})
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		resp, err := client.Post("http://docker/containers/create", "application/json", strings.NewReader(`{"Image":"candidate:tag"}`))
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		got := observer.close()
		Expect(got).To(HaveLen(1))
		Expect(got[0].Image.Declared).To(Equal("candidate:tag"))
		Expect(got[0].Image.Resolved).To(BeNil())
		Expect(got[0].Err).To(HaveOccurred())
		if mode == "truncated" {
			Expect(got[0].ContainerID).To(Equal("partial-id"))
		} else {
			Expect(got[0].ContainerID).To(BeEmpty())
		}
	}, Entry("unreachable socket", "refused"), Entry("EOF before response", "eof"), Entry("truncated body with complete JSON", "truncated"))
})

var _ = Describe("session acquisition through the private proxy", func() {
	It("refuses creates when the selected engine identity changes", func() {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		var mutations atomic.Int32
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { mutations.Add(1); w.WriteHeader(http.StatusCreated) })}
		go server.Serve(l)
		defer server.Close()
		s := &Session{Installation: "install", EngineID: "original", client: &http.Client{Transport: observerInfoTransport{}}, containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserverWithSession(pdir, engine.Endpoint{Host: "unix://" + socket}, s)
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		for _, path := range []string{"/containers/create", "/volumes/create"} {
			resp, err := client.Post("http://docker"+path, "application/json", strings.NewReader(`{}`))
			Expect(err).NotTo(HaveOccurred())
			Expect(resp.StatusCode).To(Equal(http.StatusBadGateway))
			resp.Body.Close()
		}
		o.close()
		Expect(o.acquisitionError()).To(HaveOccurred())
		Expect(mutations.Load()).To(BeZero())
	})
	It("records a volume before a later container failure and rejects a foreign winner", func() {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		var foreign, created, deleted atomic.Bool
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/info":
				io.WriteString(w, `{"ID":"engine"}`)
			case r.Method == "DELETE" && strings.Contains(r.URL.Path, "/volumes/"):
				deleted.Store(true)
				w.WriteHeader(http.StatusNoContent)
			case r.Method == "GET" && strings.Contains(r.URL.Path, "/volumes/"):
				if !created.Load() {
					http.NotFound(w, r)
					return
				}
				io.WriteString(w, `{"Name":"data","Labels":{"io.idapps.installation":"install","io.idapps.app":"app"},"CreatedAt":"2026-01-01T00:00:00Z"}`)
			case strings.HasSuffix(r.URL.Path, "/volumes/create"):
				owner := "install"
				if foreign.Load() {
					owner = "foreign"
				}
				created.Store(true)
				io.WriteString(w, `{"Name":"data","Labels":{"io.idapps.installation":"`+owner+`","io.idapps.app":"app"},"CreatedAt":"2026-01-01T00:00:00Z"}`)
			default:
				http.Error(w, "failed", 500)
			}
		})}
		go server.Serve(l)
		defer server.Close()
		for _, isForeign := range []bool{false, true} {
			foreign.Store(isForeign)
			created.Store(false)
			deleted.Store(false)
			transport := &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) { return net.Dial("unix", socket) }}
			s := &Session{Installation: "install", EngineID: "engine", client: &http.Client{Transport: transport}, transport: transport, drained: make(chan struct{}), volumes: map[string]volumeOwnership{}, containers: map[string]containerOwnership{}}
			done, err := s.beginAcquisition()
			Expect(err).NotTo(HaveOccurred())
			proxyDir := filepath.Join(dir, fmt.Sprintf("proxy-%t", isForeign))
			Expect(os.Mkdir(proxyDir, 0700)).To(Succeed())
			o, host, err := startObserverWithSession(proxyDir, engine.Endpoint{Host: "unix://" + socket}, s)
			Expect(err).NotTo(HaveOccurred())
			client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
			}}}
			resp, err := client.Post("http://docker/volumes/create", "application/json", strings.NewReader(`{"Name":"data","Labels":{"io.idapps.installation":"install","io.idapps.app":"app"}}`))
			Expect(err).NotTo(HaveOccurred())
			resp.Body.Close()
			resp, err = client.Post("http://docker/containers/create?name=service", "application/json", strings.NewReader(`{"Image":"image","Labels":{"io.idapps.installation":"install","io.idapps.app":"app"}}`))
			Expect(err).NotTo(HaveOccurred())
			resp.Body.Close()
			obs := o.close()
			done()
			Expect(obs).To(HaveLen(1))
			Expect(obs[0].ContainerID).To(BeEmpty())
			if isForeign {
				Expect(s.volumes).To(BeEmpty())
				Expect(o.acquisitionError()).To(HaveOccurred())
			} else {
				Expect(s.volumes).To(HaveKey("data"))
				Expect(o.acquisitionError()).NotTo(HaveOccurred())
			}
			_, err = s.Cleanup(CleanupOptions{FenceTimeout: time.Second, DiagnosticTimeout: time.Second, RemovalTimeout: time.Second})
			Expect(err).NotTo(HaveOccurred())
			Expect(deleted.Load()).To(Equal(!isForeign))
		}
	})
	It("records a proven volume when an optional trailing field is truncated", func() {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "GET" {
				http.NotFound(w, r)
				return
			}
			c, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer c.Close()
			rw.WriteString("HTTP/1.1 201 Created\r\nContent-Length: 500\r\n\r\n{\"Name\":\"data\",\"CreatedAt\":\"time\",\"Labels\":{\"io.idapps.installation\":\"install\",\"io.idapps.app\":\"app\"},\"Options\":")
			rw.Flush()
		})}
		go server.Serve(l)
		defer server.Close()
		s := &Session{Installation: "install", EngineID: "engine", client: &http.Client{Transport: observerInfoTransport{}}, volumes: map[string]volumeOwnership{}, containers: map[string]containerOwnership{}}
		done, err := s.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserverWithSession(pdir, engine.Endpoint{Host: "unix://" + socket}, s)
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		resp, _ := client.Post("http://docker/volumes/create", "application/json", strings.NewReader(`{"Name":"data","Labels":{"io.idapps.installation":"install","io.idapps.app":"app"}}`))
		if resp != nil {
			resp.Body.Close()
		}
		o.close()
		done()
		Expect(s.volumes).To(HaveKey("data"))
		Expect(s.volumes["data"].createdAt).To(Equal("time"))
		Expect(o.acquisitionError()).NotTo(HaveOccurred())
	})
	It("records an exact anonymous ID when later JSON is truncated", func() {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		defer l.Close()
		go func() {
			c, e := l.Accept()
			if e != nil {
				return
			}
			defer c.Close()
			req, e := http.ReadRequest(bufio.NewReader(c))
			if e != nil {
				return
			}
			io.Copy(io.Discard, req.Body)
			req.Body.Close()
			io.WriteString(c, "HTTP/1.1 201 Created\r\nContent-Length: 100\r\n\r\n{\"Id\":\"exact-id\",\"Warnings\":")
		}()
		s := &Session{Installation: "install", EngineID: "engine", client: &http.Client{Transport: observerInfoTransport{}}, volumes: map[string]volumeOwnership{}, containers: map[string]containerOwnership{}}
		done, err := s.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserverWithSession(pdir, engine.Endpoint{Host: "unix://" + socket}, s)
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		resp, _ := client.Post("http://docker/containers/create", "application/json", strings.NewReader(`{"Image":"image"}`))
		if resp != nil {
			resp.Body.Close()
		}
		obs := o.close()
		done()
		Expect(obs[0].ContainerID).To(Equal("exact-id"))
		Expect(s.containers).To(HaveKey("exact-id"))
		Expect(s.containers["exact-id"].anonymous).To(BeTrue())
	})
})

type observerInfoTransport struct{}

func (observerInfoTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ID":"engine"}`)), Header: make(http.Header)}, nil
}

var _ = Describe("session proxy mutation and uncertain acquisition", func() {
	It("forwards only mutations of acquired resources", func() {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		var mutations atomic.Int32
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/info":
				io.WriteString(w, `{"ID":"engine"}`)
			case r.Method == "GET" && strings.Contains(r.URL.Path, "/containers/"):
				id := strings.Split(r.URL.Path, "/")[2]
				if id == "alias" {
					id = "owned"
				}
				fmt.Fprintf(w, `{"Id":%q,"Config":{"Labels":{}}}`, id)
			case r.Method == "GET" && strings.Contains(r.URL.Path, "/volumes/"):
				fmt.Fprint(w, `{"Name":"data","CreatedAt":"time","Labels":{"io.idapps.installation":"install","io.idapps.app":"app"}}`)
			default:
				mutations.Add(1)
				w.WriteHeader(http.StatusNoContent)
			}
		})}
		go server.Serve(l)
		defer server.Close()
		tr := &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) { return net.Dial("unix", socket) }}
		s := &Session{EngineID: "engine", Installation: "install", client: &http.Client{Transport: tr}, containers: map[string]containerOwnership{"owned": {anonymous: true}}, volumes: map[string]volumeOwnership{"data": {app: "app", createdAt: "time"}}}
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserverWithSession(pdir, engine.Endpoint{Host: "unix://" + socket}, s)
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		for _, tc := range []struct {
			method, path string
			status       int
		}{{"POST", "/containers/owned/start", 204}, {"POST", "/containers/owned/kill?signal=SIGINT", 204}, {"POST", "/containers/foreign/kill?signal=SIGINT", 403}, {"DELETE", "/volumes/data", 204}, {"POST", "/containers/foreign/stop", 403}, {"DELETE", "/containers/alias", 403}, {"DELETE", "/volumes/foreign", 403}} {
			req, _ := http.NewRequest(tc.method, "http://docker"+tc.path, nil)
			resp, e := client.Do(req)
			Expect(e).NotTo(HaveOccurred())
			Expect(resp.StatusCode).To(Equal(tc.status))
			resp.Body.Close()
		}
		o.close()
		Expect(mutations.Load()).To(Equal(int32(3)))
	})
	DescribeTable("reports an unresolved acquisition when a create response is delayed during shutdown", func(kind string) {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		started := make(chan struct{})
		release := make(chan struct{})
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "GET" {
				http.NotFound(w, r)
				return
			}
			close(started)
			<-release
		})}
		go server.Serve(l)
		defer func() { close(release); server.Close() }()
		s := &Session{EngineID: "engine", Installation: "install", client: &http.Client{Transport: observerInfoTransport{}}, containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		done, err := s.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserverWithSession(pdir, engine.Endpoint{Host: "unix://" + socket}, s)
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		go func() {
			path, body := "/containers/create", `{"Image":"image"}`
			if kind == "volume" {
				path, body = "/volumes/create", `{"Name":"data","Labels":{"io.idapps.installation":"install","io.idapps.app":"app"}}`
			}
			resp, _ := client.Post("http://docker"+path, "application/json", strings.NewReader(body))
			if resp != nil {
				resp.Body.Close()
			}
		}()
		Eventually(started, time.Second).Should(BeClosed())
		o.close()
		done()
		Expect(o.acquisitionError()).To(MatchError(ContainSubstring("unresolved")))
		Expect(s.containers).To(BeEmpty())
		Expect(s.volumes).To(BeEmpty())
	}, Entry("container", "container"), Entry("volume", "volume"))
	It("bounds an oversized create response while retaining the completed ID", func() {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"Id":"exact","Warnings":"`+strings.Repeat("x", createIOLimit)+`"}`)
		})}
		go server.Serve(l)
		defer server.Close()
		s := &Session{EngineID: "engine", Installation: "install", client: &http.Client{Transport: observerInfoTransport{}}, containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		done, err := s.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserverWithSession(pdir, engine.Endpoint{Host: "unix://" + socket}, s)
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		resp, _ := client.Post("http://docker/containers/create", "application/json", strings.NewReader(`{"Image":"image"}`))
		if resp != nil {
			resp.Body.Close()
		}
		obs := o.close()
		done()
		Expect(s.containers).To(HaveKey("exact"))
		Expect(obs[0].ContainerID).To(Equal("exact"))
		Expect(obs[0].Err).To(MatchError(ContainSubstring("limit")))
	})
})

var _ = Describe("create response bounds", func() {
	It("accepts an exact-limit body and refuses one extra byte", func() {
		for _, n := range []int{createIOLimit, createIOLimit + 1} {
			r := &responseCapture{source: strings.NewReader(strings.Repeat("x", n))}
			_, err := io.Copy(io.Discard, r)
			Expect(r.body.Len()).To(Equal(createIOLimit))
			if n == createIOLimit {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(MatchError(ContainSubstring("limit")))
			}
		}
	})
	It("refuses oversized create requests", func() {
		_, err := readCreateRequest(strings.NewReader(strings.Repeat("x", createIOLimit+1)))
		Expect(err).To(MatchError(ContainSubstring("limit")))
	})
})

var _ = Describe("session proxy safety boundaries", func() {
	It("rejects unsupported mutations without forwarding them", func() {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		var forwarded atomic.Int32
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forwarded.Add(1); w.WriteHeader(http.StatusNoContent) })}
		go server.Serve(l)
		defer server.Close()
		s := &Session{EngineID: "engine", client: &http.Client{Transport: observerInfoTransport{}}}
		pdir := filepath.Join(dir, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserverWithSession(pdir, engine.Endpoint{Host: "unix://" + socket}, s)
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		for _, tc := range []struct{ method, path string }{{"POST", "/containers/id/restart"}, {"POST", "/containers/id/update"}, {"POST", "/containers/prune"}, {"POST", "/volumes/prune"}, {"DELETE", "/images/image"}} {
			req, _ := http.NewRequest(tc.method, "http://docker/v1.47"+tc.path, nil)
			resp, e := client.Do(req)
			Expect(e).NotTo(HaveOccurred())
			Expect(resp.StatusCode).To(Equal(http.StatusForbidden))
			resp.Body.Close()
		}
		resp, err := client.Post("http://docker/containers/create?name=foreign", "application/json", strings.NewReader(`{"Image":"image","Labels":{"io.idapps.installation":"foreign","io.idapps.app":"app"}}`))
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
		resp.Body.Close()
		o.close()
		Expect(forwarded.Load()).To(BeZero())
	})
	It("validates bind sources and rejects legacy and unowned named creates", func() {
		root := GinkgoT().TempDir()
		safe := filepath.Join(root, "safe")
		Expect(os.Mkdir(safe, 0700)).To(Succeed())
		foreign := GinkgoT().TempDir()
		link := filepath.Join(root, "link")
		Expect(os.Symlink(foreign, link)).To(Succeed())
		s := &Session{State: &Isolation{Root: root}, EngineID: "engine", Installation: "install", client: &http.Client{Transport: observerInfoTransport{}}}
		o := &observer{session: s}
		labels := map[string]string{"io.idapps.installation": "install", "io.idapps.app": "app"}
		body := func(source string) []byte {
			b, e := json.Marshal(map[string]any{"HostConfig": map[string]any{"Mounts": []any{map[string]string{"Type": "bind", "Source": source, "Target": "/data"}}}})
			Expect(e).NotTo(HaveOccurred())
			return b
		}
		Expect(o.verifyCreate(context.Background(), "service", body(safe), labels)).To(Succeed())
		for _, source := range []string{foreign, link} {
			Expect(o.verifyCreate(context.Background(), "service", body(source), labels)).To(HaveOccurred())
		}
		for _, raw := range []string{`{"HostConfig":{"Binds":["/tmp:/data"]}}`, `{"HostConfig":{"VolumesFrom":["foreign"]}}`} {
			Expect(o.verifyCreate(context.Background(), "service", []byte(raw), labels)).To(HaveOccurred())
		}
		Expect(o.verifyCreate(context.Background(), "service", []byte(`{}`), map[string]string{})).To(HaveOccurred())
		Expect(o.verifyCreate(context.Background(), "", []byte(`{"HostConfig":{"Mounts":[{"Type":"volume","Source":"","Target":"/data"}]}}`), nil)).To(Succeed())
		Expect(o.verifyCreate(context.Background(), "", []byte(`{"Volumes":{"/data":{}}}`), nil)).To(Succeed())
	})
	It("requires current labels and creation identity for volume mounts and service mutations", func() {
		dir := GinkgoT().TempDir()
		socket := filepath.Join(dir, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		var owner, app, created atomic.Value
		var commandGone atomic.Bool
		owner.Store("install")
		app.Store("app")
		created.Store("time")
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/info" {
				io.WriteString(w, `{"ID":"engine"}`)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/volumes/") {
				fmt.Fprintf(w, `{"Name":"data","CreatedAt":%q,"Labels":{"io.idapps.installation":%q,"io.idapps.app":%q}}`, created.Load(), owner.Load(), app.Load())
				return
			}
			if commandGone.Load() {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			fmt.Fprintf(w, `{"Id":"service-id","Config":{"Labels":{"io.idapps.installation":%q,"io.idapps.app":%q}}}`, owner.Load(), app.Load())
		})}
		go server.Serve(l)
		defer server.Close()
		tr := &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) { return net.Dial("unix", socket) }}
		s := &Session{EngineID: "engine", Installation: "install", client: &http.Client{Transport: tr}, containers: map[string]containerOwnership{"service-id": {app: "app"}}, volumes: map[string]volumeOwnership{"data": {app: "app", createdAt: "time"}}}
		o := &observer{session: s}
		labels := map[string]string{"io.idapps.installation": "install", "io.idapps.app": "app"}
		body := []byte(`{"HostConfig":{"Mounts":[{"Type":"volume","Source":"data","Target":"/data"}]}}`)
		mutation, _ := http.NewRequest("POST", "http://docker/containers/service-id/start", nil)
		volumeDelete, _ := http.NewRequest("DELETE", "http://docker/volumes/data", nil)
		Expect(o.verifyCreate(context.Background(), "service", body, labels)).To(Succeed())
		Expect(o.verifyMutation(mutation)).To(Succeed())
		Expect(o.verifyMutation(volumeDelete)).To(Succeed())
		commandGone.Store(true)
		s.containers["command-id"] = containerOwnership{anonymous: true}
		commandDelete, _ := http.NewRequest("DELETE", "http://docker/containers/command-id", nil)
		foreignDelete, _ := http.NewRequest("DELETE", "http://docker/containers/foreign-id", nil)
		Expect(o.verifyMutation(commandDelete)).To(MatchError(errAcquiredContainerGone))
		Expect(o.verifyMutation(foreignDelete)).To(HaveOccurred())
		Expect(o.verifyMutation(foreignDelete)).NotTo(MatchError(errAcquiredContainerGone))
		commandGone.Store(false)
		for _, pair := range [][2]string{{"", "app"}, {"foreign", "app"}, {"install", ""}, {"install", "other"}} {
			owner.Store(pair[0])
			app.Store(pair[1])
			Expect(o.verifyCreate(context.Background(), "service", body, labels)).To(HaveOccurred())
			Expect(o.verifyMutation(mutation)).To(HaveOccurred())
			Expect(o.verifyMutation(volumeDelete)).To(HaveOccurred())
		}
		owner.Store("install")
		app.Store("app")
		created.Store("replacement")
		Expect(o.verifyMutation(volumeDelete)).To(HaveOccurred())
		Expect(o.verifyCreate(context.Background(), "service", body, labels)).To(HaveOccurred())
		delete(s.volumes, "data")
		created.Store("time")
		Expect(o.verifyCreate(context.Background(), "service", body, labels)).To(HaveOccurred())
	})
})

var _ = Describe("session proxy safety boundaries at the HTTP surface", func() {
	It("does not forward mutations or creates after ownership changes", func() {
		root := GinkgoT().TempDir()
		socket := filepath.Join(root, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		foreign := GinkgoT().TempDir()
		link := filepath.Join(root, "link")
		Expect(os.Symlink(foreign, link)).To(Succeed())
		var owner, app, created atomic.Value
		owner.Store("install")
		app.Store("app")
		created.Store("time")
		var mutations atomic.Int32
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/info":
				fmt.Fprint(w, `{"ID":"engine"}`)
			case r.Method == "GET" && strings.Contains(r.URL.Path, "/containers/"):
				fmt.Fprintf(w, `{"Id":"service-id","Config":{"Labels":{"io.idapps.installation":%q,"io.idapps.app":%q}}}`, owner.Load(), app.Load())
			case r.Method == "GET" && strings.Contains(r.URL.Path, "/volumes/"):
				fmt.Fprintf(w, `{"Name":"data","CreatedAt":%q,"Labels":{"io.idapps.installation":%q,"io.idapps.app":%q}}`, created.Load(), owner.Load(), app.Load())
			default:
				mutations.Add(1)
				w.WriteHeader(http.StatusNoContent)
			}
		})}
		go server.Serve(l)
		defer server.Close()
		tr := &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) { return net.Dial("unix", socket) }}
		s := &Session{State: &Isolation{Root: root}, EngineID: "engine", Installation: "install", client: &http.Client{Transport: tr}, containers: map[string]containerOwnership{"service-id": {app: "app"}}, volumes: map[string]volumeOwnership{"data": {app: "app", createdAt: "time"}}}
		done, err := s.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		pdir := filepath.Join(root, "proxy")
		Expect(os.Mkdir(pdir, 0700)).To(Succeed())
		o, host, err := startObserverWithSession(pdir, engine.Endpoint{Host: "unix://" + socket}, s)
		Expect(err).NotTo(HaveOccurred())
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("unix", strings.TrimPrefix(host, "unix://"))
		}}}
		call := func(method, path string, body io.Reader, status int) {
			req, e := http.NewRequest(method, "http://docker"+path, body)
			Expect(e).NotTo(HaveOccurred())
			resp, e := client.Do(req)
			Expect(e).NotTo(HaveOccurred())
			Expect(resp.StatusCode).To(Equal(status))
			resp.Body.Close()
			Expect(mutations.Load()).To(BeZero())
		}
		for _, pair := range [][2]string{{"", "app"}, {"foreign", "app"}, {"install", ""}, {"install", "other"}} {
			owner.Store(pair[0])
			app.Store(pair[1])
			for _, route := range []struct{ method, path string }{{"POST", "/containers/service-id/start"}, {"POST", "/containers/service-id/stop"}, {"DELETE", "/containers/service-id"}, {"DELETE", "/volumes/data"}} {
				call(route.method, route.path, nil, http.StatusForbidden)
			}
		}
		owner.Store("install")
		app.Store("app")
		created.Store("replacement")
		call("DELETE", "/volumes/data", nil, http.StatusForbidden)
		labels := map[string]string{"io.idapps.installation": "install", "io.idapps.app": "app"}
		mountBody := func(typ, source string) io.Reader {
			b, e := json.Marshal(map[string]any{"Image": "image", "Labels": labels, "HostConfig": map[string]any{"Mounts": []any{map[string]string{"Type": typ, "Source": source, "Target": "/data"}}}})
			Expect(e).NotTo(HaveOccurred())
			return bytes.NewReader(b)
		}
		for _, source := range []string{foreign, link} {
			call("POST", "/containers/create?name=service", mountBody("bind", source), http.StatusBadRequest)
		}
		call("POST", "/containers/create?name=service", mountBody("volume", "data"), http.StatusBadRequest)
		created.Store("time")
		s.mu.Lock()
		delete(s.volumes, "data")
		s.mu.Unlock()
		call("POST", "/containers/create?name=service", mountBody("volume", "data"), http.StatusBadRequest)
		o.close()
		done()
	})
})
