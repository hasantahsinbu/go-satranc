// Command bookgen deterministically rebuilds internal/ai/book_default.bin from
// ai.DefaultBookLines(). It is a development tool and is never executed at
// application runtime.
package main

import (
	"flag"
	"fmt"
	"os"

	"go-satranc/internal/ai"
)

func main() {
	out := flag.String("out", "internal/ai/book_default.bin", "output Polyglot book path")
	flag.Parse()

	data, err := ai.BuildDefaultBook()
	if err != nil {
		fmt.Fprintln(os.Stderr, "bookgen:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "bookgen:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "bookgen: wrote %d entries (%d bytes) to %s\n", len(data)/16, len(data), *out)
}
