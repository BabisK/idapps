package redis_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const endpoint = "127.0.0.1:6379"

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "redis")
}

var _ = Describe("redis", Label("app:redis"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext

	invoke := func(ctx context.Context, verb string, timeout time.Duration) {
		GinkgoHelper()
		result, err := suite.Invoke(ctx, e2e.InvocationOptions{Args: []string{verb}, Timeout: timeout})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.ExitCode).To(HaveValue(Equal(0)), "%s: %s", verb, result.Stderr)
	}

	waitReady := func(ctx context.Context) {
		GinkgoHelper()
		Eventually(checkRedis).WithContext(ctx).WithArguments("+PONG\r\n", "PING").
			WithTimeout(30 * time.Second).WithPolling(250 * time.Millisecond).Should(Succeed())
	}

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())
		invoke(ctx, "start", 2*time.Minute)
		waitReady(ctx)
	})

	When("a client uses the published TCP endpoint", func() {
		It("can set, read and delete a key", func(ctx SpecContext) {
			const key = "catalogue:operations"
			Expect(checkRedis(ctx, "+OK\r\n", "SET", key, "hello redis")).To(Succeed())
			Expect(checkRedis(ctx, "$11\r\nhello redis\r\n", "GET", key)).To(Succeed())
			Expect(checkRedis(ctx, ":1\r\n", "DEL", key)).To(Succeed())
			Expect(checkRedis(ctx, "$-1\r\n", "GET", key)).To(Succeed())
		})
	})

	When("the launcher stops the service after Redis saves a snapshot", func() {
		It("closes the endpoint and restores the key in a new container", func(ctx SpecContext) {
			const key = "catalogue:persistence"
			Expect(checkRedis(ctx, "+OK\r\n", "SET", key, "saved")).To(Succeed())
			Expect(checkRedis(ctx, "+OK\r\n", "SAVE")).To(Succeed())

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
			Expect(checkRedis(ctx, "$5\r\nsaved\r\n", "GET", key)).To(Succeed())
		})
	})
})

// checkRedis exchanges one RESP request and checks the exact response bytes.
func checkRedis(ctx context.Context, want string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}

	var request strings.Builder
	fmt.Fprintf(&request, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&request, "$%d\r\n%s\r\n", len(arg), arg)
	}
	if _, err := io.WriteString(conn, request.String()); err != nil {
		return err
	}

	reply := make([]byte, len(want))
	n, err := io.ReadFull(conn, reply)
	if err != nil {
		return fmt.Errorf("%s: expected %q, read %q: %w", args[0], want, reply[:n], err)
	}
	if string(reply) != want {
		return fmt.Errorf("%s: expected %q, got %q", args[0], want, reply)
	}
	return nil
}
