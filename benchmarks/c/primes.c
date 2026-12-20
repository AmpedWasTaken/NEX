#include <stdint.h>
#include <stdio.h>

#define LIMIT 2000000u

static int is_prime(uint32_t n) {
    if (n % 2 == 0) return n == 2;
    for (uint32_t d = 3; d * d <= n; d += 2) {
        if (n % d == 0) return 0;
    }
    return n > 1;
}

int main(void) {
    uint32_t count = 0;
    for (uint32_t n = 2; n < LIMIT; n++) {
        if (is_prime(n)) count += 1;
    }
    printf("%u\n", count);
    return 0;
}
