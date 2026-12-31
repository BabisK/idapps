package e2e

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"time"

	"fmt"
	"strings"

	"github.com/distribution/reference"
)

// validateFixtureImage requires a fully qualified, immutable image reference.
// A registry domain is required even for images hosted on Docker Hub.
func validateFixtureImage(image string) error {
	name, err := reference.ParseNamed(image)
	if err != nil {
		return fmt.Errorf("invalid fixture image reference: %w", err)
	}
	first, _, hasSlash := strings.Cut(image, "/")
	if !hasSlash || !(strings.ContainsAny(first, ".:") || first == "localhost") {
		return fmt.Errorf("fixture image must specify a registry")
	}
	digested, ok := name.(reference.Digested)
	if !ok || digested.Digest().Algorithm().String() != "sha256" || !hex64.MatchString(digested.Digest().Encoded()) {
		return fmt.Errorf("fixture image must have a sha256 digest")
	}
	return nil
}

// validateFixtureInputs verifies an exact set of input bytes against lowercase
// SHA-256 checksums before any acquisition takes place.
func validateFixtureInputs(inputs map[string][]byte, manifest map[string]string) error {
	if len(inputs) == 0 || len(inputs) != len(manifest) {
		return fmt.Errorf("fixture input manifest does not match inputs")
	}
	for name, data := range inputs {
		want, ok := manifest[name]
		if name == "" || !ok || !hex64.MatchString(want) {
			return fmt.Errorf("fixture input %q has no valid checksum", name)
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != want {
			return fmt.Errorf("fixture input %q checksum mismatch", name)
		}
	}
	return nil
}

// FixtureSpec contains suite-owned, immutable inputs and cooperative callbacks.
// BuildInputs, when supplied, is the entire build context including Dockerfile.
// SeedInputs are validated independently and their contents are never recorded.
type FixtureSpec struct {
	Name, Image              string
	BuildInputs, SeedInputs  map[string][]byte
	Checksums, SeedChecksums map[string]string
	Port                     string
	FixedLoopbackPort        bool
	ExportTarget             string
	ReadyExport              func(context.Context, string, string) error
	Env                      []string
	Command                  []string
	Timeout                  time.Duration
	Seed                     func(context.Context, string, map[string][]byte) error
	Ready                    func(context.Context, string) error
	Redact                   []string
}

// FixtureExecution retains partial evidence on every failure.
type FixtureExecution struct {
	Fixture     Fixture
	Endpoint    string
	ExportDir   string
	Diagnostics []Diagnostic
}

type FixtureError struct {
	Stage string
	Err   error
}

func (e *FixtureError) Error() string { return e.Stage + ": " + e.Err.Error() }
func (e *FixtureError) Unwrap() error { return e.Err }

type redactedFixtureError struct {
	message string
	cause   error
}

func (e *redactedFixtureError) Error() string { return e.message }
func (e *redactedFixtureError) Unwrap() error { return e.cause }

// StartFixture acquires one anonymous container on the session's engine. The
// caller must always close the session, including after a failed setup.
var fixtureExportTarget = regexp.MustCompile(`^(/[A-Za-z0-9_.-]+)+$`)

func (s *Session) StartFixture(ctx context.Context, spec FixtureSpec) (out FixtureExecution, retErr error) {
	out.Fixture = Fixture{Name: spec.Name, Images: []Image{}}
	clean := fixtureRedactor(spec.Redact)
	fail := func(stage, kind string, err error) (FixtureExecution, error) {
		safe := &redactedFixtureError{message: clean(err.Error()), cause: err}
		out.Diagnostics = append(out.Diagnostics, Diagnostic{Kind: kind, Message: stage + ": " + safe.Error()})
		return out, &FixtureError{Stage: stage, Err: safe}
	}
	if spec.Name == "" || spec.Timeout <= 0 || (spec.Ready == nil && spec.ReadyExport == nil) {
		return fail("validation", DiagnosticExecution, fmt.Errorf("name, positive timeout and readiness callback are required"))
	}
	if spec.Port == "" || strings.Trim(spec.Port, "0123456789") != "" {
		return fail("validation", DiagnosticExecution, fmt.Errorf("a single numeric TCP port is required"))
	}
	portNumber, portErr := strconv.Atoi(spec.Port)
	if portErr != nil || portNumber < 1 || portNumber > 65535 {
		return fail("validation", DiagnosticExecution, fmt.Errorf("TCP port must be between 1 and 65535"))
	}
	spec.Port = strconv.Itoa(portNumber)
	if spec.ExportTarget != "" {
		if !fixtureExportTarget.MatchString(spec.ExportTarget) || path.Clean(spec.ExportTarget) != spec.ExportTarget ||
			spec.ReadyExport == nil || spec.Ready != nil || os.Getuid() <= 0 {
			return fail("validation", DiagnosticExecution, fmt.Errorf("export requires a clean absolute container path, export readiness and a nonroot host user"))
		}
	} else if spec.ReadyExport != nil {
		return fail("validation", DiagnosticExecution, fmt.Errorf("export readiness requires an export target"))
	}
	building := len(spec.BuildInputs) > 0
	if building {
		if spec.Image != "" {
			return fail("validation", DiagnosticFixtureBuild, fmt.Errorf("choose image or build inputs"))
		}
		if err := validateFixtureInputs(spec.BuildInputs, spec.Checksums); err != nil {
			return fail("validation", DiagnosticFixtureBuild, err)
		}
		if err := validateDockerfile(spec.BuildInputs); err != nil {
			return fail("validation", DiagnosticFixtureBuild, err)
		}
	} else if err := validateFixtureImage(spec.Image); err != nil {
		return fail("validation", DiagnosticPull, err)
	}
	if len(spec.SeedInputs) > 0 || len(spec.SeedChecksums) > 0 {
		if spec.Seed == nil {
			return fail("validation", DiagnosticExecution, fmt.Errorf("seed callback required for seed inputs"))
		}
		if err := validateFixtureInputs(spec.SeedInputs, spec.SeedChecksums); err != nil {
			return fail("validation", DiagnosticExecution, err)
		}
	}
	if len(spec.SeedChecksums) > 0 {
		checksums := make([]string, 0, len(spec.SeedChecksums))
		for _, checksum := range spec.SeedChecksums {
			checksums = append(checksums, checksum)
		}
		sort.Strings(checksums)
		details := "seed_sha256=" + strings.Join(checksums, ",")
		out.Diagnostics = append(out.Diagnostics, Diagnostic{Kind: DiagnosticExecution, Message: "validated fixture seed inputs", Details: &details})
	}
	ctx, cancel := context.WithTimeout(ctx, spec.Timeout)
	defer cancel()
	done, err := s.beginAcquisition()
	if err != nil {
		return fail("acquisition", DiagnosticExecution, err)
	}
	defer done()
	if err = s.sameEngine(ctx); err != nil {
		return fail("acquisition", DiagnosticExecution, err)
	}
	hostPort := ""
	if spec.FixedLoopbackPort {
		hostPort = spec.Port
		listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", hostPort))
		if err != nil {
			return fail("port availability", DiagnosticExecution, fmt.Errorf("loopback port %s unavailable: %w", hostPort, err))
		}
		if err := listener.Close(); err != nil {
			return fail("port availability", DiagnosticExecution, err)
		}
	}
	// The engine must still acquire the binding atomically when it starts the container.
	imageRef := spec.Image
	declared := spec.Image
	if building {
		archive, hash, err := fixtureArchive(spec.BuildInputs)
		if err != nil {
			return fail("build", DiagnosticFixtureBuild, err)
		}
		declared = "sha256:" + hash
		details := "context_sha256=" + hash
		out.Diagnostics = append(out.Diagnostics, Diagnostic{Kind: DiagnosticFixtureBuild, Message: "validated fixture build inputs", Details: &details})
		resp, err := s.fixtureRequest(ctx, http.MethodPost, "/build?networkmode=none", bytes.NewReader(archive), "application/x-tar")
		if err == nil {
			imageRef, err = fixtureStream(resp)
			if err == nil && (!strings.HasPrefix(imageRef, "sha256:") || !hex64.MatchString(strings.TrimPrefix(imageRef, "sha256:"))) {
				err = fmt.Errorf("build response missing immutable image ID")
			}
		}
		if err != nil {
			return fail("build", DiagnosticFixtureBuild, err)
		}
	} else {
		auth := ""
		const privateFixture = "ghcr.io/eumorphon/idapps-aws-emulator-fixture@sha256:"
		if strings.HasPrefix(imageRef, privateFixture) {
			user := os.Getenv("IDAPPS_E2E_GHCR_USER")
			token := os.Getenv("IDAPPS_E2E_GHCR_TOKEN")
			if user == "" || token == "" {
				return fail("pull", DiagnosticPull, fmt.Errorf("AWS fixture requires IDAPPS_E2E_GHCR_USER and IDAPPS_E2E_GHCR_TOKEN"))
			}
			payload, err := json.Marshal(map[string]string{"username": user, "password": token, "serveraddress": "ghcr.io"})
			if err != nil {
				return fail("pull", DiagnosticPull, err)
			}
			auth = base64.URLEncoding.EncodeToString(payload)
		}
		resp, err := s.fixtureRequestWithAuth(ctx, http.MethodPost, "/images/create?fromImage="+url.QueryEscape(imageRef), nil, "", auth)
		if err == nil {
			_, err = fixtureStream(resp)
		}
		if err != nil {
			if auth != "" {
			err = fmt.Errorf("authenticated GHCR fixture pull failed")
			}
			return fail("pull", DiagnosticPull, err)
		}
	}
	out.Fixture.Images = append(out.Fixture.Images, Image{Declared: declared})
	resp, err := s.fixtureRequest(ctx, http.MethodGet, "/images/"+url.PathEscape(imageRef)+"/json", nil, "")
	if err != nil {
		return fail("image inspection", DiagnosticExecution, err)
	}
	var imageInfo struct {
		ID string `json:"Id"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&imageInfo)
	resp.Body.Close()
	if err != nil || !strings.HasPrefix(imageInfo.ID, "sha256:") || !hex64.MatchString(strings.TrimPrefix(imageInfo.ID, "sha256:")) || (building && imageInfo.ID != imageRef) {
		return fail("image inspection", DiagnosticExecution, fmt.Errorf("missing resolved image identity"))
	}
	out.Fixture.Images[0].Resolved = &imageInfo.ID
	port := spec.Port + "/tcp"
	hostConfig := map[string]any{"PortBindings": map[string]any{port: []map[string]string{{"HostIp": "127.0.0.1", "HostPort": hostPort}}}}
	create := map[string]any{"Image": imageInfo.ID, "Env": spec.Env, "Cmd": spec.Command, "ExposedPorts": map[string]any{port: map[string]any{}}, "HostConfig": hostConfig}
	if spec.ExportTarget != "" {
		if s.State == nil || s.State.Root != s.State.ownedRoot {
			return fail("export", DiagnosticExecution, fmt.Errorf("owned isolation required"))
		}
		if err := isolatedDir(s.State.Root, s.State.Root); err != nil {
			return fail("export", DiagnosticExecution, err)
		}
		exportDir, err := os.MkdirTemp(s.State.Root, "fixture-export-")
		if err != nil {
			return fail("export", DiagnosticExecution, err)
		}
		if err := s.recordHelper(exportDir, true); err != nil {
			return fail("export", DiagnosticExecution, errors.Join(err, os.Remove(exportDir)))
		}
		out.ExportDir = exportDir
		create["User"] = fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
		hostConfig["Mounts"] = []map[string]string{{"Type": "bind", "Source": exportDir, "Target": spec.ExportTarget}}
	}
	body, _ := json.Marshal(create)
	if err = s.sameEngine(ctx); err != nil {
		return fail("create", DiagnosticExecution, err)
	}
	resp, err = s.fixtureRequest(ctx, http.MethodPost, "/containers/create", bytes.NewReader(body), "application/json")
	if err != nil {
		return fail("create", DiagnosticExecution, err)
	}
	createdID, decodeErr := fixtureCreateID(resp.Body, func(id string) error { return s.recordContainer(id, "", true, spec.ExportTarget != "") })
	resp.Body.Close()
	if decodeErr != nil {
		return fail("create", DiagnosticExecution, fmt.Errorf("invalid container create response: %w", decodeErr))
	}
	if createdID == "" {
		return fail("create", DiagnosticExecution, fmt.Errorf("missing container ID"))
	}
	defer func() {
		if spec.ExportTarget != "" {
			return
		}
		logCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		err := s.sameEngine(logCtx)
		var resp *http.Response
		if err == nil {
			resp, err = s.fixtureRequest(logCtx, http.MethodGet, "/containers/"+url.PathEscape(createdID)+"/logs?stdout=1&stderr=1&tail=200", nil, "")
		}
		if err == nil {
			var logs string
			logs, err = fixtureLogs(resp.Body, spec.Redact)
			resp.Body.Close()
			if err == nil {
				out.Fixture.Logs = logs
			}
		}
		if err != nil {
			_, logErr := fail("fixture logs", DiagnosticExecution, err)
			retErr = errors.Join(retErr, logErr)
		}
	}()
	if err = s.sameEngine(ctx); err != nil {
		return fail("start", DiagnosticExecution, err)
	}
	resp, err = s.fixtureRequest(ctx, http.MethodPost, "/containers/"+url.PathEscape(createdID)+"/start", nil, "")
	if err != nil {
		return fail("start", DiagnosticExecution, err)
	}
	resp.Body.Close()
	resp, err = s.fixtureRequest(ctx, http.MethodGet, "/containers/"+url.PathEscape(createdID)+"/json", nil, "")
	if err != nil {
		return fail("endpoint", DiagnosticExecution, err)
	}
	var inspect struct {
		NetworkSettings struct {
			Ports map[string][]struct {
				HostIP   string `json:"HostIp"`
				HostPort string `json:"HostPort"`
			} `json:"Ports"`
		} `json:"NetworkSettings"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&inspect)
	resp.Body.Close()
	bindings := inspect.NetworkSettings.Ports[port]
	if err != nil || len(bindings) != 1 || bindings[0].HostIP != "127.0.0.1" {
		return fail("endpoint", DiagnosticExecution, fmt.Errorf("missing loopback port binding"))
	}
	p, err := strconv.Atoi(bindings[0].HostPort)
	if err != nil || p < 1 || p > 65535 {
		return fail("endpoint", DiagnosticExecution, fmt.Errorf("invalid host port"))
	}
	if spec.FixedLoopbackPort && bindings[0].HostPort != hostPort {
		return fail("endpoint", DiagnosticExecution, fmt.Errorf("expected fixed loopback port %s", hostPort))
	}
	out.Endpoint = net.JoinHostPort("127.0.0.1", bindings[0].HostPort)
	if spec.Seed != nil {
		if err := spec.Seed(ctx, out.Endpoint, spec.SeedInputs); err != nil {
			return fail("seed", DiagnosticExecution, err)
		}
		if err := ctx.Err(); err != nil {
			return fail("seed", DiagnosticExecution, err)
		}
	}
	if spec.ReadyExport != nil {
		err = spec.ReadyExport(ctx, out.Endpoint, out.ExportDir)
	} else {
		err = spec.Ready(ctx, out.Endpoint)
	}
	if err != nil {
		return fail("readiness", DiagnosticReadiness, err)
	}
	if err := ctx.Err(); err != nil {
		return fail("readiness", DiagnosticReadiness, err)
	}
	return out, nil
}

func fixtureRawRedactor(secrets []string) func(string) string {
	sorted := append([]string(nil), secrets...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	pairs := []string{}
	for _, v := range sorted {
		if v != "" {
			pairs = append(pairs, v, "[REDACTED]")
		}
	}
	r := strings.NewReplacer(pairs...)
	return r.Replace
}

func fixtureRedactor(secrets []string) func(string) string {
	raw := fixtureRawRedactor(secrets)
	return func(s string) string { return strings.ToValidUTF8(raw(s), "�") }
}
func (s *Session) fixtureRequest(ctx context.Context, method, endpoint string, body io.Reader, contentType string) (*http.Response, error) {
	return s.fixtureRequestWithAuth(ctx, method, endpoint, body, contentType, "")
}

func (s *Session) fixtureRequestWithAuth(ctx context.Context, method, endpoint string, body io.Reader, contentType, auth string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+endpoint, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if auth != "" {
		req.Header.Set("X-Registry-Auth", auth)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, fmt.Errorf("Docker returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}
func fixtureStream(resp *http.Response) (string, error) {
	var imageID string
	defer resp.Body.Close()
	limited := &io.LimitedReader{R: resp.Body, N: 16 << 20}
	dec := json.NewDecoder(limited)
	for {
		var msg struct {
			Aux struct {
				ID string `json:"ID"`
			} `json:"aux"`
			Error       string `json:"error"`
			ErrorDetail struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		err := dec.Decode(&msg)
		if err == io.EOF {
			if limited.N == 0 {
				return "", fmt.Errorf("Docker response exceeds limit")
			}
			return imageID, nil
		}
		if err != nil {
			return "", err
		}
		if msg.Aux.ID != "" {
			imageID = msg.Aux.ID
		}
		if msg.Error != "" {
			return "", errors.New(msg.Error)
		}
		if msg.ErrorDetail.Message != "" {
			return "", errors.New(msg.ErrorDetail.Message)
		}
	}
}
func validateDockerfile(inputs map[string][]byte) error {
	data, ok := inputs["Dockerfile"]
	if !ok {
		return fmt.Errorf("Dockerfile missing from context")
	}
	for name := range inputs {
		if name == "." || strings.HasPrefix(name, "/") || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("invalid context path %q", name)
		}
	}
	// Reject variable expansion, continuations and remote ADD; this deliberately
	// supports a conservative Dockerfile subset that can be validated offline.
	scanner := bufio.NewScanner(bytes.NewReader(data))
	found := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") {
			directive, _, hasValue := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, "#")), "=")
			if hasValue && (strings.EqualFold(strings.TrimSpace(directive), "syntax") || strings.EqualFold(strings.TrimSpace(directive), "escape")) {
				return fmt.Errorf("Dockerfile parser directives are unsupported")
			}
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if strings.HasSuffix(line, "\\") {
			return fmt.Errorf("Dockerfile continuations are unsupported")
		}
		if strings.EqualFold(fields[0], "FROM") {
			if len(fields) < 2 || strings.HasPrefix(fields[1], "--") {
				return fmt.Errorf("invalid base image")
			}
			if fields[1] != "scratch" {
				if err := validateFixtureImage(fields[1]); err != nil {
					return fmt.Errorf("base image: %w", err)
				}
			}
			found = true
		}
		if strings.EqualFold(fields[0], "ONBUILD") || (strings.EqualFold(fields[0], "RUN") && strings.Contains(strings.ToLower(line), "--mount")) {
			return fmt.Errorf("Dockerfile build triggers and mounts are unsupported")
		}
		if (strings.EqualFold(fields[0], "COPY") || strings.EqualFold(fields[0], "ADD")) && strings.Contains(strings.ToLower(line), "--from") {
			return fmt.Errorf("COPY/ADD --from is unsupported")
		}
		if strings.EqualFold(fields[0], "ADD") {
			return fmt.Errorf("ADD is unsupported")
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("Dockerfile has no base image")
	}
	return nil
}
func fixtureArchive(inputs map[string][]byte) ([]byte, string, error) {
	names := make([]string, 0, len(inputs))
	for name := range inputs {
		names = append(names, name)
	}
	sort.Strings(names)
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, name := range names {
		data := inputs[name]
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(data))}); err != nil {
			return nil, "", err
		}
		if _, err := tw.Write(data); err != nil {
			return nil, "", err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(b.Bytes())
	return b.Bytes(), fmt.Sprintf("%x", sum), nil
}

// Register the ID as soon as its complete JSON value arrives, even if the
// remainder of the response is truncated or cancellation interrupts decoding.
func fixtureCreateID(r io.Reader, register func(string) error) (string, error) {
	d := json.NewDecoder(io.LimitReader(r, 1<<20))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return "", fmt.Errorf("invalid create response")
	}
	id := ""
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return id, err
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return id, err
		}
		if key == "Id" {
			if id != "" {
				return id, fmt.Errorf("duplicate container ID")
			}
			if err = json.Unmarshal(value, &id); err != nil || id == "" {
				return "", fmt.Errorf("invalid container ID")
			}
			if err = register(id); err != nil {
				return id, err
			}
		}
	}
	_, err = d.Token()
	return id, err
}

