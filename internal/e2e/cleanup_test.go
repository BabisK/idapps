package e2e

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("session cleanup", func() {
	var server *httptest.Server
	var session *Session
	var mu sync.Mutex
	var requests []string
	var engineID, volumeCreated string
	var containerInspectStatus, volumeInspectStatus, containerDeleteStatus int
	var logsMissing, blockLogs bool
	var logData []byte
	var containerDeleteQuery string
	var containerLabels, volumeLabels map[string]string
	var options CleanupOptions
	BeforeEach(func() {
		engineID = "engine-1"
		volumeCreated = "first"
		requests = nil
		containerInspectStatus, volumeInspectStatus, containerDeleteStatus = http.StatusOK, http.StatusOK, http.StatusNoContent
		logsMissing, blockLogs = false, false
		logData = []byte("known-secret")
		containerDeleteQuery = ""
		containerLabels = map[string]string{"io.idapps.installation": "installation", "io.idapps.app": "app"}
		volumeLabels = map[string]string{"io.idapps.installation": "installation", "io.idapps.app": "app"}
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			requests = append(requests, r.Method+" "+r.URL.Path)
			switch {
			case r.URL.Path == "/info":
				fmt.Fprintf(w, `{"ID":%q}`, engineID)
			case strings.HasSuffix(r.URL.Path, "/logs"):
				if logsMissing {
					http.NotFound(w, r)
					return
				}
				if blockLogs {
					<-r.Context().Done()
					return
				}
				_, _ = w.Write(logData)
			case r.Method == "GET" && r.URL.Path == "/containers/c1/json":
				if containerInspectStatus != http.StatusOK {
					w.WriteHeader(containerInspectStatus)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"Id": "c1", "Config": map[string]any{"Labels": containerLabels}})
			case r.Method == "GET" && r.URL.Path == "/volumes/v1":
				if volumeInspectStatus != http.StatusOK {
					w.WriteHeader(volumeInspectStatus)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"Name": "v1", "CreatedAt": volumeCreated, "Labels": volumeLabels})
			case r.Method == "DELETE" && r.URL.Path == "/containers/c1":
				containerDeleteQuery = r.URL.RawQuery
				w.WriteHeader(containerDeleteStatus)
			case r.Method == "DELETE":
				w.WriteHeader(http.StatusNoContent)
			default:
				http.NotFound(w, r)
			}
		}))
		addr := server.Listener.Addr().String()
		tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		}}
		session = &Session{EngineID: "engine-1", Installation: "installation", client: &http.Client{Transport: tr}, transport: tr, drained: make(chan struct{}), containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		options = CleanupOptions{FenceTimeout: time.Second, DiagnosticTimeout: time.Second, RemovalTimeout: time.Second, Redact: []string{"known-secret"}}
	})
	AfterEach(func() { server.Close() })
	It("collects redacted logs before removing acquired resources", func() {
		done, e := session.beginAcquisition()
		Expect(e).NotTo(HaveOccurred())
		Expect(session.recordContainer("c1", "app", false)).To(Succeed())
		Expect(session.recordVolume("v1", "app", true, map[string]string{"io.idapps.installation": "installation", "io.idapps.app": "app"}, "first")).To(Succeed())
		done()
		result, err := session.Cleanup(options)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Diagnostics).To(HaveLen(1))
		Expect(*result.Diagnostics[0].Details).To(Equal("[REDACTED]"))
		Expect(result.Diagnostics[0].Message).To(Equal("container logs c1"))
		mu.Lock()
		defer mu.Unlock()
		Expect(requests).To(ContainElements("GET /containers/c1/logs", "DELETE /containers/c1", "DELETE /volumes/v1"))
		Expect(containerDeleteQuery).To(Equal("force=1&v=1"))
		Expect(strings.Index(strings.Join(requests, ","), "GET /containers/c1/logs")).To(BeNumerically("<", strings.Index(strings.Join(requests, ","), "DELETE /containers/c1")))
	})
	It("refuses a replacement volume while continuing safe container cleanup", func() {
		done, e := session.beginAcquisition()
		Expect(e).NotTo(HaveOccurred())
		Expect(session.recordContainer("c1", "app", false)).To(Succeed())
		Expect(session.recordVolume("v1", "app", true, map[string]string{"io.idapps.installation": "installation", "io.idapps.app": "app"}, "first")).To(Succeed())
		volumeCreated = "replacement"
		done()
		_, err := session.Cleanup(options)
		Expect(err).To(MatchError(ContainSubstring("ownership changed")))
		mu.Lock()
		defer mu.Unlock()
		Expect(requests).To(ContainElement("DELETE /containers/c1"))
		Expect(requests).NotTo(ContainElement("DELETE /volumes/v1"))
	})
	It("refuses all deletion when the engine changes", func() {
		done, e := session.beginAcquisition()
		Expect(e).NotTo(HaveOccurred())
		Expect(session.recordContainer("c1", "", true)).To(Succeed())
		engineID = "other"
		done()
		_, err := session.Cleanup(options)
		Expect(err).To(HaveOccurred())
		mu.Lock()
		defer mu.Unlock()
		Expect(strings.Join(requests, ",")).NotTo(ContainSubstring("DELETE"))
	})
	It("does not remove anything when acquisition cannot drain", func() {
		done, err := session.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		defer done()
		Expect(session.recordContainer("c1", "", true)).To(Succeed())
		options.FenceTimeout = 10 * time.Millisecond
		_, err = session.Cleanup(options)
		Expect(err).To(MatchError(ContainSubstring("acquisition fence")))
		mu.Lock()
		defer mu.Unlock()
		Expect(requests).To(BeEmpty())
	})
	It("rejects volume responses without acquisition proof", func() {
		done, e := session.beginAcquisition()
		Expect(e).NotTo(HaveOccurred())
		defer done()
		labels := map[string]string{"io.idapps.installation": "installation", "io.idapps.app": "app"}
		Expect(session.recordVolume("v1", "app", false, labels, "first")).NotTo(Succeed())
		Expect(session.recordVolume("v1", "app", true, labels, "")).NotTo(Succeed())
		Expect(session.recordVolume("v1", "app", true, map[string]string{}, "first")).NotTo(Succeed())
	})
	It("treats resources already absent as cleaned without deleting them", func() {
		done, err := session.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		Expect(session.recordContainer("c1", "app", false)).To(Succeed())
		Expect(session.recordVolume("v1", "app", true, map[string]string{"io.idapps.installation": "installation", "io.idapps.app": "app"}, "first")).To(Succeed())
		done()
		logsMissing = true
		containerInspectStatus = http.StatusNotFound
		volumeInspectStatus = http.StatusNotFound
		result, err := session.Cleanup(options)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Diagnostics).To(BeEmpty())
		mu.Lock()
		defer mu.Unlock()
		Expect(strings.Join(requests, ",")).NotTo(ContainSubstring("DELETE"))
	})
	DescribeTable("reports unexpected cleanup API errors and continues independent removal", func(inspection bool) {
		done, err := session.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		Expect(session.recordContainer("c1", "app", false)).To(Succeed())
		Expect(session.recordVolume("v1", "app", true, map[string]string{"io.idapps.installation": "installation", "io.idapps.app": "app"}, "first")).To(Succeed())
		done()
		if inspection {
			containerInspectStatus = http.StatusInternalServerError
		} else {
			containerDeleteStatus = http.StatusInternalServerError
		}
		result, err := session.Cleanup(options)
		Expect(err).To(HaveOccurred())
		Expect(result.Diagnostics).To(HaveLen(1))
		Expect(err.Error()).To(ContainSubstring("500"))
		mu.Lock()
		defer mu.Unlock()
		Expect(requests).To(ContainElement("DELETE /volumes/v1"))
		if inspection {
			Expect(requests).NotTo(ContainElement("DELETE /containers/c1"))
		}
	}, Entry("inspection failure", true), Entry("removal failure", false))
	It("uses fresh deadlines after cancellation and preserves setup and cleanup errors", func() {
		scenario, cancel := context.WithCancel(context.Background())
		done, err := session.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		Expect(session.recordContainer("c1", "app", false)).To(Succeed())
		cancel()
		setupErr := scenario.Err()
		done()
		blockLogs = true
		options.DiagnosticTimeout = 20 * time.Millisecond
		_, cleanupErr := session.Cleanup(options)
		Expect(cleanupErr).To(HaveOccurred())
		combined := errors.Join(setupErr, cleanupErr)
		Expect(errors.Is(combined, context.Canceled)).To(BeTrue())
		Expect(combined.Error()).To(ContainSubstring("logs c1"))
		mu.Lock()
		defer mu.Unlock()
		Expect(requests).To(ContainElement("DELETE /containers/c1"))
	})

	It("redacts secrets split across Docker log frames", func() {
		var framed bytes.Buffer
		for _, part := range []string{"known-", "secret"} {
			var header [8]byte
			header[0] = 1
			binary.BigEndian.PutUint32(header[4:], uint32(len(part)))
			framed.Write(header[:])
			framed.WriteString(part)
		}
		logData = framed.Bytes()
		done, err := session.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		Expect(session.recordContainer("c1", "app", false)).To(Succeed())
		done()
		result, err := session.Cleanup(options)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Diagnostics).To(HaveLen(1))
		Expect(*result.Diagnostics[0].Details).To(Equal("[REDACTED]"))
	})

	DescribeTable("refuses missing or mismatched ownership labels while removing independent resources", func(container bool, label, value string) {
		done, err := session.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		Expect(session.recordContainer("c1", "app", false)).To(Succeed())
		Expect(session.recordVolume("v1", "app", true, map[string]string{"io.idapps.installation": "installation", "io.idapps.app": "app"}, "first")).To(Succeed())
		done()
		labels := volumeLabels
		if container {
			labels = containerLabels
		}
		if value == "" {
			delete(labels, label)
		} else {
			labels[label] = value
		}
		_, err = session.Cleanup(options)
		Expect(err).To(MatchError(ContainSubstring("ownership changed")))
		mu.Lock()
		defer mu.Unlock()
		if container {
			Expect(requests).NotTo(ContainElement("DELETE /containers/c1"))
			Expect(requests).To(ContainElement("DELETE /volumes/v1"))
		} else {
			Expect(requests).NotTo(ContainElement("DELETE /volumes/v1"))
			Expect(requests).To(ContainElement("DELETE /containers/c1"))
		}
	},
		Entry("container missing installation", true, "io.idapps.installation", ""), Entry("container wrong installation", true, "io.idapps.installation", "foreign"), Entry("container missing app", true, "io.idapps.app", ""), Entry("container wrong app", true, "io.idapps.app", "foreign"),
		Entry("volume missing installation", false, "io.idapps.installation", ""), Entry("volume wrong installation", false, "io.idapps.installation", "foreign"), Entry("volume missing app", false, "io.idapps.app", ""), Entry("volume wrong app", false, "io.idapps.app", "foreign"))

})
