/*
 * NEX runtime, version 0.1.
 *
 * The runtime is deliberately small: program startup, panics, and console
 * output for the built-in print functions. It uses only the C standard
 * library. Its ABI with generated code is internal and may change between
 * compiler versions; see docs/compiler/backend.md.
 *
 * Output is written to stdout through stdio buffering and flushed at exit
 * and before a panic message is written to stderr.
 */
#include <inttypes.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#if defined(_WIN32)
#include <fcntl.h>
#include <io.h>
#endif

/* Exit status of a program that panics. */
#define NEX_PANIC_EXIT 101

void nex_user_main(void);

void nex_print_str(const char *p, int64_t n) {
    if (n > 0) fwrite(p, 1, (size_t)n, stdout);
}

void nex_print_i64(int64_t v) { printf("%" PRId64, v); }

void nex_print_u64(uint64_t v) { printf("%" PRIu64, v); }

void nex_print_bool(int32_t v) { fputs(v ? "true" : "false", stdout); }

void nex_print_char(uint32_t c) {
    char buf[4];
    int n;
    if (c < 0x80) {
        buf[0] = (char)c;
        n = 1;
    } else if (c < 0x800) {
        buf[0] = (char)(0xC0 | (c >> 6));
        buf[1] = (char)(0x80 | (c & 0x3F));
        n = 2;
    } else if (c < 0x10000) {
        buf[0] = (char)(0xE0 | (c >> 12));
        buf[1] = (char)(0x80 | ((c >> 6) & 0x3F));
        buf[2] = (char)(0x80 | (c & 0x3F));
        n = 3;
    } else {
        buf[0] = (char)(0xF0 | (c >> 18));
        buf[1] = (char)(0x80 | ((c >> 12) & 0x3F));
        buf[2] = (char)(0x80 | ((c >> 6) & 0x3F));
        buf[3] = (char)(0x80 | (c & 0x3F));
        n = 4;
    }
    fwrite(buf, 1, (size_t)n, stdout);
}

/*
 * Floats print in the shortest decimal form that reads back as the same
 * value: digits are found with "%.*e" at increasing precision. Values with a
 * decimal exponent in [-5, 17) print in positional notation without a
 * trailing ".0" (1.0 prints as "1"); others print as d.ddde[+-]x.
 */
static void print_float(double x, int is_f32) {
    if (isnan(x)) { fputs("NaN", stdout); return; }
    if (isinf(x)) { fputs(x < 0 ? "-inf" : "inf", stdout); return; }
    if (x == 0) { fputs(signbit(x) ? "-0" : "0", stdout); return; }

    char buf[64];
    int maxp = is_f32 ? 9 : 17;
    int p;
    for (p = 1; p <= maxp; p++) {
        snprintf(buf, sizeof buf, "%.*e", p - 1, x);
        double back = strtod(buf, NULL);
        if (is_f32 ? ((float)back == (float)x) : (back == x)) break;
    }
    if (p > maxp) p = maxp;
    snprintf(buf, sizeof buf, "%.*e", p - 1, x);

    /* buf is [-]d[.ddd]e[+-]xx */
    const char *s = buf;
    int neg = 0;
    if (*s == '-') { neg = 1; s++; }
    char digits[32];
    int nd = 0;
    for (; *s && *s != 'e'; s++) {
        if (*s >= '0' && *s <= '9') digits[nd++] = *s;
    }
    int exp = atoi(s + 1);
    /* drop trailing zeros */
    while (nd > 1 && digits[nd - 1] == '0') nd--;

    if (neg) fputc('-', stdout);
    if (exp >= -5 && exp < 17) {
        if (exp < 0) {
            fputs("0.", stdout);
            for (int i = 0; i < -exp - 1; i++) fputc('0', stdout);
            fwrite(digits, 1, (size_t)nd, stdout);
        } else if (exp + 1 >= nd) {
            fwrite(digits, 1, (size_t)nd, stdout);
            for (int i = 0; i < exp + 1 - nd; i++) fputc('0', stdout);
        } else {
            fwrite(digits, 1, (size_t)(exp + 1), stdout);
            fputc('.', stdout);
            fwrite(digits + exp + 1, 1, (size_t)(nd - exp - 1), stdout);
        }
    } else {
        fputc(digits[0], stdout);
        if (nd > 1) {
            fputc('.', stdout);
            fwrite(digits + 1, 1, (size_t)(nd - 1), stdout);
        }
        printf("e%d", exp);
    }
}

void nex_print_f64(double x) { print_float(x, 0); }

void nex_print_f32(float x) { print_float((double)x, 1); }

void nex_print_newline(void) { fputc('\n', stdout); }

int32_t nex_str_eq(const char *a, int64_t an, const char *b, int64_t bn) {
    if (an != bn) return 0;
    if (an == 0) return 1;
    return memcmp(a, b, (size_t)an) == 0;
}

void nex_panic(const char *msg, int64_t msg_len, const char *file, int64_t file_len, int32_t line,
               int32_t col) {
    fflush(stdout);
    fprintf(stderr, "panic: %.*s\n  at %.*s:%d:%d\n", (int)msg_len, msg, (int)file_len, file, (int)line,
            (int)col);
    fflush(stderr);
    exit(NEX_PANIC_EXIT);
}

int main(int argc, char **argv) {
    (void)argc;
    (void)argv;
#if defined(_WIN32)
    /* Write "\n" as-is: NEX programs produce the same bytes on every OS. */
    _setmode(_fileno(stdout), _O_BINARY);
    _setmode(_fileno(stderr), _O_BINARY);
#endif
    nex_user_main();
    fflush(stdout);
    return 0;
}
