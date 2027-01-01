package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
 "time"

	"github.com/eumorphon/idapps/internal/engine"
	"github.com/eumorphon/idapps/internal/update"
)

// Session binds all acquisition and cleanup to one isolated installation and engine.
// It does not contact Docker until explicitly constructed.
type Session struct {
	State        *Isolation
	endpoint     engine.Endpoint
	EngineID     string
	Installation string
	client       *http.Client
	transport    *http.Transport
	mu           sync.Mutex
	closing      bool
	pending      int
	drained      chan struct{}
	containers   map[string]containerOwnership
	volumes      map[string]volumeOwnership
	helpers      map[string]os.FileInfo
}

type volumeOwnership struct{ app, createdAt string }

type containerOwnership struct {
	app          string
	anonymous    bool
	suppressLogs bool
}

// NewSession requires fresh isolated installation state and a reachable local engine.
func NewSession(ctx context.Context, state *Isolation) (*Session, error) {
	if state == nil || state.ownedRoot == "" || state.Root != state.ownedRoot {
		return nil, fmt.Errorf("owned isolation required")
	}
	for _, dir := range []string{"home", "cache", "config", "data", "docker"} {
		if err := isolatedDir(state.Root, filepath.Join(state.Root, dir)); err != nil {
			return nil, fmt.Errorf("invalid isolated %s directory: %w", dir, err)
		}
	}
	if state.Paths.Config != filepath.Join(state.Root, "config", "idapps") || state.Paths.Cache != filepath.Join(state.Root, "cache", "idapps", "catalogues") || state.Paths.Bin != filepath.Join(state.Root, "data", "idapps", "bin") {
		return nil, fmt.Errorf("invalid isolated state paths")
	}
	u, err := url.Parse(state.Endpoint.Host)
	if err != nil || u.Scheme != "unix" || u.Host != "" || !filepath.IsAbs(u.Path) || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("session requires a local Unix Docker endpoint")
	}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", u.Path)
	}}
	s := &Session{State: state, endpoint: state.Endpoint, client: &http.Client{Transport: tr}, transport: tr, drained: make(chan struct{}), containers: map[string]containerOwnership{}, volumes: map[string]volumeOwnership{}, helpers: map[string]os.FileInfo{}}
	id, err := s.engineIdentity(ctx)
	if err != nil {
		tr.CloseIdleConnections()
		return nil, err
	}
	s.EngineID = id
	store, err := update.NewStore(state.Paths, "0.0.0")
	if err != nil {
		tr.CloseIdleConnections()
		return nil, err
	}
	err = store.WithLock(ctx, func() error {
		if _, e := os.Lstat(filepath.Join(state.Paths.Config, "identity.json")); !os.IsNotExist(e) {
			if e == nil {
				return fmt.Errorf("installation identity already exists")
			}
			return e
		}
		identity, e := store.Identity()
		if e != nil {
			return e
		}
		s.Installation = identity.Installation
		return nil
	})
	if err != nil {
		tr.CloseIdleConnections()
		return nil, fmt.Errorf("create isolated installation identity: %w", err)
	}
	return s, nil
}

