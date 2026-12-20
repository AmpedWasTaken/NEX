package main

import (
	"bufio"
	"os"
	"strconv"
)

const (
	lines uint64 = 3000000
	mod   uint64 = 1000000007
)

func main() {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	var h uint64
	buf := make([]byte, 0, 24)
	for i := uint64(0); i < lines; i++ {
		h = (h*31 + i) % mod
		buf = strconv.AppendUint(buf[:0], h, 10)
		buf = append(buf, '\n')
		w.Write(buf)
	}
}
