package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/eumorphon/idapps/internal/engine"
)

var errAcquiredContainerGone = errors.New("acquired container already removed")

// Observation identifies the image allocated to a created container, even if it is later removed.
type Observation struct {
	ContainerID string
	Image       Image
	Err         error
}
type observer struct {
	listener       net.Listener
	server         *http.Server
	transport      *http.Transport
	mu             sync.Mutex
	observations   []Observation
	connections    map[net.Conn]bool
	cancel         context.CancelFunc
	done           sync.WaitGroup
	closing        bool
	session        *Session
	acquisitionErr error
}

func startObserver(dir string, endpoint engine.Endpoint) (*observer, string, error) {
	return startObserverWithSession(dir, endpoint, nil)
}

func startObserverWithSession(dir string, endpoint engine.Endpoint, session *Session) (*observer, string, error) {
	u, err := url.Parse(endpoint.Host)
	if err != nil || u.Scheme != "unix" || u.Host != "" || !filepath.IsAbs(u.Path) || u.RawQuery != "" || u.Fragment != "" {
		return nil, "", fmt.Errorf("observation requires a local Unix socket")
	}
	socket := filepath.Join(dir, "docker.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		return nil, "", err
	}
	if err = os.Chmod(socket, 0600); err != nil {
		l.Close()
		return nil, "", err
	}
	base, cancel := context.WithCancel(context.Background())
	o := &observer{listener: l, connections: make(map[net.Conn]bool), cancel: cancel, session: session}
	o.transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", u.Path)
		if err == nil {
			o.mu.Lock()
			o.connections[conn] = true
			o.mu.Unlock()
		}
		return conn, err
	}}
	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: "docker"})
	proxy.Transport = o.transport
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		if idx, ok := r.Context().Value(observationKey{}).(int); ok {
			o.mu.Lock()
			obs := &o.observations[idx]
			if obs.Err == nil || obs.Err.Error() == "container create pending" {
				obs.Err = fmt.Errorf("container create transport: %w", err)
			}
			o.mu.Unlock()
		}
		if o.session != nil && r.Method == "POST" && (strings.HasSuffix(r.URL.Path, "/containers/create") || strings.HasSuffix(r.URL.Path, "/volumes/create")) {
			unresolved := true
			if idx, ok := r.Context().Value(observationKey{}).(int); ok {
				o.mu.Lock()
				unresolved = o.observations[idx].ContainerID == ""
				o.mu.Unlock()
			}
			if evidence, ok := r.Context().Value(volumeKey{}).(volumeEvidence); ok {
				o.session.mu.Lock()
				_, found := o.session.volumes[evidence.name]
				o.session.mu.Unlock()
				unresolved = !found
			}
			if unresolved {
				o.addAcquisitionError(fmt.Errorf("unresolved create acquisition: %w", err))
			}
			if strings.Contains(err.Error(), "create response exceeds limit") {
				o.addAcquisitionError(err)
			}
		}
		http.Error(w, "Docker proxy request failed", http.StatusBadGateway)
	}
	proxy.ModifyResponse = func(resp *http.Response) error {
		req := resp.Request
		if req.Method == "POST" && strings.HasSuffix(req.URL.Path, "/volumes/create") && o.session != nil {
			evidence, _ := req.Context().Value(volumeKey{}).(volumeEvidence)
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return nil
			}
			captured := &responseCapture{source: resp.Body}
			registered := false
			decodeErr := observeVolumeResponse(captured, func(name, createdAt string, labels map[string]string) {
				if name != evidence.name {
					return
				}
				registered = true
				o.addAcquisitionError(o.session.recordVolume(name, evidence.app, evidence.absent, labels, createdAt))
			})
			_, _ = io.Copy(io.Discard, captured)
			resp.Body.Close()
			resp.Body = io.NopCloser(bytes.NewReader(captured.body.Bytes()))
			if !registered {
				o.addAcquisitionError(fmt.Errorf("unproven volume create response: %v", decodeErr))
			}
			if captured.readErr != nil && !registered {
				o.addAcquisitionError(fmt.Errorf("unresolved volume acquisition: %w", captured.readErr))
			}
			return captured.readErr
		}
		if req.Method != "POST" || !strings.HasSuffix(req.URL.Path, "/containers/create") {
			return nil
		}
		index, _ := req.Context().Value(observationKey{}).(int)
		declared, _ := req.Context().Value(imageKey{}).(string)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			o.mu.Lock()
			o.observations[index].Err = fmt.Errorf("container create returned HTTP %d", resp.StatusCode)
			o.mu.Unlock()
			return nil
		}
		captured := &responseCapture{source: resp.Body}
		id, decodeErr := fixtureCreateID(captured, func(id string) error {
			o.mu.Lock()
			o.observations[index].ContainerID = id
			o.mu.Unlock()
			if o.session == nil {
				return nil
			}
			evidence, _ := req.Context().Value(containerKey{}).(containerEvidence)
			if evidence.anonymous || (evidence.app != "" && evidence.owner == o.session.Installation) {
				err := o.session.recordContainer(id, evidence.app, evidence.anonymous)
				o.addAcquisitionError(err)
				return err
			}
			err := fmt.Errorf("unproven service container acquisition")
			o.addAcquisitionError(err)
			return err
		})
		_, _ = io.Copy(io.Discard, captured)
		resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(captured.body.Bytes()))
		if captured.readErr != nil {
			if o.session != nil && id == "" {
				o.addAcquisitionError(fmt.Errorf("unresolved container acquisition: %w", captured.readErr))
			}
			o.mu.Lock()
			o.observations[index].Err = fmt.Errorf("read container create response: %w", captured.readErr)
			o.mu.Unlock()
			return captured.readErr
		}
		if decodeErr != nil || id == "" {
			if o.session != nil && id == "" {
				o.addAcquisitionError(fmt.Errorf("unproven container create response"))
			}
			o.mu.Lock()
			o.observations[index].Err = fmt.Errorf("container create response has no valid ID")
			o.mu.Unlock()
			return nil
		}
		obs := Observation{ContainerID: id, Image: Image{Declared: declared}, Err: fmt.Errorf("container inspection interrupted")}
		o.mu.Lock()
		o.observations[index] = obs
		o.mu.Unlock()
		ctx, cancel := context.WithTimeout(base, 5*time.Second)
		defer cancel()
		inspect, _ := http.NewRequestWithContext(ctx, "GET", "http://docker/containers/"+url.PathEscape(id)+"/json", nil)
		ir, e := o.transport.RoundTrip(inspect)
		if e == nil {
			defer ir.Body.Close()
			if ir.StatusCode != http.StatusOK {
				e = fmt.Errorf("container inspect returned %s", ir.Status)
			} else {
				var v struct {
					Image string `json:"Image"`
				}
				e = json.NewDecoder(io.LimitReader(ir.Body, 1<<20)).Decode(&v)
				if e == nil && v.Image == "" {
					e = fmt.Errorf("container inspect omitted image")
				}
				if e == nil {
					obs.Image.Resolved = &v.Image
				}
			}
		}
		obs.Err = e
		o.mu.Lock()
		o.observations[index] = obs
		o.mu.Unlock()
		return nil
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		if o.closing {
			o.mu.Unlock()
			http.Error(w, "observer closed", http.StatusServiceUnavailable)
			return
		}
		o.done.Add(1)
		o.mu.Unlock()
		defer o.done.Done()
		if o.session != nil && r.Method == "POST" && (strings.HasSuffix(r.URL.Path, "/containers/create") || strings.HasSuffix(r.URL.Path, "/volumes/create")) {
			if err := o.session.sameEngine(r.Context()); err != nil {
				o.addAcquisitionError(fmt.Errorf("create engine identity: %w", err))
				http.Error(w, "Docker engine identity unavailable or changed", http.StatusBadGateway)
				return
			}
		}
		if o.session != nil {
			if err := allowedSessionRoute(r); err != nil {
				o.addAcquisitionError(err)
				http.Error(w, "unsupported Docker operation", http.StatusForbidden)
				return
			}
			if err := o.verifyMutation(r); err != nil {
				if errors.Is(err, errAcquiredContainerGone) {
					http.Error(w, "container already removed", http.StatusNotFound)
					return
				}
				o.addAcquisitionError(err)
				http.Error(w, "unowned Docker mutation", http.StatusForbidden)
				return
			}
		}
		if o.session != nil && r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/volumes/create") {
			b, err := readCreateRequest(r.Body)
			var v struct {
				Name   string            `json:"Name"`
				Labels map[string]string `json:"Labels"`
			}
			if err != nil || json.Unmarshal(b, &v) != nil || v.Name == "" || v.Labels["io.idapps.installation"] != o.session.Installation || v.Labels["io.idapps.app"] == "" {
				o.addAcquisitionError(fmt.Errorf("unproven volume create request"))
				http.Error(w, "unproven volume create request", http.StatusConflict)
				return
			}
			check, _ := http.NewRequestWithContext(r.Context(), "GET", "http://docker/volumes/"+url.PathEscape(v.Name), nil)
			response, err := o.transport.RoundTrip(check)
			if err != nil {
				o.addAcquisitionError(fmt.Errorf("volume preflight: %w", err))
				http.Error(w, "volume preflight failed", http.StatusBadGateway)
				return
			}
			response.Body.Close()
			if response.StatusCode != http.StatusNotFound {
				o.addAcquisitionError(fmt.Errorf("volume collision or preflight failure: %s", v.Name))
				http.Error(w, "volume unavailable", http.StatusConflict)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(b))
			r = r.WithContext(context.WithValue(r.Context(), volumeKey{}, volumeEvidence{name: v.Name, app: v.Labels["io.idapps.app"], absent: true}))
		}
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/containers/create") {
			o.mu.Lock()
			index := len(o.observations)
			o.observations = append(o.observations, Observation{Err: fmt.Errorf("container create pending")})
			o.mu.Unlock()
			b, e := readCreateRequest(r.Body)
			var v struct {
				Image  string            `json:"Image"`
				Labels map[string]string `json:"Labels"`
			}
			decodeErr := json.Unmarshal(b, &v)
			if e == nil && o.session != nil {
				if decodeErr != nil {
					e = fmt.Errorf("invalid container create request")
				} else {
					e = o.verifyCreate(r.Context(), r.URL.Query().Get("name"), b, v.Labels)
				}
			}
			o.mu.Lock()
			o.observations[index].Image.Declared = v.Image
			if e != nil {
				o.observations[index].Err = fmt.Errorf("read container create request: %w", e)
			}
			o.mu.Unlock()
			if e != nil {
				if o.session != nil {
					o.addAcquisitionError(fmt.Errorf("container create request: %w", e))
				}
				http.Error(w, "read create request", 400)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(b))
			ctx := context.WithValue(r.Context(), imageKey{}, v.Image)
			if o.session != nil {
				ctx = context.WithValue(ctx, containerKey{}, containerEvidence{anonymous: r.URL.Query().Get("name") == "", owner: v.Labels["io.idapps.installation"], app: v.Labels["io.idapps.app"]})
			}
			r = r.WithContext(context.WithValue(ctx, observationKey{}, index))
		}
		proxy.ServeHTTP(w, r)
	})
	o.server = &http.Server{Handler: handler, ConnState: func(c net.Conn, state http.ConnState) {
		o.mu.Lock()
		defer o.mu.Unlock()
		if state == http.StateNew || state == http.StateHijacked {
			o.connections[c] = true
		}
		if state == http.StateClosed {
			delete(o.connections, c)
		}
	}}
	go o.server.Serve(l)
	return o, "unix://" + socket, nil
}

