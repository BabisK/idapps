package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"

	"github.com/eumorphon/idapps/internal/catalogue"
	"github.com/eumorphon/idapps/internal/update"
)

// serviceInvocation mirrors the launcher's prefix translation. App arguments are
// left untouched because run deliberately disables Cobra flag parsing.
func serviceInvocation(binary string, args []string) (string, []string) {
	if filepath.Base(binary) != "idapps" {
		return filepath.Base(binary), args
	}
	if len(args) == 0 {
		return "", nil
	}
	switch args[0] {
	case "run":
		if len(args) > 1 {
			return args[1], args[2:]
		}
		return "", nil
	case "help", "--help", "version", "list", "update":
		return "", nil
	default:
		return args[0], args[1:]
	}
}

func (s *Session) preflightInvocation(ctx context.Context, binary string, args []string) error {
	name, rest := serviceInvocation(binary, args)
	if name == "" {
		return nil
	}
	store, err := update.NewStore(s.State.Paths, "0.0.0")
	if err != nil {
		return err
	}
	var app catalogue.App
	var service bool
	err = store.WithLock(ctx, func() error {
		catalog, _, snapshotErr := store.Snapshot()
		found := false
		if catalog != nil {
			app, found = catalog.Apps[name]
			service = found && app.Kind == "service"
		}
		if len(rest) > 0 && (rest[0] == "stop" || rest[0] == "clean" || rest[0] == "logs") {
			_, records, e := store.Resources()
			if e != nil {
				return e
			}
			if rec, ok := records[name]; ok && (!found || service) {
				app = rec.Definition
				service = true
				return nil
			}
		}
		return snapshotErr
	})
	if err != nil {
		return fmt.Errorf("service preflight catalogue: %w", err)
	}
	if !service {
		return nil
	}
	return s.preflightService(ctx, name, app, rest)
}

func (s *Session) preflightService(ctx context.Context, name string, app catalogue.App, rest []string) error {
	start := len(rest) == 0 || rest[0] == "start"
	// Unknown verbs cannot cause a service mutation.
	if !start && rest[0] != "stop" && rest[0] != "clean" && rest[0] != "logs" {
		return nil
	}
	var container struct {
		ID     string `json:"Id"`
		Config *struct {
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
		State *struct {
			Running bool `json:"Running"`
		} `json:"State"`
	}
	exists, err := s.preflightInspect(ctx, "/containers/"+url.PathEscape(app.ContainerName)+"/json", &container)
	if err != nil {
		return err
	}
	if exists {
		s.mu.Lock()
		owned, ok := s.containers[container.ID]
		s.mu.Unlock()
		if !ok || owned.anonymous || owned.app != name || container.Config == nil || container.Config.Labels["io.idapps.installation"] != s.Installation || container.Config.Labels["io.idapps.app"] != name || container.State == nil {
			return fmt.Errorf("service container collision: %s", app.ContainerName)
		}
	}
	for _, mount := range app.Mounts {
		if mount.Type != "volume" {
			continue
		}
		var volume struct {
			Name      string            `json:"Name"`
			CreatedAt string            `json:"CreatedAt"`
			Labels    map[string]string `json:"Labels"`
		}
		present, err := s.preflightInspect(ctx, "/volumes/"+url.PathEscape(mount.Name), &volume)
		if err != nil {
			return err
		}
		if present {
			s.mu.Lock()
			owned, ok := s.volumes[mount.Name]
			s.mu.Unlock()
			if !ok || owned.app != name || volume.Name != mount.Name || volume.CreatedAt != owned.createdAt || volume.Labels["io.idapps.installation"] != s.Installation || volume.Labels["io.idapps.app"] != name {
				return fmt.Errorf("service volume collision: %s", mount.Name)
			}
		}
	}
	if !start || (exists && container.State.Running) {
		return nil
	}
	for _, p := range app.Ports {
		address := net.JoinHostPort(p.HostIP, strconv.Itoa(p.HostPort))
		switch p.Protocol {
		case "tcp":
			l, e := net.Listen("tcp", address)
			if e != nil {
				return fmt.Errorf("service port unavailable %s/%s: %w", address, p.Protocol, e)
			}
			l.Close()
		case "udp":
			l, e := net.ListenPacket("udp", address)
			if e != nil {
				return fmt.Errorf("service port unavailable %s/%s: %w", address, p.Protocol, e)
			}
			l.Close()
		default:
			return fmt.Errorf("unsupported service port protocol %q", p.Protocol)
		}
	}
	return nil
}

func (s *Session) preflightInspect(ctx context.Context, path string, out any) (bool, error) {
	resp, err := s.request(ctx, http.MethodGet, path)
	if err != nil {
		return false, fmt.Errorf("service preflight inspect: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("service preflight inspect: HTTP %d", resp.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return false, fmt.Errorf("service preflight inspect: %w", err)
	}
	return true, nil
}
