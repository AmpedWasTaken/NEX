package main

import "fmt"

const terms int64 = 400000000

func main() {
	sum, sign := 0.0, 1.0
	for k := int64(0); k < terms; k++ {
		sum += sign / (2.0*float64(k) + 1.0)
		sign = -sign
	}
	fmt.Println(int64(sum * 4.0 * 1000000000000.0))
}
