#include <stdint.h>
#include <stdio.h>

#define SIZE 1200
#define MAX_ITER 500

int main(void) {
    double size = (double)SIZE;
    int64_t inside = 0, total = 0;
    for (int64_t py = 0; py < SIZE; py++) {
        double ci = (double)py * 2.5 / size - 1.25;
        for (int64_t px = 0; px < SIZE; px++) {
            double cr = (double)px * 2.5 / size - 2.0;
            double zr = 0.0, zi = 0.0;
            int64_t i = 0;
            while (i < MAX_ITER && zr * zr + zi * zi <= 4.0) {
                double t = zr * zr - zi * zi + cr;
                zi = 2.0 * zr * zi + ci;
                zr = t;
                i += 1;
            }
            total += i;
            if (i == MAX_ITER) inside += 1;
        }
    }
    printf("%lld\n%lld\n", (long long)inside, (long long)total);
    return 0;
}