type volumeKey struct{}
type containerKey struct{}
type volumeEvidence struct {
	name, app string
	absent    bool
}
type containerEvidence struct {
	anonymous  bool
	owner, app string
}

func (o *observer) addAcquisitionError(err error) {
	if err != nil {
		o.mu.Lock()
		defer o.mu.Unlock()
		o.acquisitionErr = errors.Join(o.acquisitionErr, err)
	}
}
func (o *observer) acquisitionError() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.acquisitionErr
}

type imageKey struct{}
type observationKey struct{}

func (o *observer) close() []Observation {
	o.mu.Lock()
	o.closing = true
	o.mu.Unlock()
	o.cancel()
	o.server.Close()
	o.transport.CloseIdleConnections()
	o.mu.Lock()
	connections := make([]net.Conn, 0, len(o.connections))
	for c := range o.connections {
		connections = append(connections, c)
	}
	o.mu.Unlock()
	for _, c := range connections {
		c.Close()
	}
	o.done.Wait()
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]Observation(nil), o.observations...)
}

// responseCapture keeps exact response bytes for transparent forwarding and the
// transport error independently of JSON decoder buffering.
type responseCapture struct {
	source  io.Reader
	body    bytes.Buffer
	readErr error
}

func (r *responseCapture) Read(p []byte) (int, error) {
	remaining := createIOLimit - r.body.Len()
	if remaining <= 0 {
		var probe [1]byte
		n, err := r.source.Read(probe[:])
		if n > 0 {
			r.readErr = fmt.Errorf("create response exceeds limit")
			return 0, r.readErr
		}
		if err != nil && err != io.EOF {
			r.readErr = err
		}
		return 0, err
	}
	if len(p) > remaining {
		p = p[:remaining]
	}
	n, err := r.source.Read(p)
	r.body.Write(p[:n])
	if err != nil && err != io.EOF && r.readErr == nil {
		r.readErr = err
	}
	return n, err
}

