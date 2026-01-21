package main

import (
	"os"

	"github.com/cloudfinops/cloudfinops/cmd/cloudfinops/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