// fixtureLogs decodes and redacts each Docker stream independently. A marker
// makes truncation visible, and partial secret suffixes never enter evidence.
func fixtureLogs(source io.Reader, secrets []string) (string, error) {
	const logLimit = 64 << 10
	const marker = "\n[logs truncated]"
	extra := 0
	for _, secret := range secrets {
		if len(secret) > extra {
			extra = len(secret)
		}
	}
	limit := logLimit + extra
	input := &io.LimitedReader{R: source, N: int64(limit) + (4 << 20)}
	reader := bufio.NewReader(input)
	header, peekErr := reader.Peek(8)
	framed := peekErr == nil && (header[0] == 1 || header[0] == 2) && header[1] == 0 && header[2] == 0 && header[3] == 0
	var streams [2]bytes.Buffer
	truncated := false
	if !framed {
		n, err := io.CopyN(&streams[0], reader, int64(limit)+1)
		if err != nil && err != io.EOF {
			return "", err
		}
		truncated = n > int64(limit)
	} else {
		total := 0
		for {
			var frame [8]byte
			_, err := io.ReadFull(reader, frame[:])
			if err == io.EOF {
				if input.N == 0 {
					truncated = true
				}
				break
			}
			if err != nil {
				return "", fmt.Errorf("invalid Docker log frame: %w", err)
			}
			if (frame[0] != 1 && frame[0] != 2) || frame[1] != 0 || frame[2] != 0 || frame[3] != 0 {
				return "", fmt.Errorf("invalid Docker log frame header")
			}
			size := int64(binary.BigEndian.Uint32(frame[4:]))
			remaining := int64(limit - total)
			count := size
			if count > remaining {
				count = remaining
				truncated = true
			}
			if _, err := io.CopyN(&streams[frame[0]-1], reader, count); err != nil {
				return "", fmt.Errorf("truncated Docker log frame: %w", err)
			}
			total += int(count)
			if truncated {
				break
			}
		}
	}
	redact := func(data string) string {
		// Replace complete secrets first so overlapping suffixes cannot expose them.
		data = fixtureRawRedactor(secrets)(data)
		longest := 0
		for _, secret := range secrets {
			for n := 1; n < len(secret) && n <= len(data); n++ {
				if n > longest && strings.HasSuffix(data, secret[:n]) {
					longest = n
				}
			}
		}
		if truncated && longest > 0 {
			data = data[:len(data)-longest] + "[REDACTED]"
		}
		return strings.ToValidUTF8(data, "�")
	}
	logs := redact(streams[0].String())
	if streams[1].Len() != 0 {
		if logs != "" {
			logs += "\n"
		}
		logs += redact(streams[1].String())
	}
	if len(logs) > logLimit-len(marker) {
		truncated = true
		logs = strings.ToValidUTF8(logs[:logLimit-len(marker)], "�")
	}
	if truncated {
		logs += marker
	}
	return logs, nil
}