// A named volume is attributable only once all identity and label fields have
// been completely decoded. Optional trailing fields need not be complete.
func observeVolumeResponse(r io.Reader, register func(string, string, map[string]string)) error {
	d := json.NewDecoder(io.LimitReader(r, 1<<20))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("invalid volume response")
	}
	var name, created string
	var labels map[string]string
	seen := map[string]bool{}
	registered := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		k, ok := key.(string)
		if !ok {
			return fmt.Errorf("invalid volume field")
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return err
		}
		if (k == "Name" || k == "CreatedAt" || k == "Labels") && seen[k] {
			return fmt.Errorf("duplicate volume field")
		}
		seen[k] = true
		switch k {
		case "Name":
			err = json.Unmarshal(value, &name)
		case "CreatedAt":
			err = json.Unmarshal(value, &created)
		case "Labels":
			err = json.Unmarshal(value, &labels)
		}
		if err != nil {
			return err
		}
		if !registered && name != "" && created != "" && labels != nil {
			register(name, created, labels)
			registered = true
		}
	}
	_, err = d.Token()
	return err
}

const createIOLimit = 1 << 20

func readCreateRequest(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, createIOLimit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > createIOLimit {
		return nil, fmt.Errorf("create request exceeds limit")
	}
	return b, nil
}

