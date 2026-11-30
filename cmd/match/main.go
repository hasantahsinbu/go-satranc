// Command match runs a deterministic, dependency-free engine-vs-engine match
// or a guarded parameter sweep over approved ai.Profile knobs.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"go-satranc/internal/ai"
)

func main() {
	games := flag.Int("games", 2, "number of games (balanced colours)")
	help := flag.Bool("help", false, "print usage")
	commit := flag.String("commit", "", "commit hash recorded in a sweep report")
	knobsFlag := flag.String("knobs", "", "comma separated approved knobs, e.g. LMRMinMove=2,NullReduction=1")
	flag.Parse()
	if *help {
		fmt.Fprintln(os.Stdout, "usage: match [--games N] [--knobs name=value,...] [--commit HASH]")
		return
	}
	if *knobsFlag != "" {
		knobs := map[string]int{}
		for _, pair := range strings.Split(*knobsFlag, ",") {
			parts := strings.SplitN(strings.TrimSpace(pair), "=", 2)
			if len(parts) != 2 {
				fmt.Fprintln(os.Stderr, "invalid knob:", pair)
				os.Exit(2)
			}
			value, err := strconv.Atoi(parts[1])
			if err != nil {
				fmt.Fprintln(os.Stderr, "invalid knob value:", pair)
				os.Exit(2)
			}
			knobs[parts[0]] = value
		}
		record, err := ai.RunSweep(ai.Easy, knobs, *games, *commit)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Println(record.Result.String())
		fmt.Printf("seed=%d corpus=%s knobs=%v sampleOK=%v\n", record.Seed, record.CorpusHash[:16], record.Knobs, record.SampleOK)
		if !record.SampleOK {
			fmt.Println("insufficient sample: declare at least 10 games before drawing strength conclusions")
		}
		return
	}
	result := ai.RunMatch(ai.Easy, ai.Medium, *games)
	fmt.Println(result.String())
	if *games < 10 {
		fmt.Println("insufficient sample: declare at least 10 games before drawing strength conclusions")
	}
}
