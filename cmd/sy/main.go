// Command sy is the ShipYard command-line interface entry point.
package main

import (
	"context"
	"os"

	"github.com/wearemobi/shipyard/internal/cli"
)

func main() {
	os.Exit(cli.Execute(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
