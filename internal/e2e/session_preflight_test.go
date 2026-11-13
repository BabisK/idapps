package e2e

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/BabisK/idapps/internal/catalogue"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("session service preflight", func() {
	It("recognizes the launcher's explicit, implicit and app-link forms", func() {
		name, args := serviceInvocation("/tmp/idapps", []string{"run", "redis", "start"})
		Expect(name).To(Equal("redis"))
		Expect(args).To(Equal([]string{"start"}))
		name, args = serviceInvocation("/tmp/idapps", []string{"redis", "start"})
		Expect(name).To(Equal("redis"))
		Expect(args).To(Equal([]string{"start"}))
		name, args = serviceInvocation("/tmp/redis", []string{"start"})
		Expect(name).To(Equal("redis"))
		Expect(args).To(Equal([]string{"start"}))
		name, _ = serviceInvocation("/tmp/idapps", []string{"list"})
		Expect(name).To(BeEmpty())
	})
	It("refuses foreign names and preserves previously acquired resources", func() {
		var mode string
		var mutations atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				mutations.Add(1)
				http.Error(w, "mutation", 500)
				return
			}
			switch {
			case strings.HasPrefix(r.URL.Path, "/containers/"):
				if mode == "container" || mode == "owned" {
					fmt.Fprint(w, `{"Id":"exact","Config":{"Labels":{"io.idapps.installation":"install","io.idapps.app":"app"}},"State":{"Running":false}}`)
					return
				}
			case strings.HasPrefix(r.URL.Path, "/volumes/"):
				if mode == "volume" || mode == "owned" {
					fmt.Fprint(w, `{"Name":"data","CreatedAt":"time","Labels":{"io.idapps.installation":"install","io.idapps.app":"app"}}`)
					return
				}
			}
			http.NotFound(w, r)
		}))
		defer server.Close()
		transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(server.URL, "http://"))
		}}
		s := &Session{Installation: "install", client: &http.Client{Transport: transport}, containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		app := catalogue.App{ContainerName: "service", Mounts: []catalogue.Mount{{Type: "volume", Name: "data"}}}
		mode = "container"
		Expect(s.preflightService(context.Background(), "app", app, nil)).To(MatchError(ContainSubstring("container collision")))
		mode = "volume"
		Expect(s.preflightService(context.Background(), "app", app, nil)).To(MatchError(ContainSubstring("volume collision")))
		mode = "owned"
		s.containers["exact"] = containerOwnership{app: "app"}
		s.volumes["data"] = volumeOwnership{app: "app", createdAt: "time"}
		Expect(s.preflightService(context.Background(), "app", app, nil)).To(Succeed())
		s.volumes["data"] = volumeOwnership{app: "app", createdAt: "other"}
		Expect(s.preflightService(context.Background(), "app", app, []string{"clean"})).To(MatchError(ContainSubstring("volume collision")))
		Expect(mutations.Load()).To(BeZero())
	})
	DescribeTable("refuses an occupied fixed port without engine mutation", func(protocol string) {
		var port int
		if protocol == "tcp" {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			Expect(err).NotTo(HaveOccurred())
			defer l.Close()
			port = l.Addr().(*net.TCPAddr).Port
		} else {
			l, err := net.ListenPacket("udp", "127.0.0.1:0")
			Expect(err).NotTo(HaveOccurred())
			defer l.Close()
			port = l.LocalAddr().(*net.UDPAddr).Port
		}
		var mutations atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				mutations.Add(1)
			}
			http.NotFound(w, r)
		}))
		defer server.Close()
		transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(server.URL, "http://"))
		}}
		s := &Session{client: &http.Client{Transport: transport}, containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		app := catalogue.App{ContainerName: "service", Ports: []catalogue.Port{{HostIP: "127.0.0.1", HostPort: port, Protocol: protocol}}}
		Expect(s.preflightService(context.Background(), "app", app, nil)).To(MatchError(ContainSubstring(strconv.Itoa(port))))
		Expect(mutations.Load()).To(BeZero())
	}, Entry("TCP", "tcp"), Entry("UDP", "udp"))
})
