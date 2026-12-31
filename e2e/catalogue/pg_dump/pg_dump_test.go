package pg_dump_test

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
	fixtureImage = "docker.io/library/postgres:15.14-alpine3.22@sha256:64583b3cb4f2010277bdd9749456de78e5c36f8956466ba14b0b96922e510950"
	seedChecksum = "cbf7f7958e6bd5a4e185cafab932bd35d612857f2daea0bf9ce1c8397511bce7"
	database     = "catalogue_backup"
	passfile     = "pg_dump.pgpass"
)

//go:embed seed.sql
var seedSQL []byte

func TestCatalogueE2E(t *testing.T) {
	e2e.RunCatalogueSuite(t, "pg_dump")
}

var _ = Describe("pg_dump", Label("app:pg_dump"), Ordered, ContinueOnFailure, func() {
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
			Name:  "pg_dump-postgresql",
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
				if err := db.QueryRowContext(ctx, "SELECT count(*) FROM backup.items").Scan(&count); err != nil {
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

	When("dumping the seeded PostgreSQL database", func() {
		runDump := func(ctx SpecContext, args ...string) e2e.Process {
			process, err := suite.Invoke(ctx, e2e.InvocationOptions{
				Args:    append([]string{"--no-password", "--dbname", connection}, args...),
				Timeout: 20 * time.Second,
			})
			Expect(err).NotTo(HaveOccurred())
			return process
		}

		It("writes the table definition and both seeded rows to stdout", func(ctx SpecContext) {
			process := runDump(ctx, "--format=plain", "--inserts")
			Expect(process.ExitCode).To(HaveValue(Equal(0)))
			Expect(process.Stdout).To(ContainSubstring("CREATE TABLE backup.items"))
			Expect(process.Stdout).To(ContainSubstring("INSERT INTO backup.items VALUES (10, 'copper');"))
			Expect(process.Stdout).To(ContainSubstring("INSERT INTO backup.items VALUES (20, 'silver');"))
		})

		It("returns an error when the requested table does not exist", func(ctx SpecContext) {
			process := runDump(ctx, "--table=backup.absent")
			Expect(process.ExitCode).To(HaveValue(Equal(1)))
			Expect(process.Stdout).To(BeEmpty())
			Expect(process.Stderr).To(ContainSubstring("no matching tables were found"))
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
