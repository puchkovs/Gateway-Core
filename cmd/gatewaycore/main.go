package main

import (
	"github.com/puchkovs/gateway-core/internal/cli"
	"os"
)

func main() { os.Exit(cli.Run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr)) }
