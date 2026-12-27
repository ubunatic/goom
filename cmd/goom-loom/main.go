// Command goom-loom runs package engine on its own.
package main

import (
	"fmt"
	"os"

	"github.com/ubunatic/goom/engine"
)

func main() {
	if err := engine.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "goom-loom:", err)
		os.Exit(1)
	}
}
