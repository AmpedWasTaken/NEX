package main

import "fmt"

const n uint32 = 3000

func gcd(a, b uint32) uint32 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func main() {
	var sum uint64
	for i := uint32(1); i <= n; i++ {
		for j := uint32(1); j <= n; j++ {
			sum += uint64(gcd(i, j))
		}
	}
	fmt.Println(sum)
}
