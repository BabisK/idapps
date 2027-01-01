package mysql_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
	"github.com/go-sql-driver/mysql"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	fixtureImage = "docker.io/library/mysql:8.4.7@sha256:0426ec38c7a10aa45ba383887df7878f74ee70e2fd589c7b69207f3577901903"
	seedChecksum = "421a884b7ed3928ea869c62755279b2674d63988245a70726813cf164cdbbc62"
	database     = "catalogue_reference"
	optionsFile  = "mysql.cnf"
)

//go:embed seed.sql
var seedSQL []byte

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "mysql")
}

var _ = Describe("mysql", Label("app:mysql"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext
	var host, port string

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())

		var secret [48]byte
		_, err = rand.Read(secret[:])
		Expect(err).NotTo(HaveOccurred())
		password := hex.EncodeToString(secret[:24])
		rootPassword := hex.EncodeToString(secret[24:])

		fixture, err := suite.StartFixture(ctx, e2e.FixtureSpec{
			Name:  "mysql-command-db",
			Image: fixtureImage,
			Port:  "3306",
			Env: []string{
				"MYSQL_DATABASE=" + database,
				"MYSQL_USER=" + database,
				"MYSQL_PASSWORD=" + password,
				"MYSQL_ROOT_PASSWORD=" + rootPassword,
			},
			Timeout:       2 * time.Minute,
			Redact:        []string{password, rootPassword},
			SeedInputs:    map[string][]byte{"seed.sql": seedSQL},
			SeedChecksums: map[string]string{"seed.sql": seedChecksum},
			Seed: func(ctx context.Context, endpoint string, inputs map[string][]byte) error {
				db, err := openFixture(endpoint, password)
				if err != nil {
					return err
				}
				defer db.Close()
				if err := waitForSQL(ctx, db); err != nil {
					return err
				}
				_, err = db.ExecContext(ctx, string(inputs["seed.sql"]))
				return err
			},
			Ready: func(ctx context.Context, endpoint string) error {
				db, err := openFixture(endpoint, password)
				if err != nil {
					return err
				}
				defer db.Close()
				var count int
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM items").Scan(&count); err != nil {
					return err
				}
				if count != 2 {
					return fmt.Errorf("expected 2 seeded rows, got %d", count)
				}
				return nil
			},
		})
		Expect(err).NotTo(HaveOccurred())

		host, port, err = net.SplitHostPort(fixture.Endpoint)
		Expect(err).NotTo(HaveOccurred())
		// The candidate descriptor binds the isolated working directory at /mysql.
		options := "[client]\npassword=" + password + "\n"
		Expect(os.WriteFile(filepath.Join(suite.WorkDir, optionsFile), []byte(options), 0600)).To(Succeed())
	})

	When("SQL is supplied on stdin in batch mode", func() {
		runSQL := func(ctx SpecContext, query string) e2e.Process {
			GinkgoHelper()
			process, err := suite.Invoke(ctx, e2e.InvocationOptions{
				Args: []string{
					"--defaults-file=/mysql/" + optionsFile,
					"--protocol=TCP", "--host=" + host, "--port=" + port,
					"--user=" + database, "--database=" + database,
					"--batch", "--skip-column-names",
				},
				Stdin:   []byte(query),
				Timeout: 2 * time.Minute,
			})
			Expect(err).NotTo(HaveOccurred())
			return process
		}

		It("prints the ordered seeded rows and exits successfully", func(ctx SpecContext) {
			process := runSQL(ctx, "SELECT id, name FROM items ORDER BY id;\n")
			Expect(process.ExitCode).To(HaveValue(Equal(0)), "%s", process.Stderr)
			Expect(process.Stdout).To(Equal("1\tapple\n2\tpear\n"))
		})

		It("reports a missing table and exits before executing the next statement", func(ctx SpecContext) {
			process := runSQL(ctx, "SELECT * FROM absent;\nSELECT 'continued';\n")
			Expect(process.ExitCode).To(HaveValue(Equal(1)), "%s", process.Stderr)
			Expect(process.Stderr).To(ContainSubstring("ERROR 1146 (42S02)"))
			Expect(process.Stdout).To(BeEmpty())
		})
	})
})

func openFixture(endpoint, password string) (*sql.DB, error) {
	config := mysql.NewConfig()
	config.User = database
	config.Passwd = password
	config.Net = "tcp"
	config.Addr = endpoint
	config.DBName = database
	config.MultiStatements = true
	config.Timeout = 2 * time.Second
	config.ReadTimeout = 2 * time.Second
	config.WriteTimeout = 2 * time.Second
	return sql.Open("mysql", config.FormatDSN())
}

func waitForSQL(ctx context.Context, db *sql.DB) error {
	retry := time.NewTicker(250 * time.Millisecond)
	defer retry.Stop()
	for {
		err := db.PingContext(ctx)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for MySQL: %w (last probe: %v)", ctx.Err(), err)
		case <-retry.C:
		}
	}
}
