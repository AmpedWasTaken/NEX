package main

import "fmt"

const (
	steps uint64 = 300000000
	mod   uint64 = 1000000007
)

func main() {
	var h uint64
	for i := uint64(0); i < steps; i++ {
		h = (h*31 + i) % mod
	}
	fmt.Println(h)
}
