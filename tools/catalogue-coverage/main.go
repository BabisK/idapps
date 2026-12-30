// Command catalogue-coverage checks structural app-suite coverage offline.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/eumorphon/idapps/internal/e2e"
)

func main() {
	root := flag.String("root", ".", "checkout root")
	timeout := flag.Duration("timeout", 2*time.Minute, "timeout per subprocess")
	flag.Parse()
	coverage, err := e2e.CheckCatalogueCoverage(context.Background(), *root, *timeout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, c := range coverage {
		fmt.Printf("%s %s (%d scenarios; structural discovery)\n", c.App, c.Package, len(c.Scenarios))
	}
}
