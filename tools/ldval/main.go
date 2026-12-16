// Command ldval encodes a value for -ldflags -X (see scrape.EncodeLD):
//
//	go run ./tools/ldval VALUE
package main

import (
	"fmt"
	"os"

	"github.com/lucasmb/pufflauncher/internal/scrape"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: ldval VALUE")
		os.Exit(2)
	}
	fmt.Println(scrape.EncodeLD(os.Args[1]))
}
