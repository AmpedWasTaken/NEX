package main

import "fmt"

const limit uint64 = 3000000

func main() {
	var best, bestSteps uint64
	for start := uint64(1); start < limit; start++ {
		n := start
		var steps uint64
		for n != 1 {
			if n%2 == 0 {
				n = n / 2
			} else {
				n = 3*n + 1
			}
			steps++
		}
		if steps > bestSteps {
			best = start
			bestSteps = steps
		}
	}
	fmt.Println(best)
	fmt.Println(bestSteps)
}
