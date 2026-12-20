package main

import "fmt"

const limit uint32 = 2000000

func isPrime(n uint32) bool {
	if n%2 == 0 {
		return n == 2
	}
	for d := uint32(3); d*d <= n; d += 2 {
		if n%d == 0 {
			return false
		}
	}
	return n > 1
}

func main() {
	var count uint32
	for n := uint32(2); n < limit; n++ {
		if isPrime(n) {
			count++
		}
	}
	fmt.Println(count)
}
