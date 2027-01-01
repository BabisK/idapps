package rediscli_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const fixtureImage = "docker.io/library/redis:7.4.2-alpine@sha256:02419de7eddf55aa5bcf49efb74e88fa8d931b4d77c07eff8a6b2144472b6952"

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "redis-cli")
}

var _ = Describe("redis-cli", Label("app:redis-cli"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext
	var host, port string

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())

		fixture, err := suite.StartFixture(ctx, e2e.FixtureSpec{
			Name:    "redis-cli-server",
			Image:   fixtureImage,
			Port:    "6379",
			Command: []string{"redis-server", "--save", "", "--appendonly", "no", "--protected-mode", "no"},
			Timeout: 2 * time.Minute,
			Ready:   waitForRedis,
		})
		Expect(err).NotTo(HaveOccurred())
		host, port, err = net.SplitHostPort(fixture.Endpoint)
		Expect(err).NotTo(HaveOccurred())
	})

	invoke := func(ctx SpecContext, args ...string) e2e.Process {
		GinkgoHelper()
		result, err := suite.Invoke(ctx, e2e.InvocationOptions{
			Args:    append([]string{"-h", host, "-p", port, "--raw", "-e"}, args...),
			Timeout: 30 * time.Second,
		})
		Expect(err).NotTo(HaveOccurred())
		return result
	}

	expectReply := func(ctx SpecContext, want string, args ...string) {
		GinkgoHelper()
		result := invoke(ctx, args...)
		Expect(result.ExitCode).To(HaveValue(Equal(0)), "%s: %s", args[0], result.Stderr)
		Expect(result.Stdout).To(Equal(want))
	}

	When("separate launcher invocations target the same Redis server", func() {
		It("writes, reads and deletes a value", func(ctx SpecContext) {
			const key = "catalogue:round-trip"
			expectReply(ctx, "OK\n", "SET", key, "hello redis")
			expectReply(ctx, "hello redis\n", "GET", key)
			expectReply(ctx, "1\n", "DEL", key)
			expectReply(ctx, "0\n", "EXISTS", key)
		})
	})

	When("Redis rejects an operation in error-exit mode", func() {
		It("returns status 1 and reports the error without changing the value", func(ctx SpecContext) {
			const key = "catalogue:non-integer"
			expectReply(ctx, "OK\n", "SET", key, "text")
			result := invoke(ctx, "INCR", key)
			Expect(result.ExitCode).To(HaveValue(Equal(1)))
			Expect(result.Stdout).To(BeEmpty())
			Expect(result.Stderr).To(ContainSubstring("ERR value is not an integer or out of range"))
			expectReply(ctx, "text\n", "GET", key)
		})
	})
})

func waitForRedis(ctx context.Context, endpoint string) error {
	retry := time.NewTicker(250 * time.Millisecond)
	defer retry.Stop()
	for {
		err := pingRedis(ctx, endpoint)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for Redis PONG: %w (last probe: %v)", ctx.Err(), err)
		case <-retry.C:
		}
	}
}

func pingRedis(ctx context.Context, endpoint string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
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
	if _, err := io.WriteString(conn, "*1\r\n$4\r\nPING\r\n"); err != nil {
		return err
	}
	const want = "+PONG\r\n"
	var reply [len(want)]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return err
	}
	if string(reply[:]) != want {
		return fmt.Errorf("unexpected Redis PING response %q", reply[:])
	}
	return nil
}
