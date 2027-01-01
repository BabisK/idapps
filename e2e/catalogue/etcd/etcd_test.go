package etcd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const endpoint = "127.0.0.1:2379"

type keyValue struct {
	Key   []byte `json:"key"`
	Value []byte `json:"value,omitempty"`
}

type kvResponse struct {
	KVs     []keyValue `json:"kvs"`
	Deleted string     `json:"deleted"`
}

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "etcd")
}

var _ = Describe("etcd", Label("app:etcd"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext

	invoke := func(ctx context.Context, verb string, timeout time.Duration) {
		GinkgoHelper()
		result, err := suite.Invoke(ctx, e2e.InvocationOptions{Args: []string{verb}, Timeout: timeout})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.ExitCode).To(HaveValue(Equal(0)), "%s: %s", verb, result.Stderr)
	}

	waitReady := func(ctx context.Context) {
		GinkgoHelper()
		Eventually(func(ctx context.Context) error {
			_, err := requestKV(ctx, "range", keyValue{Key: []byte("catalogue:readiness")})
			return err
		}).WithContext(ctx).WithTimeout(30 * time.Second).WithPolling(250 * time.Millisecond).Should(Succeed())
	}

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())
		invoke(ctx, "start", 2*time.Minute)
		waitReady(ctx)
	})

	When("a client uses the published etcd v3 endpoint", func() {
		It("writes, reads and deletes a known key", func(ctx SpecContext) {
			pair := keyValue{Key: []byte("catalogue:operations"), Value: []byte("hello etcd")}
			query := keyValue{Key: pair.Key}
			Expect(requestKV(ctx, "put", pair)).Error().NotTo(HaveOccurred())

			reply, err := requestKV(ctx, "range", query)
			Expect(err).NotTo(HaveOccurred())
			Expect(reply.KVs).To(Equal([]keyValue{pair}))

			reply, err = requestKV(ctx, "deleterange", query)
			Expect(err).NotTo(HaveOccurred())
			Expect(reply.Deleted).To(Equal("1"))

			reply, err = requestKV(ctx, "range", query)
			Expect(err).NotTo(HaveOccurred())
			Expect(reply.KVs).To(BeEmpty())
		})
	})

	When("the launcher stops and recreates the service", func() {
		It("closes the endpoint and starts without the previously written key", func(ctx SpecContext) {
			pair := keyValue{Key: []byte("catalogue:restart"), Value: []byte("before stop")}
			query := keyValue{Key: pair.Key}
			Expect(requestKV(ctx, "put", pair)).Error().NotTo(HaveOccurred())
			reply, err := requestKV(ctx, "range", query)
			Expect(err).NotTo(HaveOccurred())
			Expect(reply.KVs).To(Equal([]keyValue{pair}))

			invoke(ctx, "stop", 30*time.Second)
			removalCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			Expect(suite.WaitForAppContainersRemoved(removalCtx)).To(Succeed())
			Eventually(func(ctx context.Context) error {
				conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", endpoint)
				if err != nil {
					return err
				}
				conn.Close()
				return nil
			}).WithContext(ctx).WithTimeout(15 * time.Second).WithPolling(250 * time.Millisecond).
				Should(MatchError(syscall.ECONNREFUSED))

			invoke(ctx, "start", 30*time.Second)
			waitReady(ctx)
			// etcd defaults to default.etcd in the image working directory, outside /etcd-data.
			reply, err = requestKV(ctx, "range", query)
			Expect(err).NotTo(HaveOccurred())
			Expect(reply.KVs).To(BeEmpty())
		})
	})
})

func requestKV(ctx context.Context, operation string, input keyValue) (kvResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var result kvResponse
	body, err := json.Marshal(input)
	if err != nil {
		return result, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+endpoint+"/v3/kv/"+operation, bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return result, fmt.Errorf("etcd %s: %s: %s", operation, response.Status, detail)
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return result, fmt.Errorf("etcd %s: %w", operation, err)
	}
	return result, nil
}
