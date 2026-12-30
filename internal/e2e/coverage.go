package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/eumorphon/idapps/internal/catalogue"
	"github.com/onsi/ginkgo/v2/types"
)

// Coverage is structural dry-run evidence, not evidence of successful execution.
type Coverage struct {
	App       string
	Package   string
	Scenarios []string
	specs     []types.SpecReport
}

// CheckCatalogueCoverage validates the checkout and discovers every app suite offline.
func CheckCatalogueCoverage(ctx context.Context, root string, timeout time.Duration) ([]Coverage, error) {
	return checkCatalogueCoverage(ctx, root, timeout, "")
}

func checkCatalogueCoverage(ctx context.Context, root string, timeout time.Duration, moduleCache string) ([]Coverage, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("checkout root: %w", err)
	}
	cat, err := catalogue.ReadTree(filepath.Join(root, "catalogue"), "999999.0.0")
	if err != nil {
		return nil, fmt.Errorf("catalogue validation: %w", err)
	}
	names := make([]string, 0, len(cat.Apps))
	for n := range cat.Apps {
		names = append(names, n)
	}
	sort.Strings(names)
	base := filepath.Join(root, "e2e", "catalogue")
	for _, parent := range []string{filepath.Join(root, "e2e"), base} {
		info, statErr := os.Lstat(parent)
		if statErr != nil && !os.IsNotExist(statErr) {
			return nil, fmt.Errorf("inventory: %w", statErr)
		}
		if statErr == nil && info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("inventory: symlink suite root %s", parent)
		}
	}
	entries, err := os.ReadDir(base)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("inventory: %w", err)
	}
	dirs := map[string]bool{}
	var problems []string
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 {
			problems = append(problems, fmt.Sprintf("symlink suite %s", e.Name()))
			continue
		}
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			problems = append(problems, "orphan suite file "+filepath.Join(base, e.Name()))
			continue
		}
		if e.IsDir() {
			dirs[e.Name()] = true
			err = filepath.WalkDir(filepath.Join(base, e.Name()), func(p string, d os.DirEntry, err error) error {
				if e := ctx.Err(); e != nil {
					return e
				}
				if err != nil {
					return err
				}
				rel, relErr := filepath.Rel(filepath.Join(base, e.Name()), p)
				if relErr != nil {
					return relErr
				}
				if d.Type()&os.ModeSymlink != 0 {
					problems = append(problems, fmt.Sprintf("symlink suite entry %s", p))
					return nil
				}
				parts := strings.Split(filepath.ToSlash(rel), "/")
				inTestdata := false
				for _, part := range parts {
					if part == "testdata" {
						inTestdata = true
					}
				}
				if len(parts) > 1 && !d.IsDir() && strings.HasSuffix(d.Name(), ".go") && !inTestdata {
					problems = append(problems, fmt.Sprintf("nested suite package %s", p))
				}

				return nil
			})
			if err != nil {
				problems = append(problems, err.Error())
			}
		}
	}
	for _, n := range names {
		if !dirs[n] {
			problems = append(problems, "missing suite "+n+" (e2e/catalogue/"+n+")")
		}
	}
	for n := range dirs {
		if _, ok := cat.Apps[n]; !ok {
			problems = append(problems, "orphan suite "+n+" (e2e/catalogue/"+n+")")
		}
	}
	sort.Strings(problems)
	if len(problems) > 0 {
		return nil, fmt.Errorf("inventory: %s", strings.Join(problems, "; "))
	}
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	tmp, err := os.MkdirTemp("", "idapps-coverage-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	env := cleanCoverageEnv()
	if moduleCache != "" {
		filtered := env[:0]
		for _, entry := range env {
			if !strings.HasPrefix(entry, "GOMODCACHE=") {
				filtered = append(filtered, entry)
			}
		}
		env = append(filtered, "GOMODCACHE="+moduleCache)
	}
	for i, n := range names {
		binary := filepath.Join(tmp, coverageBinaryName(i))
		pkg := "./e2e/catalogue/" + n
		out, err := coverageCommand(ctx, timeout, root, env, filepath.Join(runtime.GOROOT(), "bin", "go"), "test", "-mod=readonly", "-c", "-o", binary, pkg)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s compilation: %v: %s", pkg, err, out))
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	results := make([]Coverage, 0, len(names))
	for i, n := range names {
		pkg := "e2e/catalogue/" + n
		dir := filepath.Join(base, n)
		report := filepath.Join(tmp, fmt.Sprintf("report-%d.json", i))
		binary := filepath.Join(tmp, coverageBinaryName(i))
		discoveryEnv := append(append([]string{}, env...), "IDAPPS_CATALOGUE_DISCOVERY=1")
		out, runErr := coverageCommand(ctx, timeout, dir, discoveryEnv, binary, "-test.run=^TestCatalogueE2E$", "-ginkgo.dry-run", "-ginkgo.json-report="+report)
		reportCtx, cancelReport := context.WithTimeout(ctx, timeout)
		data, readErr := ReadEvidenceFile(reportCtx, report)
		cancelReport()
		if readErr != nil {
			problems = append(problems, fmt.Sprintf("%s discovery: missing report (%v; %v): %s", pkg, readErr, runErr, out))
			continue
		}
		var reports []types.Report
		if err = json.Unmarshal(data, &reports); err != nil || len(reports) != 1 {
			problems = append(problems, fmt.Sprintf("%s discovery: invalid report (%v; reports=%d)", pkg, err, len(reports)))
			continue
		}
		r := reports[0]
		var issues []string
		if filepath.Clean(r.SuitePath) != filepath.Clean(dir) {
			issues = append(issues, "suite path mismatch")
		}
		marker := false
		for _, label := range r.SuiteLabels {
			if label == "idapps:catalogue-bootstrap" {
				marker = true
			}
		}
		if !marker {
			issues = append(issues, "missing canonical bootstrap marker")
		}
		cfg := r.SuiteConfig
		if len(cfg.FocusStrings) != 0 || len(cfg.SkipStrings) != 0 || len(cfg.FocusFiles) != 0 || len(cfg.SkipFiles) != 0 || cfg.LabelFilter != "" || cfg.SemVerFilter != "" {
			issues = append(issues, "filtered discovery report")
		}
		if !r.SuiteConfig.DryRun {
			issues = append(issues, "report is not dry-run")
		}
		if r.SuiteHasProgrammaticFocus {
			issues = append(issues, "focused suite")
		}
		if runErr != nil {
			issues = append(issues, fmt.Sprintf("process: %v: %s", runErr, out))
		}
		if !r.SuiteSucceeded {
			issues = append(issues, "suite failed")
		}
		c := Coverage{App: n, Package: pkg, Scenarios: []string{}}
		for _, s := range r.SpecReports {
			if s.LeafNodeType != types.NodeTypeIt {
				continue
			}
			name := strings.Join(append(append([]string{}, s.ContainerHierarchyTexts...), s.LeafNodeText), " ")
			c.Scenarios = append(c.Scenarios, name)
			c.specs = append(c.specs, s)
			labels := map[string]bool{}
			for _, l := range r.SuiteLabels {
				if strings.HasPrefix(l, "app:") {
					labels[l] = true
				}
			}
			for _, ls := range s.ContainerHierarchyLabels {
				for _, l := range ls {
					if strings.HasPrefix(l, "app:") {
						labels[l] = true
					}
				}
			}
			for _, l := range s.LeafNodeLabels {
				if strings.HasPrefix(l, "app:") {
					labels[l] = true
				}
			}
			top := false
			if len(s.ContainerHierarchyLabels) > 0 {
				for _, l := range s.ContainerHierarchyLabels[0] {
					if l == "app:"+n {
						top = true
					}
				}
			}
			if len(labels) != 1 || !labels["app:"+n] || !top {
				issues = append(issues, fmt.Sprintf("scenario %q: invalid app labels", name))
			}
			if s.State != types.SpecStatePassed {
				issues = append(issues, fmt.Sprintf("scenario %q: %s", name, s.State))
			}
		}
		if len(c.Scenarios) == 0 {
			issues = append(issues, "no It scenarios")
		}
		sort.Strings(c.Scenarios)
		if len(issues) > 0 {
			sort.Strings(issues)
			problems = append(problems, fmt.Sprintf("%s discovery: %s", pkg, strings.Join(issues, ", ")))
		}
		results = append(results, c)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return results, nil
}

func cleanCoverageEnv() []string {
	var env []string
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		if strings.HasPrefix(key, "GINKGO_") || strings.HasPrefix(key, "IDAPPS_CATALOGUE_") || key == "GOFLAGS" || key == "GOOS" || key == "GOARCH" || key == "GOPROXY" || key == "GOSUMDB" || key == "GOWORK" || key == "GOTOOLCHAIN" || key == "GOENV" || key == "GOPRIVATE" || key == "GONOPROXY" || key == "GONOSUMDB" {
			continue
		}
		env = append(env, v)
	}
	return append(env, "GOPROXY=off", "GOSUMDB=off", "GOPRIVATE=", "GONOPROXY=none", "GONOSUMDB=none", "GOFLAGS=", "GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
}

type limitedOutput struct{ b bytes.Buffer }

func (l *limitedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if l.b.Len() < 32768 {
		_, _ = l.b.Write(p[:min(len(p), 32768-l.b.Len())])
	}
	return n, nil
}
func coverageCommand(ctx context.Context, timeout time.Duration, dir string, env []string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	configureProcessGroup(cmd)
	cmd.WaitDelay = time.Second
	var out limitedOutput
	cmd.Stdout = io.Writer(&out)
	cmd.Stderr = io.Writer(&out)
	err := cmd.Run()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return out.b.String(), err
}

func coverageBinaryName(i int) string {
	name := fmt.Sprintf("suite-%d", i)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// ReadEvidenceFile reads bounded evidence from a regular file without following a final symlink.
func ReadEvidenceFile(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("report is not a regular file")
	}
	f, err := openCoverageReport(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("report changed or is not a regular file")
	}
	var data bytes.Buffer
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, readErr := f.Read(buf)
		if data.Len()+n > 16*1024*1024 {
			return nil, fmt.Errorf("report exceeds size limit")
		}
		_, _ = data.Write(buf[:n])
		if readErr == io.EOF {
			return data.Bytes(), nil
		}
		if readErr != nil {
			return nil, readErr
		}
	}
}
