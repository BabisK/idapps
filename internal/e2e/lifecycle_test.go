package e2e

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/eumorphon/idapps/internal/engine"
	"github.com/eumorphon/idapps/internal/storage"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("session acquisition", func() {
	It("binds a fresh installation to the selected engine and refuses reuse", func() {
		if runtime.GOOS == "windows" {
			Skip("session acquisition requires a Unix Docker endpoint")
		}
		root := GinkgoT().TempDir()
		for _, d := range []string{"home", "cache", "config", "data", "docker"} {
			Expect(os.Mkdir(filepath.Join(root, d), 0700)).To(Succeed())
		}
		socket := filepath.Join(root, "engine.sock")
		listener, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/info" {
				fmt.Fprint(w, `{"ID":"engine-1"}`)
				return
			}
			http.NotFound(w, r)
		})}
		go srv.Serve(listener)
		defer srv.Close()
		state := &Isolation{Root: root, ownedRoot: root, Endpoint: engine.Endpoint{Host: "unix://" + socket}, Paths: storage.Paths{Cache: filepath.Join(root, "cache", "idapps", "catalogues"), Config: filepath.Join(root, "config", "idapps"), Bin: filepath.Join(root, "data", "idapps", "bin")}}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		session, err := NewSession(ctx, state)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.EngineID).To(Equal("engine-1"))
		Expect(session.Installation).To(HaveLen(32))
		_, err = NewSession(ctx, state)
		Expect(err).To(MatchError(ContainSubstring("identity already exists")))
		_, err = session.Cleanup(CleanupOptions{FenceTimeout: time.Second, DiagnosticTimeout: time.Second, RemovalTimeout: time.Second})
		Expect(err).NotTo(HaveOccurred())
	})
	It("fails when the endpoint has no stable engine identity", func() {
		if runtime.GOOS == "windows" {
			Skip("session acquisition requires a Unix Docker endpoint")
		}
		root := GinkgoT().TempDir()
		for _, d := range []string{"home", "cache", "config", "data", "docker"} {
			Expect(os.Mkdir(filepath.Join(root, d), 0700)).To(Succeed())
		}
		socket := filepath.Join(root, "engine.sock")
		l, err := net.Listen("unix", socket)
		Expect(err).NotTo(HaveOccurred())
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"ID":""}`) })}
		go srv.Serve(l)
		defer srv.Close()
		state := &Isolation{Root: root, ownedRoot: root, Endpoint: engine.Endpoint{Host: "unix://" + socket}, Paths: storage.Paths{Cache: filepath.Join(root, "cache", "idapps", "catalogues"), Config: filepath.Join(root, "config", "idapps"), Bin: filepath.Join(root, "data", "idapps", "bin")}}
		_, err = NewSession(context.Background(), state)
		Expect(err).To(MatchError(ContainSubstring("stable identity")))
		_, err = os.Stat(state.Paths.Config)
		Expect(os.IsNotExist(err)).To(BeTrue())
	})
	It("removes only the registered helper file and preserves a replacement", func() {
		root := GinkgoT().TempDir()
		state := &Isolation{Root: root, ownedRoot: root}
		path := filepath.Join(root, "helper")
		other := filepath.Join(root, "other")
		Expect(os.WriteFile(path, []byte("owned"), 0600)).To(Succeed())
		Expect(os.WriteFile(other, []byte("unrelated"), 0600)).To(Succeed())
		s := &Session{State: state, drained: make(chan struct{}), helpers: map[string]os.FileInfo{}}
		done, err := s.beginAcquisition()
		Expect(err).NotTo(HaveOccurred())
		Expect(s.recordHelper(path)).To(Succeed())
		done()
		Expect(os.Rename(path, path+".old")).To(Succeed())
		Expect(os.WriteFile(path, []byte("replacement"), 0600)).To(Succeed())
		Expect(s.removeHelper(path, s.helpers[path])).To(MatchError(ContainSubstring("replaced")))
		data, err := os.ReadFile(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(data)).To(Equal("replacement"))
		Expect(other).To(BeAnExistingFile())
	})

})
