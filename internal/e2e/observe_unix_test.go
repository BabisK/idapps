//go:build linux

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BabisK/idapps/internal/engine"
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
