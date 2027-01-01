package nats_server_test

import (
	"bufio"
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

const endpoint = "127.0.0.1:4222"

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "nats-server")
}

var _ = Describe("nats-server", Label("app:nats-server"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext

	invoke := func(ctx SpecContext, verb string, timeout time.Duration) {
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
	})

	When("two clients connect to the published endpoint", func() {
		It("delivers the published payload to the subscribed client", func(ctx SpecContext) {
			Eventually(func(ctx context.Context) error {
				return exchange(ctx, "", "PONG\r\n")
			}).WithContext(ctx).WithTimeout(30 * time.Second).WithPolling(250 * time.Millisecond).Should(Succeed())

			subscriber, reader, err := connect(ctx)
			Expect(err).NotTo(HaveOccurred())
			defer subscriber.Close()

			_, err = io.WriteString(subscriber, "SUB catalogue.proof 1\r\nPING\r\n")
			Expect(err).NotTo(HaveOccurred())
			// PONG confirms the server processed SUB before the other client publishes.
			Expect(readLine(reader, "PONG\r\n")).To(Succeed())

			Expect(exchange(ctx, "PUB catalogue.proof 11\r\nhello nats!\r\n", "PONG\r\n")).To(Succeed())
			Expect(readLine(reader, "MSG catalogue.proof 1 11\r\n")).To(Succeed())
			Expect(readLine(reader, "hello nats!\r\n")).To(Succeed())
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

func connect(ctx context.Context) (net.Conn, *bufio.Reader, error) {
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return nil, nil, err
	}
	reader := bufio.NewReader(conn)
	err = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err == nil {
		// Read the greeting before sending the Core NATS CONNECT command.
		var greeting string
		greeting, err = reader.ReadString('\n')
		if err == nil && !strings.HasPrefix(greeting, "INFO ") {
			err = fmt.Errorf("expected NATS INFO greeting, got %q", greeting)
		}
	}
	if err == nil {
		_, err = io.WriteString(conn, "CONNECT {\"verbose\":false}\r\n")
	}
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	return conn, reader, nil
}

func exchange(ctx context.Context, command, reply string) error {
	conn, reader, err := connect(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, command+"PING\r\n"); err != nil {
		return err
	}
	return readLine(reader, reply)
}

func readLine(reader *bufio.Reader, want string) error {
	got, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read NATS reply (got %q): %w", got, err)
	}
	if got != want {
		return fmt.Errorf("NATS replied %q, want %q", got, want)
	}
	return nil
}
