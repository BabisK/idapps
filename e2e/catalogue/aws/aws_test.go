package aws_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const endpoint = "https://127.0.0.1:9297"
const caBundle = "/tmp/.aws/ca.pem"

// Fill this pin from the verified Linux amd64 GHCR manifest before delivery.
const fixtureImage = "ghcr.io/eumorphon/idapps-aws-emulator-fixture@sha256:cfc47e61fff2d09427cf1343d16cb4d5c96f32789df677b3c67c934c7b4aa64a"

func TestCatalogueE2E(t *testing.T) { e2e.RunCatalogueSuite(t, "aws") }

var _ = Describe("aws", Label("app:aws"), Ordered, func() {
	var suite *e2e.SuiteContext

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())
		Expect(fixtureImage).NotTo(BeEmpty(), "publish and pin the AWS Emulator fixture")
		_, err = suite.StartFixture(ctx, e2e.FixtureSpec{
			Name: "aws-emulator", Image: fixtureImage, Port: "9297",
			FixedLoopbackPort: true, ExportTarget: "/home/emulator/.aws/emulator",
			Timeout: 2 * time.Minute,
			ReadyExport: func(ctx context.Context, address, exportDir string) error {
				if "https://"+address != endpoint {
					return fmt.Errorf("unexpected emulator endpoint")
				}
				return bootstrap(ctx, suite, exportDir)
			},
		})
		Expect(err).NotTo(HaveOccurred())
	})

	invoke := func(ctx SpecContext, bundle string, action ...string) e2e.Process {
		args := []string{"--endpoint-url", endpoint, "--ca-bundle", bundle, "--profile", "default",
			"--region", "us-east-1", "--output", "json", "--no-cli-pager", "--no-cli-auto-prompt", "s3api"}
		process, err := suite.Invoke(ctx, e2e.InvocationOptions{Args: append(args, action...), Timeout: 20 * time.Second})
		Expect(err).NotTo(HaveOccurred())
		return process
	}

	When("the CLI connects over verified HTTPS", func() {
		It("lists, creates and deletes a bucket", func(ctx SpecContext) {
			var nonce [16]byte
			_, err := rand.Read(nonce[:])
			Expect(err).NotTo(HaveOccurred())
			bucket := "idapps-" + hex.EncodeToString(nonce[:])
			count := func() int {
				result := invoke(ctx, caBundle, "list-buckets")
				Expect(result.ExitCode).To(HaveValue(Equal(0)), "%s", result.Stderr)
				var listing struct {
					Buckets []struct{ Name string }
				}
				Expect(json.Unmarshal([]byte(result.Stdout), &listing)).To(Succeed())
				Expect(listing.Buckets).NotTo(BeNil())
				matches := 0
				for _, item := range listing.Buckets {
					if item.Name == bucket {
						matches++
					}
				}
				return matches
			}
			Expect(count()).To(Equal(0))
			created := invoke(ctx, caBundle, "create-bucket", "--bucket", bucket)
			Expect(created.ExitCode).To(HaveValue(Equal(0)), "%s", created.Stderr)
			Expect(count()).To(Equal(1))
			deleted := invoke(ctx, caBundle, "delete-bucket", "--bucket", bucket)
			Expect(deleted.ExitCode).To(HaveValue(Equal(0)), "%s", deleted.Stderr)
			Expect(count()).To(Equal(0))
		})
	})

	When("the CLI trusts an unrelated CA", func() {
		It("rejects the emulator certificate", func(ctx SpecContext) {
			key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			Expect(err).NotTo(HaveOccurred())
			now := time.Now()
			cert := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour),
				NotAfter: now.Add(time.Hour), BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign}
			der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(filepath.Join(suite.HomeDir, ".aws", "unrelated.pem"),
				pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600)).To(Succeed())
			result := invoke(ctx, "/tmp/.aws/unrelated.pem", "list-buckets")
			Expect(result.ExitCode).To(HaveValue(Not(Equal(0))))
			Expect(result.Stderr).To(MatchRegexp("(?i)certificate.verify.failed"))
		})
	})
})

var credentialsPattern = regexp.MustCompile(`\A[ \t]*\[default\][ \t]*\r?\n[ \t]*aws_access_key_id[ \t]*=[ \t]*([A-Za-z0-9]+)[ \t]*\r?\n[ \t]*aws_secret_access_key[ \t]*=[ \t]*([A-Za-z0-9/+=]+)[ \t\r\n]*\z`)

func bootstrap(ctx context.Context, suite *e2e.SuiteContext, exportDir string) error {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		err := configure(ctx, suite, exportDir)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for trusted emulator HTTPS: %w (last probe: %v)", ctx.Err(), err)
		case <-tick.C:
		}
	}
}

func configure(ctx context.Context, suite *e2e.SuiteContext, exportDir string) error {
	root, err := os.OpenRoot(exportDir)
	if err != nil {
		return err
	}
	defer root.Close()

	ca, err := readExport(root, "ca.pem")
	if err != nil {
		return err
	}
	credentials, err := readExport(root, "emulator_credentials")
	if err != nil {
		return err
	}
	match := credentialsPattern.FindSubmatch(credentials)
	if len(match) != 3 {
		return errors.New("expected static default emulator credentials")
	}
	config, err := readExport(root, "config")
	if err != nil {
		return err
	}
	if !strings.Contains(string(config), "endpoint_url = "+endpoint) || !strings.Contains(string(config), "region = us-east-1") {
		return errors.New("unexpected emulator config endpoint or region")
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return errors.New("invalid emulator CA")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/__admin/health", nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("emulator health HTTP %d", response.StatusCode)
	}
	if err := suite.RegisterSecrets(ctx, string(match[1]), string(match[2])); err != nil {
		return err
	}
	dir := filepath.Join(suite.HomeDir, ".aws")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for name, content := range map[string][]byte{
		"ca.pem":      ca,
		"credentials": credentials,
		"config":      []byte("[default]\nregion = us-east-1\nendpoint_url = " + endpoint + "\ns3 =\n    addressing_style = path\n"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0600); err != nil {
			return err
		}
	}
	return nil
}

func readExport(root *os.Root, name string) ([]byte, error) {
	const limit = 16 << 10
	dir, err := root.Lstat("9297")
	if err != nil {
		return nil, err
	}
	if !dir.IsDir() {
		return nil, errors.New("invalid emulator export directory")
	}
	file := filepath.Join("9297", name)
	info, err := root.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("invalid emulator export file")
	}
	opened, err := root.Open(file)
	if err != nil {
		return nil, err
	}
	defer opened.Close()
	actual, err := opened.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return nil, errors.New("emulator export file changed during open")
	}
	data, err := io.ReadAll(io.LimitReader(opened, limit+1))
	if len(data) > limit {
		return nil, errors.New("emulator export file exceeds limit")
	}
	return data, err
}
