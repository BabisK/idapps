package psql_test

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
	_ "github.com/lib/pq"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	fixtureImage = "docker.io/library/postgres:17.6-alpine3.22@sha256:ef257d85f76e48da1c64832459b59fcaba1a4dac97bf5d7450c77753542eee94"
	seedChecksum = "d3805b0f94df271b921aa43a2a8a4d23c113ae5cd3063a10109e9f8bfc2213db"
	database     = "catalogue_reference"
	passfile     = "psql.pgpass"
)

//go:embed seed.sql
var seedSQL []byte

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "psql")
}

var _ = Describe("psql", Label("app:psql"), Ordered, ContinueOnFailure, func() {
	var suite *e2e.SuiteContext
	var connection string

	BeforeAll(func(ctx SpecContext) {
		var err error
		suite, err = e2e.CurrentSuite()
		Expect(err).NotTo(HaveOccurred())

		var secret [24]byte
		_, err = rand.Read(secret[:])
		Expect(err).NotTo(HaveOccurred())
		password := hex.EncodeToString(secret[:])

		fixture, err := suite.StartFixture(ctx, e2e.FixtureSpec{
			Name:  "psql-postgresql",
			Image: fixtureImage,
			Port:  "5432",
			Env: []string{
				"POSTGRES_USER=" + database,
				"POSTGRES_DB=" + database,
				"POSTGRES_PASSWORD=" + password,
			},
			Timeout:       2 * time.Minute,
			Redact:        []string{password},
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
				if err := db.QueryRowContext(ctx, "SELECT count(*) FROM reference.items").Scan(&count); err != nil {
					return err
				}
				if count != 2 {
					return fmt.Errorf("expected 2 seeded rows, got %d", count)
				}
				return nil
			},
		})
		Expect(err).NotTo(HaveOccurred())

		host, port, err := net.SplitHostPort(fixture.Endpoint)
		Expect(err).NotTo(HaveOccurred())
		// The descriptor binds the isolated working directory at /postgres.
		credentials := fmt.Sprintf("%s:%s:%s:%s:%s\n", host, port, database, database, password)
		Expect(os.WriteFile(filepath.Join(suite.WorkDir, passfile), []byte(credentials), 0600)).To(Succeed())
		connection = fmt.Sprintf("host=%s port=%s user=%s dbname=%s sslmode=disable passfile=/postgres/%s",
			host, port, database, database, passfile)
	})

	When("SQL is supplied on stdin with error-stop enabled", func() {
		runSQL := func(ctx SpecContext, query string) e2e.Process {
			process, err := suite.Invoke(ctx, e2e.InvocationOptions{
				Args:    []string{"-X", "-w", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-d", connection, "-f", "-"},
				Stdin:   []byte(query),
				Timeout: 20 * time.Second,
			})
			Expect(err).NotTo(HaveOccurred())
			return process
		}

		It("prints the exact ordered rows and exits successfully", func(ctx SpecContext) {
			process := runSQL(ctx, "SELECT id, name FROM reference.items ORDER BY id;\n")
			Expect(process.ExitCode).To(HaveValue(Equal(0)))
			Expect(process.Stdout).To(Equal("1|apple\n2|pear\n"))
		})

		It("reports a missing relation and stops before the next statement", func(ctx SpecContext) {
			process := runSQL(ctx, "SELECT * FROM reference.absent;\nSELECT 'continued';\n")
			Expect(process.ExitCode).To(HaveValue(Equal(3)))
			Expect(process.Stdout).To(BeEmpty())
			Expect(process.Stderr).To(ContainSubstring(`relation "reference.absent" does not exist`))
		})
	})
})

func openFixture(endpoint, password string) (*sql.DB, error) {
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil {
		return nil, err
	}
	return sql.Open("postgres", fmt.Sprintf("host=%s port=%s user=%s dbname=%s password=%s sslmode=disable connect_timeout=2",
		host, port, database, database, password))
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
			return fmt.Errorf("waiting for PostgreSQL: %w (last probe: %v)", ctx.Err(), err)
		case <-retry.C:
		}
	}
}
