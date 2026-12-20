#include <stdint.h>
#include <stdio.h>

#define TERMS 400000000LL

int main(void) {
    double sum = 0.0, sign = 1.0;
    for (int64_t k = 0; k < TERMS; k++) {
        sum += sign / (2.0 * (double)k + 1.0);
        sign = -sign;
    }
    printf("%lld\n", (long long)(sum * 4.0 * 1000000000000.0));
    return 0;
}
