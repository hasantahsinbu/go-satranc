// Command match runs a deterministic, dependency-free engine-vs-engine match.
package main

import (
	"flag"
	"fmt"
	"os"

	"go-satranc/internal/ai"
)

func main() {
	games := flag.Int("games", 2, "number of games (balanced colours)")
	help := flag.Bool("help", false, "print usage")
	flag.Parse()
	if *help {
		fmt.Fprintln(os.Stdout, "usage: match [--games N]")
		return
	}
	result := ai.RunMatch(ai.Easy, ai.Medium, *games)
	fmt.Println(result.String())
	if *games < 10 {
		fmt.Println("insufficient sample: declare at least 10 games before drawing strength conclusions")
	}
}
