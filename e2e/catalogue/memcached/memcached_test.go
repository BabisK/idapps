package memcached_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const endpoint = "127.0.0.1:11211"

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "memcached")
}

var _ = Describe("memcached", Label("app:memcached"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext

	invoke := func(ctx context.Context, verb string, timeout time.Duration) {
		GinkgoHelper()
		result, err := suite.Invoke(ctx, e2e.InvocationOptions{Args: []string{verb}, Timeout: timeout})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.ExitCode).To(HaveValue(Equal(0)), "%s: %s", verb, result.Stderr)
	}

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())
		invoke(ctx, "start", 2*time.Minute)
		Eventually(checkReply).WithContext(ctx).
			WithArguments("get catalogue:readiness\r\n", []string{"END\r\n"}).
			WithTimeout(30 * time.Second).WithPolling(250 * time.Millisecond).Should(Succeed())
	})

	When("a client uses the published TCP endpoint", func() {
		It("stores a value and retrieves it with its flags", func(ctx SpecContext) {
			Expect(checkReply(ctx, "set catalogue:proof 42 0 11\r\nhello cache\r\n",
				[]string{"STORED\r\n"})).To(Succeed())
			Expect(checkReply(ctx, "get catalogue:proof\r\n",
				[]string{"VALUE catalogue:proof 42 11\r\n", "hello cache\r\n", "END\r\n"})).To(Succeed())
		})
	})

	When("the launcher stops the service", func() {
		It("removes the container and closes the published endpoint", func(ctx SpecContext) {
			invoke(ctx, "stop", 30*time.Second)
			removalCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			Expect(suite.WaitForAppContainersRemoved(removalCtx)).To(Succeed())
			Eventually(func(ctx context.Context) error {
				conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", endpoint)
				if err != nil {
					return err
				}
				return conn.Close()
			}).WithContext(ctx).WithTimeout(15 * time.Second).WithPolling(250 * time.Millisecond).
				Should(MatchError(syscall.ECONNREFUSED))
		})
	})
})

func checkReply(ctx context.Context, request string, wantLines []string) error {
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
	if _, err := io.WriteString(conn, request); err != nil {
		return err
	}
	reader := bufio.NewReader(conn)
	for _, want := range wantLines {
		got, err := reader.ReadString('\n')
		if err != nil {
			return fmt.Errorf("read memcached reply line (got %q): %w", got, err)
		}
		if got != want {
			return fmt.Errorf("memcached replied %q, want %q", got, want)
		}
	}
	return nil
}
