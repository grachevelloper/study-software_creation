// coverage enforces the application coverage threshold; command entry points are excluded.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	file := flag.String("file", "coverage.out", "Go coverage profile")
	minimum := flag.Float64("min", 70, "minimum percentage")
	flag.Parse()
	f, err := os.Open(*file)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	var total, covered int
	type block struct {
		statements int
		hit        bool
	}
	blocks := map[string]block{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		parts := strings.Fields(s.Text())
		if len(parts) != 3 || strings.Contains(parts[0], "/cmd/") || strings.Contains(parts[0], "/main.go:") {
			continue
		}
		statements, e1 := strconv.Atoi(parts[1])
		count, e2 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil {
			fmt.Fprintln(os.Stderr, "invalid coverage profile")
			os.Exit(1)
		}
		previous := blocks[parts[0]]
		blocks[parts[0]] = block{statements, previous.hit || count > 0}
	}
	if err = s.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	percent := 0.0
	for _, b := range blocks {
		total += b.statements
		if b.hit {
			covered += b.statements
		}
	}
	if total > 0 {
		percent = 100 * float64(covered) / float64(total)
	}
	fmt.Printf("Application coverage: %.1f%% (%d/%d statements), minimum %.1f%%\n", percent, covered, total, *minimum)
	if percent < *minimum {
		os.Exit(1)
	}
}
