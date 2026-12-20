package main

import "fmt"

const (
	size    int64 = 1200
	maxIter int64 = 500
)

func main() {
	sizeF := float64(size)
	var inside, total int64
	for py := int64(0); py < size; py++ {
		ci := float64(py)*2.5/sizeF - 1.25
		for px := int64(0); px < size; px++ {
			cr := float64(px)*2.5/sizeF - 2.0
			zr, zi := 0.0, 0.0
			var i int64
			for i < maxIter && zr*zr+zi*zi <= 4.0 {
				t := zr*zr - zi*zi + cr
				zi = 2.0*zr*zi + ci
				zr = t
				i++
			}
			total += i
			if i == maxIter {
				inside++
			}
		}
	}
	fmt.Println(inside)
	fmt.Println(total)
}
