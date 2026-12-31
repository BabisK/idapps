package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("fixture input validation", func() {
	It("accepts an explicitly qualified digest-pinned image", func() {
		Expect(validateFixtureImage("docker.io/library/alpine:3@sha256:" + strings.Repeat("a", 64))).To(Succeed())
	})
	DescribeTable("rejects mutable or unqualified images", func(image string) {
		Expect(validateFixtureImage(image)).NotTo(Succeed())
	},
		Entry("tag only", "docker.io/library/alpine:latest"),
		Entry("unqualified", "alpine@sha256:"+strings.Repeat("a", 64)),
		Entry("malformed digest", "docker.io/library/alpine@sha256:abcd"),
	)
	It("requires the exact checksummed input set", func() {
		data := []byte("FROM scratch\n")
		checksum := fmt.Sprintf("%x", sha256.Sum256(data))
		inputs := map[string][]byte{"Dockerfile": data}
		Expect(validateFixtureInputs(inputs, map[string]string{"Dockerfile": checksum})).To(Succeed())
		Expect(validateFixtureInputs(inputs, map[string]string{"Dockerfile": strings.Repeat("0", 64)})).NotTo(Succeed())
		Expect(validateFixtureInputs(inputs, map[string]string{"Dockerfile": checksum, "extra": checksum})).NotTo(Succeed())
	})
})

