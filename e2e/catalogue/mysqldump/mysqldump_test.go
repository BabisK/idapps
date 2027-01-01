package mysqldump_test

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
	seedChecksum = "27e96cd8aa70a6a9c94fc827bb6d989870f7c95f35ee37eb957d4ea606a237d3"
	database     = "catalogue_dump"
	optionsFile  = "mysqldump.cnf"
)

//go:embed seed.sql
var seedSQL []byte

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "mysqldump")
}

var _ = Describe("mysqldump", Label("app:mysqldump"), Ordered, ContinueOnFailure, func() {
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
			Name:  "mysqldump-db",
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
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inventory").Scan(&count); err != nil {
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

	When("dumping a table from the seeded database", func() {
		runDump := func(ctx SpecContext, table string) e2e.Process {
			GinkgoHelper()
			process, err := suite.Invoke(ctx, e2e.InvocationOptions{
				Args: []string{
					"--defaults-file=/mysql/" + optionsFile,
					"--protocol=TCP", "--host=" + host, "--port=" + port,
					"--user=" + database, "--single-transaction",
					"--no-tablespaces", "--set-gtid-purged=OFF",
					"--skip-extended-insert", database, table,
				},
				Timeout: 2 * time.Minute,
			})
			Expect(err).NotTo(HaveOccurred())
			return process
		}

		It("writes the table definition and the seeded rows as SQL", func(ctx SpecContext) {
			process := runDump(ctx, "inventory")
			Expect(process.ExitCode).To(HaveValue(Equal(0)), "%s", process.Stderr)
			Expect(process.Stdout).To(ContainSubstring("CREATE TABLE `inventory` ("))
			Expect(process.Stdout).To(ContainSubstring("INSERT INTO `inventory` VALUES (17,'brass compass');"))
			Expect(process.Stdout).To(ContainSubstring("INSERT INTO `inventory` VALUES (24,'linen map');"))
		})

		It("reports a missing table and exits with a dump error", func(ctx SpecContext) {
			process := runDump(ctx, "absent")
			Expect(process.ExitCode).To(HaveValue(Equal(6)), "%s", process.Stderr)
			Expect(process.Stderr).To(ContainSubstring(`Couldn't find table: "absent"`))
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
