package e2e

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/BabisK/idapps/internal/engine"
)

// Observation identifies the image allocated to a created container, even if it is later removed.
type Observation struct {
	ContainerID string
	Image       Image
	Err         error
}
type observer struct {
	listener     net.Listener
	server       *http.Server
	transport    *http.Transport
	mu           sync.Mutex
	observations []Observation
	connections  map[net.Conn]bool
	cancel       context.CancelFunc
	done         sync.WaitGroup
	closing      bool
}

func startObserver(dir string, endpoint engine.Endpoint) (*observer, string, error) {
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
	o := &observer{listener: l, connections: make(map[net.Conn]bool), cancel: cancel}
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
	proxy.ModifyResponse = func(resp *http.Response) error {
		req := resp.Request
		if req.Method != "POST" || !strings.HasSuffix(req.URL.Path, "/containers/create") {
			return nil
		}
		declared, _ := req.Context().Value(imageKey{}).(string)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			o.mu.Lock()
			o.observations = append(o.observations, Observation{Image: Image{Declared: declared}, Err: fmt.Errorf("container create returned HTTP %d", resp.StatusCode)})
			o.mu.Unlock()
			return nil
		}
		body, e := io.ReadAll(resp.Body)
		resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
		if e != nil {
			return e
		}
		var result struct {
			ID string `json:"Id"`
		}
		if json.Unmarshal(body, &result) != nil || result.ID == "" {
			o.mu.Lock()
			o.observations = append(o.observations, Observation{Image: Image{Declared: declared}, Err: fmt.Errorf("container create response has no valid ID")})
			o.mu.Unlock()
			return nil
		}
		obs := Observation{ContainerID: result.ID, Image: Image{Declared: declared}, Err: fmt.Errorf("container inspection interrupted")}
		o.mu.Lock()
		index := len(o.observations)
		o.observations = append(o.observations, obs)
		o.mu.Unlock()
		ctx, cancel := context.WithTimeout(base, 5*time.Second)
		defer cancel()
		inspect, _ := http.NewRequestWithContext(ctx, "GET", "http://docker/containers/"+url.PathEscape(result.ID)+"/json", nil)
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
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/containers/create") {
			b, e := io.ReadAll(r.Body)
			if e != nil {
				http.Error(w, "read create request", 400)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(b))
			var v struct {
				Image string `json:"Image"`
			}
			_ = json.Unmarshal(b, &v)
			r = r.WithContext(context.WithValue(r.Context(), imageKey{}, v.Image))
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

type imageKey struct{}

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
