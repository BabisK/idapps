package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// CleanupOptions bounds the acquisition fence, diagnostics and removal phases
// independently. Secrets are removed from captured logs.
type CleanupOptions struct {
	FenceTimeout, DiagnosticTimeout, RemovalTimeout time.Duration
	Redact                                          []string
}

// CleanupResult preserves diagnostics even when cleanup fails.
type CleanupResult struct{ Diagnostics []Diagnostic }

// Cleanup uses fresh contexts, so cancellation of a scenario cannot skip teardown.
// It never removes a resource if the acquisition fence fails.
func (s *Session) Cleanup(opt CleanupOptions) (CleanupResult, error) {
	result := CleanupResult{Diagnostics: []Diagnostic{}}
	if opt.FenceTimeout <= 0 || opt.DiagnosticTimeout <= 0 || opt.RemovalTimeout <= 0 {
		return result, fmt.Errorf("positive cleanup deadlines required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), opt.FenceTimeout)
	err := s.fence(ctx)
	cancel()
	if err != nil {
		return result, err
	}
	s.mu.Lock()
	containers := make(map[string]containerOwnership, len(s.containers))
	for k, v := range s.containers {
		containers[k] = v
	}
	volumes := make(map[string]volumeOwnership, len(s.volumes))
	for k, v := range s.volumes {
		volumes[k] = v
	}
	helpers := make(map[string]os.FileInfo, len(s.helpers))
	for k, v := range s.helpers {
		helpers[k] = v
	}
	s.mu.Unlock()
	ids := make([]string, 0, len(containers))
	for id := range containers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	names := make([]string, 0, len(volumes))
	for name := range volumes {
		names = append(names, name)
	}
	sort.Strings(names)
	var errs []error
	ctx, cancel = context.WithTimeout(context.Background(), opt.DiagnosticTimeout)
	for _, id := range ids {
		if containers[id].suppressLogs {
			continue
		}
		if err := s.sameEngine(ctx); err != nil {
			errs = append(errs, fmt.Errorf("diagnostics %s: %w", id, err))
			continue
		}
		resp, err := s.request(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/logs?stdout=1&stderr=1&tail=200")
		if err != nil {
			errs = append(errs, fmt.Errorf("logs %s: %w", id, err))
			continue
		}
		log, readErr := fixtureLogs(resp.Body, opt.Redact)
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			continue
		}
		if resp.StatusCode != http.StatusOK || readErr != nil {
			errs = append(errs, fmt.Errorf("logs %s: HTTP %d: %v", id, resp.StatusCode, readErr))
			continue
		}
		result.Diagnostics = append(result.Diagnostics, Diagnostic{Kind: DiagnosticExecution, Message: "container logs " + id, Details: &log})
	}
	cancel()
	ctx, cancel = context.WithTimeout(context.Background(), opt.RemovalTimeout)
	defer cancel()
	defer s.transport.CloseIdleConnections()
	for _, id := range ids {
		if err := s.removeContainer(ctx, id, containers[id]); err != nil {
			errs = append(errs, err)
		}
	}
	for _, name := range names {
		if err := s.removeVolume(ctx, name, volumes[name]); err != nil {
			errs = append(errs, err)
		}
	}
	for path, info := range helpers {
		if err := s.removeHelper(path, info); err != nil {
			errs = append(errs, err)
		}
	}
	return result, errors.Join(errs...)
}
func (s *Session) removeContainer(ctx context.Context, id string, owner containerOwnership) error {
	if err := s.sameEngine(ctx); err != nil {
		return fmt.Errorf("remove container %s: %w", id, err)
	}
	path := "/containers/" + url.PathEscape(id)
	resp, err := s.request(ctx, http.MethodGet, path+"/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("inspect container %s: HTTP %d", id, resp.StatusCode)
	}
	var v struct {
		ID     string `json:"Id"`
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&v); err != nil || v.ID != id {
		return fmt.Errorf("container %s identity mismatch", id)
	}
	if !owner.anonymous && (v.Config.Labels["io.idapps.installation"] != s.Installation || v.Config.Labels["io.idapps.app"] != owner.app) {
		return fmt.Errorf("container %s ownership changed", id)
	}
	if err = s.sameEngine(ctx); err != nil {
		return err
	}
	r, err := s.request(ctx, http.MethodDelete, path+"?force=1&v=1")
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusNoContent && r.StatusCode != http.StatusNotFound {
		return fmt.Errorf("remove container %s: HTTP %d", id, r.StatusCode)
	}
	return nil
}
func (s *Session) removeVolume(ctx context.Context, name string, owner volumeOwnership) error {
	if err := s.sameEngine(ctx); err != nil {
		return fmt.Errorf("remove volume %s: %w", name, err)
	}
	path := "/volumes/" + url.PathEscape(name)
	resp, err := s.request(ctx, http.MethodGet, path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("inspect volume %s: HTTP %d", name, resp.StatusCode)
	}
	var v struct {
		Name      string            `json:"Name"`
		Labels    map[string]string `json:"Labels"`
		CreatedAt string            `json:"CreatedAt"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&v); err != nil || v.Name != name || v.Labels["io.idapps.installation"] != s.Installation || v.Labels["io.idapps.app"] != owner.app || v.CreatedAt != owner.createdAt {
		return fmt.Errorf("volume %s ownership changed", name)
	}
	if err = s.sameEngine(ctx); err != nil {
		return err
	}
	r, err := s.request(ctx, http.MethodDelete, path)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusNoContent && r.StatusCode != http.StatusNotFound {
		return fmt.Errorf("remove volume %s: HTTP %d", name, r.StatusCode)
	}
	return nil
}

func (s *Session) removeHelper(path string, original os.FileInfo) error {
	if err := isolatedDir(s.State.Root, filepath.Dir(path)); err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !os.SameFile(original, current) {
		return fmt.Errorf("helper %s was replaced", path)
	}
	remove := os.Remove
	if original.IsDir() {
		remove = os.RemoveAll
	}
	if err = remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
