package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	"github.com/lib/pq"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const endpoint = "127.0.0.1:5432"

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "postgres")
}

var _ = Describe("postgres", Label("app:postgres"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext

	invoke := func(ctx SpecContext, verb string, timeout time.Duration) {
		GinkgoHelper()
		result, err := suite.Invoke(ctx, e2e.InvocationOptions{
			Args: []string{verb}, Timeout: timeout,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.ExitCode).To(HaveValue(Equal(0)), "%s: %s", verb, result.Stderr)
	}

	connect := func(ctx SpecContext) *sql.DB {
		GinkgoHelper()
		// Match the unchanged service descriptor and use its published TCP port.
		db, err := sql.Open("postgres", "host=127.0.0.1 port=5432 dbname=postgres user=postgres password=postgres sslmode=disable connect_timeout=2")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(db.Close)
		Eventually(func(ctx context.Context) error {
			return db.PingContext(ctx)
		}).WithContext(ctx).WithTimeout(45 * time.Second).WithPolling(250 * time.Millisecond).Should(Succeed())
		return db
	}

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())
		invoke(ctx, "start", 2*time.Minute)
	})

	When("an SQL client connects to the published service", func() {
		It("enforces a primary key and preserves the original row on conflict", func(ctx SpecContext) {
			db := connect(ctx)
			tx, err := db.BeginTx(ctx, nil)
			Expect(err).NotTo(HaveOccurred())
			defer tx.Rollback()

			_, err = tx.ExecContext(ctx, "CREATE TEMP TABLE catalogue_keys (id integer PRIMARY KEY, name text NOT NULL)")
			Expect(err).NotTo(HaveOccurred())
			_, err = tx.ExecContext(ctx, "INSERT INTO catalogue_keys VALUES (1, 'original')")
			Expect(err).NotTo(HaveOccurred())
			_, err = tx.ExecContext(ctx, "SAVEPOINT before_duplicate")
			Expect(err).NotTo(HaveOccurred())

			_, err = tx.ExecContext(ctx, "INSERT INTO catalogue_keys VALUES (1, 'duplicate')")
			var violation *pq.Error
			Expect(errors.As(err, &violation)).To(BeTrue(), "expected a PostgreSQL error, got %v", err)
			Expect(string(violation.Code)).To(Equal("23505"))
			_, err = tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT before_duplicate")
			Expect(err).NotTo(HaveOccurred())

			var name string
			Expect(tx.QueryRowContext(ctx, "SELECT name FROM catalogue_keys WHERE id = 1").Scan(&name)).To(Succeed())
			Expect(name).To(Equal("original"))
		})
	})

	When("the service is stopped after a committed write", func() {
		It("closes its TCP endpoint and reads the committed row after restart", func(ctx SpecContext) {
			db := connect(ctx)
			tx, err := db.BeginTx(ctx, nil)
			Expect(err).NotTo(HaveOccurred())
			defer tx.Rollback()
			_, err = tx.ExecContext(ctx, "CREATE TABLE catalogue_restart (id integer PRIMARY KEY, name text NOT NULL)")
			Expect(err).NotTo(HaveOccurred())
			_, err = tx.ExecContext(ctx, "INSERT INTO catalogue_restart VALUES (9, 'survives restart')")
			Expect(err).NotTo(HaveOccurred())
			Expect(tx.Commit()).To(Succeed())

			invoke(ctx, "stop", 30*time.Second)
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
			restarted := connect(ctx)
			var name string
			Expect(restarted.QueryRowContext(ctx, "SELECT name FROM catalogue_restart WHERE id = 9").Scan(&name)).To(Succeed())
			Expect(name).To(Equal("survives restart"))
		})
	})
})
