package main

import (
	"fmt"
	"os"

	"net-copy/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ncp:", err)
		os.Exit(1)
	}
}