var _ = Describe("fixture execution", func() {
	var session *Session
	var requests []string
	var failure string
	var seeded, ready bool
	var listener net.Listener
	var endpoint, buildID string
	var infoCount int
	var createBody map[string]any
	var buildQuery string
	var spec FixtureSpec
	BeforeEach(func() {
		requests = nil
		failure = ""
		seeded = false
		ready = false
		infoCount = 0
		createBody = nil
		buildQuery = ""
		buildID = "sha256:" + strings.Repeat("b", 64)
		var listenErr error
		listener, listenErr = net.Listen("tcp", "127.0.0.1:0")
		Expect(listenErr).NotTo(HaveOccurred())
		DeferCleanup(func() { listener.Close() })
		endpoint = listener.Addr().String()
		session = &Session{EngineID: "engine", drained: make(chan struct{}), containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		session.transport = &http.Transport{}
		session.client = &http.Client{Transport: fixtureRoundTrip(func(r *http.Request) (*http.Response, error) {
			requests = append(requests, r.Method+" "+r.URL.Path)
			status, body := 200, `{}`
			switch r.URL.Path {
			case "/info":
				infoCount++
				body = `{"ID":"engine"}`
				if (failure == "engine" && infoCount > 1) || (failure == "engine before start" && infoCount > 2) || (failure == "engine before logs" && infoCount > 3) {
					body = `{"ID":"other"}`
				}
			case "/images/create":
				body = "{\"status\":\"ok\"}\n"
				if failure == "pull" {
					body = `{"error":"pull failed"}`
				}
			case "/build":
				buildQuery = r.URL.RawQuery
				body = fmt.Sprintf(`{"aux":{"ID":%q}}`, buildID)
				if failure == "missing build ID" {
					body = `{"stream":"done"}`
				}
				if failure == "build" {
					body = `{"error":"build failed"}`
				}
			case "/containers/create":
				Expect(json.NewDecoder(r.Body).Decode(&createBody)).To(Succeed())
				body = `{"Id":"fixture-id"}`
			case "/containers/fixture-id/json":
				_, port, _ := net.SplitHostPort(endpoint)
				containerPort := strings.TrimLeft(spec.Port, "0")
				body = fmt.Sprintf(`{"Id":"fixture-id","NetworkSettings":{"Ports":{%q:[{"HostIp":"127.0.0.1","HostPort":%q}]}}}`, containerPort+"/tcp", port)
			case "/containers/fixture-id":
				if r.Method == http.MethodDelete {
					status = http.StatusNoContent
				}
			case "/containers/fixture-id/logs":
				if failure == "logs" {
					status = http.StatusInternalServerError
					break
				}
				var first, second [8]byte
				first[0], second[0] = 1, 1
				binary.BigEndian.PutUint32(first[4:], 3)
				binary.BigEndian.PutUint32(second[4:], 9)
				body = string(first[:]) + "sec" + string(second[:]) + "ret value"
			default:
				if strings.HasPrefix(r.URL.Path, "/images/") {
					imageID := "sha256:" + strings.Repeat("c", 64)
					if strings.Contains(r.URL.Path, buildID) {
						imageID = buildID
					}
					if failure == "invalid image ID" {
						imageID = "sha256:short"
					}
					body = fmt.Sprintf(`{"Id":%q}`, imageID)
				}
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})}
		spec = FixtureSpec{Name: "fixture", Image: "docker.io/library/alpine@sha256:" + strings.Repeat("a", 64), Port: "8080", Timeout: time.Second, Redact: []string{"secret"}, Seed: func(ctx context.Context, endpoint string, inputs map[string][]byte) error {
			seeded = endpoint == listener.Addr().String()
			if failure == "seed" {
				return errors.New("seed secret")
			}
			return nil
		}, Ready: func(ctx context.Context, endpoint string) error {
			conn, err := net.DialTimeout("tcp", endpoint, time.Second)
			ready = err == nil
			if conn != nil {
				conn.Close()
			}
			if failure == "readiness" {
				return errors.New("not ready")
			}
			return nil
		}}
	})
	When("the fixture requests a fixed loopback mapping", func() {
		BeforeEach(func() {
			_, port, err := net.SplitHostPort(endpoint)
			Expect(err).NotTo(HaveOccurred())
			spec.Port = port
			spec.FixedLoopbackPort = true
		})

		It("asks Docker for the same host port as the container port", func() {
			Expect(listener.Close()).To(Succeed())
			spec.Seed = nil
			spec.Ready = func(_ context.Context, address string) error {
				Expect(address).To(Equal(endpoint))
				return nil
			}
			_, err := session.StartFixture(context.Background(), spec)
			Expect(err).NotTo(HaveOccurred())
			hostConfig := createBody["HostConfig"].(map[string]any)
			Expect(hostConfig["PortBindings"]).To(Equal(map[string]any{
				spec.Port + "/tcp": []any{map[string]any{"HostIp": "127.0.0.1", "HostPort": spec.Port}},
			}))
		})

		It("fails before creating a container if a listener already owns the port", func() {
			_, err := session.StartFixture(context.Background(), spec)
			Expect(err).To(MatchError(ContainSubstring("port availability: loopback port")))
			Expect(requests).NotTo(ContainElement("POST /containers/create"))
			conn, err := net.DialTimeout("tcp", endpoint, time.Second)
			Expect(err).NotTo(HaveOccurred())
			Expect(conn.Close()).To(Succeed())
		})
	})

	It("starts a fixture, seeds it, probes its reachable endpoint and records redacted evidence", func() {
		out, err := session.StartFixture(context.Background(), spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(seeded).To(BeTrue())
		Expect(ready).To(BeTrue())
		Expect(out.Endpoint).To(Equal(endpoint))
		Expect(createBody["Image"]).To(Equal("sha256:" + strings.Repeat("c", 64)))
		hostConfig := createBody["HostConfig"].(map[string]any)
		bindings := hostConfig["PortBindings"].(map[string]any)["8080/tcp"].([]any)
		Expect(bindings[0]).To(Equal(map[string]any{"HostIp": "127.0.0.1", "HostPort": ""}))
		Expect(out.Fixture.Logs).To(Equal("[REDACTED] value"))
		Expect(*out.Fixture.Images[0].Resolved).To(Equal("sha256:" + strings.Repeat("c", 64)))
		Expect(session.containers).To(HaveKey("fixture-id"))
	})
	It("cleans the acquired container after a seed failure", func() {
		failure = "seed"
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		_, err = session.Cleanup(CleanupOptions{FenceTimeout: time.Second, DiagnosticTimeout: time.Second, RemovalTimeout: time.Second, Redact: spec.Redact})
		Expect(err).NotTo(HaveOccurred())
		Expect(requests).To(ContainElement("DELETE /containers/fixture-id"))
	})
	It("rejects an unpinned image before contacting the engine", func() {
		spec.Image = "docker.io/library/alpine:latest"
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeEmpty())
	})
	It("rejects an unpinned build base before contacting the engine", func() {
		spec.Image = ""
		spec.BuildInputs = map[string][]byte{"Dockerfile": []byte("FROM docker.io/library/alpine:latest\n")}
		sum := sha256.Sum256(spec.BuildInputs["Dockerfile"])
		spec.Checksums = map[string]string{"Dockerfile": fmt.Sprintf("%x", sum)}
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeEmpty())
	})
	It("uses the immutable build response ID without assigning a tag", func() {
		spec.Image = ""
		spec.BuildInputs = map[string][]byte{"Dockerfile": []byte("FROM scratch\n")}
		sum := sha256.Sum256(spec.BuildInputs["Dockerfile"])
		spec.Checksums = map[string]string{"Dockerfile": fmt.Sprintf("%x", sum)}
		out, err := session.StartFixture(context.Background(), spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(buildQuery).To(Equal("networkmode=none"))
		Expect(createBody["Image"]).To(Equal(buildID))
		Expect(*out.Fixture.Images[0].Resolved).To(Equal(buildID))
	})
	It("rejects builds without an immutable result ID", func() {
		failure = "missing build ID"
		spec.Image = ""
		spec.BuildInputs = map[string][]byte{"Dockerfile": []byte("FROM scratch\n")}
		sum := sha256.Sum256(spec.BuildInputs["Dockerfile"])
		spec.Checksums = map[string]string{"Dockerfile": fmt.Sprintf("%x", sum)}
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).NotTo(ContainElement("POST /containers/create"))
	})
	It("rejects an external COPY source before contacting Docker", func() {
		spec.Image = ""
		spec.BuildInputs = map[string][]byte{"Dockerfile": []byte("FROM scratch\nCOPY --from=alpine:latest /x /x\n")}
		sum := sha256.Sum256(spec.BuildInputs["Dockerfile"])
		spec.Checksums = map[string]string{"Dockerfile": fmt.Sprintf("%x", sum)}
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeEmpty())
	})
	It("rejects seed inputs without a seed callback before contacting Docker", func() {
		spec.Seed = nil
		spec.SeedInputs = map[string][]byte{"seed": []byte("secret")}
		sum := sha256.Sum256(spec.SeedInputs["seed"])
		spec.SeedChecksums = map[string]string{"seed": fmt.Sprintf("%x", sum)}
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeEmpty())
	})
	It("refuses create when the engine changes after pulling", func() {
		failure = "engine"
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).NotTo(ContainElement("POST /containers/create"))
	})
	It("refuses to start when the engine changes after container creation", func() {
		failure = "engine before start"
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(session.containers).To(HaveKey("fixture-id"))
		Expect(requests).NotTo(ContainElement("POST /containers/fixture-id/start"))
	})
	DescribeTable("rejects invalid TCP ports before contacting Docker", func(port string) {
		spec.Port = port
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeEmpty())
	}, Entry("zero", "0"), Entry("too large", "65536"), Entry("range", "80-81"), Entry("protocol", "80/tcp"), Entry("signed", "+80"), Entry("empty", ""))
	It("normalizes a numeric port before creating the container", func() {
		spec.Port = "08080"
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).NotTo(HaveOccurred())
		host := createBody["HostConfig"].(map[string]any)
		Expect(host["PortBindings"].(map[string]any)).To(HaveKey("8080/tcp"))
	})
	It("rejects an escape directive before contacting Docker", func() {
		spec.Image = ""
		spec.BuildInputs = map[string][]byte{"Dockerfile": []byte("# escape = `\nFROM scratch\nCOPY `\n--from=alpine:latest /x /x\n")}
		sum := sha256.Sum256(spec.BuildInputs["Dockerfile"])
		spec.Checksums = map[string]string{"Dockerfile": fmt.Sprintf("%x", sum)}
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeEmpty())
	})
	It("does not read logs from a replacement engine", func() {
		failure = "engine before logs"
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).NotTo(ContainElement("GET /containers/fixture-id/logs"))
	})
	It("rejects an incomplete inspected image ID before creating a container", func() {
		failure = "invalid image ID"
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).NotTo(ContainElement("POST /containers/create"))
	})
	It("reports a cancelled context when readiness returns nil", func() {
		ctx, cancel := context.WithCancel(context.Background())
		spec.Ready = func(context.Context, string) error { cancel(); return nil }
		_, err := session.StartFixture(ctx, spec)
		Expect(errors.Is(err, context.Canceled)).To(BeTrue())
		var stageErr *FixtureError
		Expect(errors.As(err, &stageErr)).To(BeTrue())
		Expect(stageErr.Stage).To(Equal("readiness"))
		Expect(session.containers).To(HaveKey("fixture-id"))
	})
	It("rejects a variable URL in ADD before Docker acquisition", func() {
		spec.Image = ""
		spec.BuildInputs = map[string][]byte{"Dockerfile": []byte("FROM scratch\nARG URL=https://example.invalid/input\nADD $URL /input\n")}
		sum := sha256.Sum256(spec.BuildInputs["Dockerfile"])
		spec.Checksums = map[string]string{"Dockerfile": fmt.Sprintf("%x", sum)}
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeEmpty())
	})
	It("rejects ADD before Docker acquisition", func() {
		spec.Image = ""
		spec.BuildInputs = map[string][]byte{"Dockerfile": []byte("FROM scratch\nADD local.tar /\n")}
		sum := sha256.Sum256(spec.BuildInputs["Dockerfile"])
		spec.Checksums = map[string]string{"Dockerfile": fmt.Sprintf("%x", sum)}
		_, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeEmpty())
	})
	It("reports deferred log failures", func() {
		failure = "logs"
		out, err := session.StartFixture(context.Background(), spec)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("fixture logs"))
		Expect(out.Diagnostics).NotTo(BeEmpty())
	})
	DescribeTable("preserves context errors while redacting callback errors", func(cause error) {
		spec.Seed = func(context.Context, string, map[string][]byte) error { return fmt.Errorf("secret: %w", cause) }
		_, err := session.StartFixture(context.Background(), spec)
		Expect(errors.Is(err, cause)).To(BeTrue())
		Expect(err.Error()).NotTo(ContainSubstring("secret"))
	}, Entry("cancellation", context.Canceled), Entry("deadline", context.DeadlineExceeded))

	DescribeTable("reports distinct setup stages", func(stage string) {
		failure = stage
		if stage == "build" {
			spec.Image = ""
			spec.BuildInputs = map[string][]byte{"Dockerfile": []byte("FROM scratch\n")}
			sum := sha256.Sum256(spec.BuildInputs["Dockerfile"])
			spec.Checksums = map[string]string{"Dockerfile": fmt.Sprintf("%x", sum)}
		}
		out, err := session.StartFixture(context.Background(), spec)
		var stageErr *FixtureError
		Expect(errors.As(err, &stageErr)).To(BeTrue())
		Expect(stageErr.Stage).To(Equal(stage))
		Expect(err.Error()).NotTo(ContainSubstring("secret"))
		Expect(out.Diagnostics).NotTo(BeEmpty())
		if stage == "seed" || stage == "readiness" {
			Expect(session.containers).To(HaveKey("fixture-id"))
		} else {
			Expect(session.containers).To(BeEmpty())
		}
	}, Entry("pull", "pull"), Entry("build", "build"), Entry("seed", "seed"), Entry("readiness", "readiness"))
})

