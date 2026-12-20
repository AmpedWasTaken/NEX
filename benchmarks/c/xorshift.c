#include <stdint.h>
#include <stdio.h>

#define STEPS 500000000ULL

int main(void) {
    uint64_t x = 88172645463325252ULL, acc = 0;
    for (uint64_t s = 0; s < STEPS; s++) {
        x ^= x << 13;
        x ^= x >> 7;
        x ^= x << 17;
        acc ^= x >> 11;
    }
    printf("%llu\n%llu\n", (unsigned long long)x, (unsigned long long)acc);
    return 0;
}
