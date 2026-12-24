//go:build !(desktop && (windows || (linux && cgo)))

package main

import (
	"fmt"
	"os"
)

func runDesktop(_ string) error {
	// Per AGENTS.md, never log PHI to stdout/stderr.
	fmt.Fprintf(os.Stdout, "Edda (edda-expediente) %s — compilacion sin GUI (usa -tags desktop con CGO_ENABLED=1 en Linux o Windows para abrir la ventana Wails v3)\n", Version)
	return nil
}