type fixtureRoundTrip func(*http.Request) (*http.Response, error)

func (f fixtureRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var _ = Describe("partial fixture acquisition evidence", func() {
	It("registers an ID received before the create response is truncated", func() {
		var got string
		id, err := fixtureCreateID(strings.NewReader(`{"Id":"exact-id","Warnings":`), func(value string) error { got = value; return nil })
		Expect(err).To(HaveOccurred())
		Expect(id).To(Equal("exact-id"))
		Expect(got).To(Equal("exact-id"))
	})
})

var _ = Describe("fixture log evidence", func() {
	frame := func(stream byte, data string) []byte {
		var header [8]byte
		header[0] = stream
		binary.BigEndian.PutUint32(header[4:], uint32(len(data)))
		return append(header[:], []byte(data)...)
	}
	It("redacts secrets split across Docker frames on one stream", func() {
		raw := append(frame(1, "before sec"), frame(1, "ret after")...)
		logs, err := fixtureLogs(bytes.NewReader(raw), []string{"secret"})
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).To(Equal("before [REDACTED] after"))
	})
	It("redacts a secret spanning the output limit before truncation", func() {
		prefix := strings.Repeat("x", (64<<10)-3)
		raw := append(frame(1, prefix+"sec"), frame(1, "ret trailing")...)
		logs, err := fixtureLogs(bytes.NewReader(raw), []string{"secret"})
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).NotTo(ContainSubstring("sec"))
		Expect(len(logs)).To(BeNumerically("<=", 64<<10))
	})
	It("redacts a secret split by an interleaved frame on the other stream", func() {
		raw := append(frame(1, "sec"), frame(2, "noise")...)
		raw = append(raw, frame(1, "ret")...)
		logs, err := fixtureLogs(bytes.NewReader(raw), []string{"secret"})
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).To(Equal("[REDACTED]\nnoise"))
	})
	It("marks truncation and withholds a partial secret at the end", func() {
		raw := strings.Repeat("x", 64<<10) + "sec"
		logs, err := fixtureLogs(strings.NewReader(raw), []string{"secret"})
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).To(ContainSubstring("[logs truncated]"))
		Expect(logs).NotTo(ContainSubstring("sec"))
	})
	It("redacts complete overlapping secrets at a truncated boundary", func() {
		secret := "aba"
		raw := strings.Repeat("x", (64<<10)-3) + secret + strings.Repeat("x", 100)
		logs, err := fixtureLogs(strings.NewReader(raw), []string{secret})
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).NotTo(ContainSubstring("aba"))
		Expect(logs).NotTo(ContainSubstring("xxab"))
		Expect(logs).To(ContainSubstring("[logs truncated]"))
	})
	DescribeTable("marks truncation without leaking a long secret prefix after earlier replacements", func(framed bool) {
		secret := strings.Repeat("secret-value-", 24)
		prefix := secret[:100]
		retained := (64 << 10) + len(secret)
		if !framed {
			retained++
		}
		earlier := strings.Repeat(secret, 100)
		payload := earlier + strings.Repeat("x", retained-len(earlier)-len(prefix)) + prefix + secret[100:] + "tail"
		var source io.Reader = strings.NewReader(payload)
		if framed {
			source = bytes.NewReader(frame(1, payload))
		}
		logs, err := fixtureLogs(source, []string{secret})
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).To(ContainSubstring("[logs truncated]"))
		Expect(logs).To(ContainSubstring("[REDACTED]"))
		Expect(logs).NotTo(ContainSubstring(prefix))
	}, Entry("plain output", false), Entry("framed output", true))
	It("preserves and redacts plain TTY output", func() {
		logs, err := fixtureLogs(strings.NewReader("plain secret"), []string{"secret"})
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).To(Equal("plain [REDACTED]"))
	})
	It("rejects truncated multiplexed frames", func() {
		raw := frame(1, "sensitive")
		_, err := fixtureLogs(bytes.NewReader(raw[:len(raw)-1]), []string{"sensitive"})
		Expect(err).To(HaveOccurred())
	})
})