// Mutations of already acquired resources require current identity and ownership.
func (o *observer) verifyMutation(r *http.Request) error {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	for i, p := range parts {
		if p != "containers" && p != "volumes" {
			continue
		}
		if i+1 >= len(parts) {
			return nil
		}
		target, err := url.PathUnescape(parts[i+1])
		if err != nil {
			return err
		}
		isContainer := p == "containers"
		if isContainer {
			if !(r.Method == http.MethodDelete && len(parts) == i+2 || r.Method == http.MethodPost && len(parts) == i+3 && (parts[i+2] == "start" || parts[i+2] == "stop" || parts[i+2] == "kill" || parts[i+2] == "resize" || parts[i+2] == "attach" || parts[i+2] == "wait")) {
				return nil
			}
		} else if !(r.Method == http.MethodDelete && len(parts) == i+2) {
			return nil
		}
		if err = o.session.sameEngine(r.Context()); err != nil {
			return fmt.Errorf("mutation engine identity: %w", err)
		}
		if isContainer {
			var v struct {
				ID     string `json:"Id"`
				Config *struct {
					Labels map[string]string `json:"Labels"`
				} `json:"Config"`
			}
			exists, err := o.session.preflightInspect(r.Context(), "/containers/"+url.PathEscape(target)+"/json", &v)
			if err != nil {
				return err
			}
			o.session.mu.Lock()
			owned, ok := o.session.containers[target]
			o.session.mu.Unlock()
			// Docker can auto-remove an acquired command container before its
			// deferred delete. Return a local 404 without forwarding the request.
			if !exists && ok && owned.anonymous && r.Method == http.MethodDelete {
				return errAcquiredContainerGone
			}
			if !exists || !ok || v.ID == "" || target != v.ID || (!owned.anonymous && (v.Config == nil || v.Config.Labels["io.idapps.installation"] != o.session.Installation || v.Config.Labels["io.idapps.app"] != owned.app)) {
				return fmt.Errorf("unowned container mutation")
			}
		} else {
			var v struct {
				Name      string            `json:"Name"`
				CreatedAt string            `json:"CreatedAt"`
				Labels    map[string]string `json:"Labels"`
			}
			exists, err := o.session.preflightInspect(r.Context(), "/volumes/"+url.PathEscape(target), &v)
			if err != nil {
				return err
			}
			o.session.mu.Lock()
			owned, ok := o.session.volumes[target]
			o.session.mu.Unlock()
			if !exists || !ok || v.Name != target || v.CreatedAt != owned.createdAt || v.Labels["io.idapps.installation"] != o.session.Installation || v.Labels["io.idapps.app"] != owned.app {
				return fmt.Errorf("unowned volume mutation")
			}
		}
		if err = o.session.sameEngine(r.Context()); err != nil {
			return fmt.Errorf("mutation engine identity: %w", err)
		}
		return nil
	}
	return nil
}

