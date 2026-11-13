package e2e

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"testing"
)

func TestSuite(t *testing.T) { RegisterFailHandler(Fail); RunSpecs(t, "E2E contract suite") }
