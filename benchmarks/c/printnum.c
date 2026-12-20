#include <stdint.h>
#include <stdio.h>

#define LINES 3000000ULL
#define MOD 1000000007ULL

int main(void) {
    uint64_t h = 0;
    for (uint64_t i = 0; i < LINES; i++) {
        h = (h * 31 + i) % MOD;
        printf("%llu\n", (unsigned long long)h);
    }
    return 0;
}
