package main

import (
	"os"

	"github.com/eumorphon/idapps/cmd"
	buildversion "github.com/eumorphon/idapps/internal/version"
)

var version string

func main() { os.Exit(cmd.Execute(buildversion.Current(version), os.Args)) }
