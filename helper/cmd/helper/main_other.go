//go:build !windows

package main

import (
	"fmt"
	"os"

	"phylactory/internal/helper"
)

// On Linux this runs the helper in the foreground (used for testing).
func main() {
	s := newServer(func() { os.Exit(0) })
	l, err := s.Listen()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	fmt.Printf("Phylactory Helper %s on port %d\n", Version, helper.Port)
	if tl, err := helper.ListenTables(); err == nil {
		go s.ServeTables(tl)
	}
	fmt.Println(s.Serve(l))
}
