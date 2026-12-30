package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/eumorphon/idapps/internal/catalogue"
	"github.com/eumorphon/idapps/internal/storage"
	"github.com/eumorphon/idapps/internal/update"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("session service preflight", func() {
	It("checks saved management resources even when the catalogue snapshot is unavailable", func() {
		dir := GinkgoT().TempDir()
		paths := storage.Paths{Config: filepath.Join(dir, "config", "idapps"), Cache: filepath.Join(dir, "cache", "idapps", "catalogues"), Bin: filepath.Join(dir, "data", "idapps", "bin")}
		Expect(os.MkdirAll(paths.Config, 0700)).To(Succeed())
		store, err := update.NewStore(paths, "0.0.0")
		Expect(err).NotTo(HaveOccurred())
		b, err := os.ReadFile("../../catalogue/redis/app.json")
		Expect(err).NotTo(HaveOccurred())
		var app catalogue.App
		Expect(json.Unmarshal(b, &app)).To(Succeed())
		id, err := store.Identity()
		Expect(err).NotTo(HaveOccurred())
		Expect(store.SaveResources(id, map[string]update.ServiceRecord{"redis": {App: "redis", Engine: "engine", Definition: app}})).To(Succeed())
		var volumeMode atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, "/containers/redis/") && !volumeMode.Load() {
				fmt.Fprint(w, `{"Id":"foreign","Config":{"Labels":{}},"State":{"Running":false}}`)
				return
			}
			if strings.Contains(r.URL.Path, "/volumes/redis") && volumeMode.Load() {
				fmt.Fprint(w, `{"Name":"redis","CreatedAt":"foreign","Labels":{}}`)
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()
		tr := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(server.URL, "http://"))
		}}
		session := &Session{State: &Isolation{Paths: paths}, Installation: id.Installation, client: &http.Client{Transport: tr}, containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		for _, verb := range []string{"stop", "clean", "logs"} {
			Expect(session.preflightInvocation(context.Background(), "idapps", []string{"redis", verb})).To(MatchError(ContainSubstring("container collision")))
		}
		Expect(os.WriteFile(filepath.Join(paths.Config, "state.json"), []byte("corrupt"), 0600)).To(Succeed())
		volumeMode.Store(true)
		Expect(session.preflightInvocation(context.Background(), "idapps", []string{"redis", "clean"})).To(MatchError(ContainSubstring("volume collision")))
		Expect(session.preflightInvocation(context.Background(), "idapps", []string{"redis", "start"})).To(MatchError(ContainSubstring("catalogue")))
	})
	DescribeTable("uses the persisted service definition with a valid changed catalogue", func(retired bool) {
		dir := GinkgoT().TempDir()
		paths := storage.Paths{Config: filepath.Join(dir, "config", "idapps"), Cache: filepath.Join(dir, "cache", "idapps", "catalogues"), Bin: filepath.Join(dir, "data", "idapps", "bin")}
		store, err := update.NewStore(paths, "0.0.0")
		Expect(err).NotTo(HaveOccurred())
		b, err := os.ReadFile("../../catalogue/redis/app.json")
		Expect(err).NotTo(HaveOccurred())
		var saved catalogue.App
		Expect(json.Unmarshal(b, &saved)).To(Succeed())
		var archive bytes.Buffer
		zw := zip.NewWriter(&archive)
		err = filepath.WalkDir("../../catalogue", func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			rel, e := filepath.Rel("../../catalogue", path)
			if e != nil {
				return e
			}
			if retired && filepath.ToSlash(rel) == "redis/app.json" {
				return nil
			}
			data, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			if !retired && filepath.ToSlash(rel) == "redis/app.json" {
				var changed map[string]any
				if e = json.Unmarshal(data, &changed); e != nil {
					return e
				}
				changed["containerName"] = "changed-redis"
				changed["mounts"].([]any)[0].(map[string]any)["name"] = "changed-data"
				data, e = json.Marshal(changed)
				if e != nil {
					return e
				}
			}
			w, e := zw.Create("repo/catalogue/" + filepath.ToSlash(rel))
			if e != nil {
				return e
			}
			_, e = w.Write(data)
			return e
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(zw.Close()).To(Succeed())
		sum := sha256.Sum256(archive.Bytes())
		generation := &update.Generation{Commit: strings.Repeat("a", 40), SHA256: hex.EncodeToString(sum[:]), Bytes: archive.Bytes()}
		binary := filepath.Join(dir, "idapps")
		Expect(os.WriteFile(binary, []byte("candidate"), 0700)).To(Succeed())
		Expect(store.WithLock(context.Background(), func() error { return store.Activate(generation, binary) })).To(Succeed())
		id, err := store.Identity()
		Expect(err).NotTo(HaveOccurred())
		Expect(store.SaveResources(id, map[string]update.ServiceRecord{"redis": {App: "redis", Engine: "engine", Definition: saved}})).To(Succeed())
		var volumeMode atomic.Bool
		seen := make(chan string, 10)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen <- r.URL.Path
			if r.URL.Path == "/containers/redis/json" && !volumeMode.Load() {
				fmt.Fprint(w, `{"Id":"foreign","Config":{"Labels":{}},"State":{"Running":false}}`)
				return
			}
			if r.URL.Path == "/volumes/redis" && volumeMode.Load() {
				fmt.Fprint(w, `{"Name":"redis","CreatedAt":"foreign","Labels":{}}`)
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()
		tr := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(server.URL, "http://"))
		}}
		session := &Session{State: &Isolation{Paths: paths}, Installation: id.Installation, client: &http.Client{Transport: tr}, containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}}
		for _, verb := range []string{"stop", "clean", "logs"} {
			Expect(session.preflightInvocation(context.Background(), "idapps", []string{"redis", verb})).To(MatchError(ContainSubstring("container collision")))
			Expect(<-seen).To(Equal("/containers/redis/json"))
		}
		volumeMode.Store(true)
		for _, verb := range []string{"stop", "clean", "logs"} {
			Expect(session.preflightInvocation(context.Background(), "idapps", []string{"redis", verb})).To(MatchError(ContainSubstring("volume collision")))
			Expect(<-seen).To(Equal("/containers/redis/json"))
			Expect(<-seen).To(Equal("/volumes/redis"))
		}
	}, Entry("retired service", true), Entry("changed container and volume", false))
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