// Limit a session launcher to the Docker operations its implementation uses.
func allowedSessionRoute(r *http.Request) error {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) > 0 && strings.HasPrefix(parts[0], "v1.") {
		parts = parts[1:]
	}
	path := strings.Join(parts, "/")
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && (path == "_ping" || path == "version" || path == "info") {
		return nil
	}
	if r.Method == http.MethodGet {
		if path == "containers/json" {
			return nil
		}
		if len(parts) == 3 && parts[0] == "containers" && (parts[2] == "json" || parts[2] == "logs") {
			return nil
		}
		if len(parts) == 2 && parts[0] == "volumes" {
			return nil
		}
		if len(parts) >= 3 && parts[0] == "images" && parts[len(parts)-1] == "json" {
			return nil
		}
	}
	if r.Method == http.MethodPost {
		if path == "containers/create" || path == "volumes/create" || path == "images/create" {
			return nil
		}
		if len(parts) == 3 && parts[0] == "containers" {
			switch parts[2] {
			case "start", "stop", "kill", "resize", "attach", "wait":
				return nil
			}
		}
	}
	if r.Method == http.MethodDelete && len(parts) == 2 && (parts[0] == "containers" || parts[0] == "volumes") {
		return nil
	}
	return fmt.Errorf("unsupported Docker operation %s %s", r.Method, r.URL.Path)
}

func (o *observer) verifyCreate(ctx context.Context, name string, body []byte, labels map[string]string) error {
	app := labels["io.idapps.app"]
	if name != "" && (app == "" || labels["io.idapps.installation"] != o.session.Installation) {
		return fmt.Errorf("unowned named container create")
	}
	var request struct {
		Volumes    map[string]json.RawMessage `json:"Volumes"`
		HostConfig struct {
			Binds       []string `json:"Binds"`
			VolumesFrom []string `json:"VolumesFrom"`
			Mounts      []struct {
				Type   string `json:"Type"`
				Source string `json:"Source"`
			} `json:"Mounts"`
		} `json:"HostConfig"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return err
	}
	if len(request.HostConfig.Binds) > 0 || len(request.HostConfig.VolumesFrom) > 0 {
		return fmt.Errorf("unproven legacy or anonymous mounts")
	}
	for _, m := range request.HostConfig.Mounts {
		switch m.Type {
		case "bind":
			if o.session.State == nil || isolatedDir(o.session.State.Root, m.Source) != nil {
				return fmt.Errorf("bind source outside isolation or symlinked")
			}
		case "volume":
			if m.Source == "" {
				continue
			}
			if name == "" || app == "" {
				return fmt.Errorf("unproven volume mount")
			}
			var v struct {
				Name      string            `json:"Name"`
				CreatedAt string            `json:"CreatedAt"`
				Labels    map[string]string `json:"Labels"`
			}
			exists, err := o.session.preflightInspect(ctx, "/volumes/"+url.PathEscape(m.Source), &v)
			if err != nil {
				return err
			}
			o.session.mu.Lock()
			owned, ok := o.session.volumes[m.Source]
			o.session.mu.Unlock()
			if !exists || !ok || owned.app != app || v.Name != m.Source || v.CreatedAt != owned.createdAt || v.Labels["io.idapps.installation"] != o.session.Installation || v.Labels["io.idapps.app"] != app {
				return fmt.Errorf("unowned volume mount")
			}
		default:
			return fmt.Errorf("unsupported container mount type %q", m.Type)
		}
	}
	return o.session.sameEngine(ctx)
}
