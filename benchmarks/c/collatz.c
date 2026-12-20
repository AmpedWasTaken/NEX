#include <stdint.h>
#include <stdio.h>

#define LIMIT 3000000ULL

int main(void) {
    uint64_t best = 0, best_steps = 0;
    for (uint64_t start = 1; start < LIMIT; start++) {
        uint64_t n = start, steps = 0;
        while (n != 1) {
            if (n % 2 == 0) n = n / 2;
            else n = 3 * n + 1;
            steps += 1;
        }
        if (steps > best_steps) {
            best = start;
            best_steps = steps;
        }
    }
    printf("%llu\n%llu\n", (unsigned long long)best, (unsigned long long)best_steps);
    return 0;
}
