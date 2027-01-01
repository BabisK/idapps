package etcdctl_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// etcd v3.6.4 manifest list, pinned independently of the catalogue.
const fixtureImage = "gcr.io/etcd-development/etcd@sha256:5d10878e4fd4ebfdf82bc142fb044542a3ca514c0ee169277643a84d6816892a"

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "etcdctl")
}

var _ = Describe("etcdctl", Label("app:etcdctl"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext
	var endpoint string

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())

		fixture, err := suite.StartFixture(ctx, e2e.FixtureSpec{
			Name:  "etcdctl-server",
			Image: fixtureImage,
			Port:  "2379",
			Command: []string{
				"/usr/local/bin/etcd",
				"--listen-client-urls=http://0.0.0.0:2379",
				"--advertise-client-urls=http://127.0.0.1:2379",
			},
			Timeout: 2 * time.Minute,
			Ready:   waitForEtcd,
		})
		Expect(err).NotTo(HaveOccurred())
		endpoint = "http://" + fixture.Endpoint
	})

	invoke := func(ctx SpecContext, args ...string) e2e.Process {
		GinkgoHelper()
		result, err := suite.Invoke(ctx, e2e.InvocationOptions{
			Args:    append([]string{"--endpoints=" + endpoint}, args...),
			Timeout: 30 * time.Second,
		})
		Expect(err).NotTo(HaveOccurred())
		return result
	}

	expectOutput := func(ctx SpecContext, want string, args ...string) {
		GinkgoHelper()
		result := invoke(ctx, args...)
		Expect(result.ExitCode).To(HaveValue(Equal(0)), "%s: %s", args[0], result.Stderr)
		Expect(result.Stdout).To(Equal(want))
	}

	When("separate invocations target the same etcd endpoint", func() {
		It("writes, retrieves and deletes a key", func(ctx SpecContext) {
			const key = "catalogue:round-trip"
			const value = "hello etcd"
			expectOutput(ctx, "OK\n", "put", key, value)
			expectOutput(ctx, key+"\n"+value+"\n", "get", key)
			expectOutput(ctx, "1\n", "del", key)
			expectOutput(ctx, "", "get", key)
		})
	})

	When("a put uses an invalid lease ID", func() {
		It("reports the error and keeps the existing value", func(ctx SpecContext) {
			const key = "catalogue:rejected-put"
			const value = "original value"
			expectOutput(ctx, "OK\n", "put", key, value)

			result := invoke(ctx, "put", key, "replacement", "--lease=invalid")
			Expect(result.ExitCode).To(HaveValue(Equal(128)))
			Expect(result.Stdout).To(BeEmpty())
			Expect(result.Stderr).To(ContainSubstring("bad lease ID"))

			expectOutput(ctx, key+"\n"+value+"\n", "get", key)
		})
	})
})

func waitForEtcd(ctx context.Context, endpoint string) error {
	client := &http.Client{Timeout: time.Second}
	retry := time.NewTicker(250 * time.Millisecond)
	defer retry.Stop()

	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+endpoint+"/readyz", nil)
		if err != nil {
			return err
		}
		response, err := client.Do(request)
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
			err = fmt.Errorf("etcd readiness returned %s", response.Status)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for etcd readiness: %w (last probe: %v)", ctx.Err(), err)
		case <-retry.C:
		}
	}
}