func (s *Session) request(ctx context.Context, method, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	if err != nil {
		return nil, err
	}
	return s.client.Do(req)
}
func (s *Session) engineIdentity(ctx context.Context) (string, error) {
	resp, err := s.request(ctx, http.MethodGet, "/info")
	if err != nil {
		return "", fmt.Errorf("Docker engine unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Docker engine info returned HTTP %d", resp.StatusCode)
	}
	var info struct {
		ID string `json:"ID"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&info); err != nil || strings.TrimSpace(info.ID) == "" {
		return "", fmt.Errorf("Docker engine has no stable identity")
	}
	return info.ID, nil
}
func (s *Session) sameEngine(ctx context.Context) error {
	id, err := s.engineIdentity(ctx)
	if err != nil {
		return err
	}
	if id != s.EngineID {
		return fmt.Errorf("Docker engine identity changed")
	}
	return nil
}

// beginAcquisition fences work that can create resources. Its returned function
// must be called after every possible response has been registered.
func (s *Session) beginAcquisition() (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return nil, fmt.Errorf("session is closing")
	}
	s.pending++
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.pending--
			if s.closing && s.pending == 0 {
				close(s.drained)
			}
		})
	}, nil
}
func (s *Session) fence(ctx context.Context) error {
	s.mu.Lock()
	if !s.closing {
		s.closing = true
		if s.pending == 0 {
			close(s.drained)
		}
	}
	done := s.drained
	s.mu.Unlock()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("acquisition fence: %w", ctx.Err())
	}
}

// recordContainer is called only with an exact ID returned by this session's
// acquisition request. Service registrations additionally require its app label.
func (s *Session) recordContainer(id, app string, anonymous bool, suppressLogs ...bool) error {
	if id == "" || (!anonymous && app == "") {
		return fmt.Errorf("incomplete container acquisition evidence")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == 0 {
		return fmt.Errorf("container registration outside acquisition")
	}
	if previous, ok := s.containers[id]; ok && previous != (containerOwnership{app: app, anonymous: anonymous, suppressLogs: len(suppressLogs) != 0 && suppressLogs[0]}) {
		return fmt.Errorf("conflicting container acquisition evidence")
	}
	s.containers[id] = containerOwnership{app: app, anonymous: anonymous, suppressLogs: len(suppressLogs) != 0 && suppressLogs[0]}
	return nil
}

// recordVolume requires actual create-response labels, never just a name or a
// preflight absence check. Callers must also prove preflight absence.
func (s *Session) recordVolume(name, app string, absent bool, labels map[string]string, createdAt string) error {
	if name == "" || app == "" || createdAt == "" || !absent || labels["io.idapps.installation"] != s.Installation || labels["io.idapps.app"] != app {
		return fmt.Errorf("unproven volume acquisition")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == 0 {
		return fmt.Errorf("volume registration outside acquisition")
	}
	if previous, ok := s.volumes[name]; ok && previous != (volumeOwnership{app, createdAt}) {
		return fmt.Errorf("conflicting volume acquisition evidence")
	}
	s.volumes[name] = volumeOwnership{app, createdAt}
	return nil
}

// recordHelper records an already-created file or socket under the owned state
// tree. Its identity is checked again before removal.
func (s *Session) recordHelper(path string, allowDir ...bool) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("helper path must be absolute")
	}
	if err := isolatedDir(s.State.Root, filepath.Dir(path)); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() && info.Mode()&os.ModeSocket == 0 && !(len(allowDir) != 0 && allowDir[0] && info.IsDir()) {
		return fmt.Errorf("helper is not a regular file or socket")
	}
	if runtime.GOOS == "windows" {
		// A path-based stat can defer resolving the file ID until SameFile.
		// Capture the identity from a handle while the helper is registered.
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		opened, err := file.Stat()
		if err != nil {
			return err
		}
		if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
			return fmt.Errorf("helper %s changed during registration", path)
		}
		info = opened
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == 0 {
		return fmt.Errorf("helper registration outside acquisition")
	}
	if s.helpers == nil {
		s.helpers = map[string]os.FileInfo{}
	}
	s.helpers[path] = info
	return nil
}

// waitForAppContainersRemoved waits for the selected app's recorded service
// containers to disappear. It never removes or adopts Docker resources.
func (s *Session) waitForAppContainersRemoved(ctx context.Context, app string) error {
	s.mu.Lock()
	var ids []string
	for id, owner := range s.containers {
		if owner.app == app && !owner.anonymous {
			ids = append(ids, id)
		}
	}
	s.mu.Unlock()
	if len(ids) == 0 {
		return fmt.Errorf("no tracked service container for %s", app)
	}
	if err := s.sameEngine(ctx); err != nil {
		return err
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for _, id := range ids {
		for {
			resp, err := s.request(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json")
			if err != nil {
				return fmt.Errorf("inspect container %s: %w", id, err)
			}
			resp.Body.Close()
			if resp.StatusCode == http.StatusNotFound {
				break
			}
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("inspect container %s: HTTP %d", id, resp.StatusCode)
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("wait for container %s removal: %w", id, ctx.Err())
			case <-ticker.C:
			}
		}
	}
	return nil
}
