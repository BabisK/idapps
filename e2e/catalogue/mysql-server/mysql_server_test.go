package mysqlserver_test

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	"github.com/go-sql-driver/mysql"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const endpoint = "127.0.0.1:3306"

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "mysql-server")
}

var _ = Describe("mysql-server", Label("app:mysql-server"), Ordered, ContinueOnFailure, func() {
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
		db, err := sql.Open("mysql", "root:root@tcp("+endpoint+")/?timeout=2s&readTimeout=2s&writeTimeout=2s")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(db.Close)
		Eventually(func(ctx context.Context) error {
			return db.PingContext(ctx)
		}).WithContext(ctx).WithTimeout(90 * time.Second).WithPolling(250 * time.Millisecond).Should(Succeed())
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
			_, err := db.ExecContext(ctx, "CREATE DATABASE catalogue_behavior")
			Expect(err).NotTo(HaveOccurred())
			conn, err := db.Conn(ctx)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(conn.Close)

			_, err = conn.ExecContext(ctx, "CREATE TEMPORARY TABLE catalogue_behavior.catalogue_keys (id integer PRIMARY KEY, name varchar(64) NOT NULL)")
			Expect(err).NotTo(HaveOccurred())
			_, err = conn.ExecContext(ctx, "INSERT INTO catalogue_behavior.catalogue_keys VALUES (1, 'original')")
			Expect(err).NotTo(HaveOccurred())

			_, err = conn.ExecContext(ctx, "INSERT INTO catalogue_behavior.catalogue_keys VALUES (1, 'duplicate')")
			var violation *mysql.MySQLError
			Expect(errors.As(err, &violation)).To(BeTrue(), "expected a MySQL error, got %v", err)
			Expect(violation.Number).To(Equal(uint16(1062)))

			var name string
			Expect(conn.QueryRowContext(ctx, "SELECT name FROM catalogue_behavior.catalogue_keys WHERE id = 1").Scan(&name)).To(Succeed())
			Expect(name).To(Equal("original"))
		})
	})

	When("the service is stopped after a committed write", func() {
		It("closes its TCP endpoint and reads the committed row from a new container", func(ctx SpecContext) {
			db := connect(ctx)
			_, err := db.ExecContext(ctx, "CREATE DATABASE catalogue_e2e")
			Expect(err).NotTo(HaveOccurred())
			_, err = db.ExecContext(ctx, "CREATE TABLE catalogue_e2e.catalogue_restart (id integer PRIMARY KEY, name varchar(64) NOT NULL) ENGINE=InnoDB")
			Expect(err).NotTo(HaveOccurred())

			tx, err := db.BeginTx(ctx, nil)
			Expect(err).NotTo(HaveOccurred())
			defer tx.Rollback()
			_, err = tx.ExecContext(ctx, "INSERT INTO catalogue_e2e.catalogue_restart VALUES (9, 'survives restart')")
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

			removalCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			Expect(suite.WaitForAppContainersRemoved(removalCtx)).To(Succeed())

			invoke(ctx, "start", 30*time.Second)
			restarted := connect(ctx)
			var name string
			Expect(restarted.QueryRowContext(ctx, "SELECT name FROM catalogue_e2e.catalogue_restart WHERE id = 9").Scan(&name)).To(Succeed())
			Expect(name).To(Equal("survives restart"))
		})
	})
})
