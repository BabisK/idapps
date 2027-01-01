package mariadbserver_test

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	_ "github.com/go-sql-driver/mysql"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const endpoint = "127.0.0.1:3306"

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "mariadb-server")
}

var _ = Describe("mariadb-server", Label("app:mariadb-server"), Ordered, ContinueOnFailure, func() {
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
		It("returns committed rows and hides a rolled-back insert", func(ctx SpecContext) {
			db := connect(ctx)
			_, err := db.ExecContext(ctx, "CREATE DATABASE catalogue_transactions")
			Expect(err).NotTo(HaveOccurred())
			_, err = db.ExecContext(ctx, "CREATE TABLE catalogue_transactions.items (id integer PRIMARY KEY, name varchar(64) NOT NULL) ENGINE=InnoDB")
			Expect(err).NotTo(HaveOccurred())
			_, err = db.ExecContext(ctx, "INSERT INTO catalogue_transactions.items VALUES (1, 'committed')")
			Expect(err).NotTo(HaveOccurred())

			tx, err := db.BeginTx(ctx, nil)
			Expect(err).NotTo(HaveOccurred())
			defer tx.Rollback()
			_, err = tx.ExecContext(ctx, "INSERT INTO catalogue_transactions.items VALUES (2, 'rolled back')")
			Expect(err).NotTo(HaveOccurred())
			Expect(tx.Rollback()).To(Succeed())

			var name string
			Expect(db.QueryRowContext(ctx, "SELECT name FROM catalogue_transactions.items WHERE id = 1").Scan(&name)).To(Succeed())
			Expect(name).To(Equal("committed"))
			Expect(db.QueryRowContext(ctx, "SELECT name FROM catalogue_transactions.items WHERE id = 2").Scan(&name)).To(MatchError(sql.ErrNoRows))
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
