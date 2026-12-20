package main

import "fmt"

const steps uint64 = 500000000

func main() {
	x := uint64(88172645463325252)
	var acc uint64
	for s := uint64(0); s < steps; s++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		acc ^= x >> 11
	}
	fmt.Println(x)
	fmt.Println(acc)
}
