#include <stdint.h>
#include <stdio.h>

#define N 3000u

static uint32_t gcd(uint32_t a, uint32_t b) {
    while (b != 0) {
        uint32_t t = b;
        b = a % b;
        a = t;
    }
    return a;
}

int main(void) {
    uint64_t sum = 0;
    for (uint32_t i = 1; i <= N; i++) {
        for (uint32_t j = 1; j <= N; j++) {
            sum += (uint64_t)gcd(i, j);
        }
    }
    printf("%llu\n", (unsigned long long)sum);
    return 0;
}
