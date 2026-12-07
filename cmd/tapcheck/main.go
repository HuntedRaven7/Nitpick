// Command tapcheck verifies a Homebrew cask against release checksums.
package main

import (
	"fmt"
	"os"

	"github.com/HuntedRaven7/nitpick/internal/tapcheck"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: tapcheck <cask.rb> <checksums.txt>")
		os.Exit(2)
	}
	cask, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "tapcheck: read cask:", err)
		os.Exit(1)
	}
	checksums, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "tapcheck: read checksums:", err)
		os.Exit(1)
	}
	if err := tapcheck.Check(string(cask), string(checksums)); err != nil {
		fmt.Fprintln(os.Stderr, "tapcheck:", err)
		os.Exit(1)
	}
	fmt.Println("cask matches release checksums")
}
