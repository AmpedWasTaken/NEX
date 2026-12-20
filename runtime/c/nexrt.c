/*
 * NEX runtime, version 0.1.
 *
 * The runtime is deliberately small: program startup, panics, and console
 * output for the built-in print functions. It uses only the C standard
 * library. Its ABI with generated code is internal and may change between
 * compiler versions; see docs/compiler/backend.md.
 *
 * Output goes through the runtime's own buffer straight to file descriptor
 * 1, bypassing stdio: integers and floats are formatted here rather than by
 * printf. On a terminal the buffer is flushed at the end of every line; when
 * output goes to a file or a pipe it is flushed when full, at exit and
 * before a panic message is written to stderr.
 */
#include <float.h>
#include <inttypes.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#if defined(_WIN32)
#include <fcntl.h>
#include <io.h>
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#define nex_write _write
/* _isatty is also true for NUL and other character devices. */
static int nex_isatty(int fd) {
    DWORD mode;
    return GetConsoleMode((HANDLE)_get_osfhandle(fd), &mode) != 0;
}
#else
#include <unistd.h>
#define nex_write write
#define nex_isatty isatty
#endif

/* Exit status of a program that panics. */
#define NEX_PANIC_EXIT 101

void nex_user_main(void);

/* ---- Output buffer ---------------------------------------------------- */

#define OUT_CAP (1 << 16)
static char out_buf[OUT_CAP];
static size_t out_len;
static int out_line_buffered; /* stdout is a terminal */

static void out_flush(void) {
    size_t done = 0;
    while (done < out_len) {
        size_t chunk = out_len - done;
        if (chunk > (1u << 30)) chunk = 1u << 30;
        int n = (int)nex_write(1, out_buf + done, (unsigned)chunk);
        if (n <= 0) break; /* closed pipe or error: drop the output */
        done += (size_t)n;
    }
    out_len = 0;
}

static void out_bytes(const char *p, size_t n) {
    if (n > OUT_CAP - out_len) {
        out_flush();
        if (n >= OUT_CAP) {
            while (n > 0) {
                size_t chunk = n > (1u << 30) ? (1u << 30) : n;
                int w = (int)nex_write(1, p, (unsigned)chunk);
                if (w <= 0) return;
                p += w;
                n -= (size_t)w;
            }
            return;
        }
    }
    memcpy(out_buf + out_len, p, n);
    out_len += n;
}

static void out_byte(char c) {
    if (out_len == OUT_CAP) out_flush();
    out_buf[out_len++] = c;
}

static void out_cstr(const char *s) { out_bytes(s, strlen(s)); }

/* ---- Integers ---------------------------------------------------------- */

static const char digit_pairs[] =
    "00010203040506070809101112131415161718192021222324252627282930313233343536373839"
    "40414243444546474849505152535455565758596061626364656667686970717273747576777879"
    "8081828384858687888990919293949596979899";

/* Writes v in decimal ending just before end; returns the first byte. */
static char *fmt_u64(uint64_t v, char *end) {
    char *p = end;
    while (v >= 100) {
        unsigned i = (unsigned)(v % 100) * 2;
        v /= 100;
        *--p = digit_pairs[i + 1];
        *--p = digit_pairs[i];
    }
    if (v >= 10) {
        unsigned i = (unsigned)v * 2;
        *--p = digit_pairs[i + 1];
        *--p = digit_pairs[i];
    } else {
        *--p = (char)('0' + v);
    }
    return p;
}

void nex_print_str(const char *p, int64_t n) {
    if (n > 0) out_bytes(p, (size_t)n);
}

void nex_print_u64(uint64_t v) {
    char buf[24];
    char *end = buf + sizeof buf;
    char *p = fmt_u64(v, end);
    out_bytes(p, (size_t)(end - p));
}

void nex_print_i64(int64_t v) {
    char buf[24];
    char *end = buf + sizeof buf;
    uint64_t m = v < 0 ? (uint64_t)0 - (uint64_t)v : (uint64_t)v;
    char *p = fmt_u64(m, end);
    if (v < 0) *--p = '-';
    out_bytes(p, (size_t)(end - p));
}

void nex_print_bool(int32_t v) { out_cstr(v ? "true" : "false"); }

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
    out_bytes(buf, (size_t)n);
}

/*
 * Floats print in the shortest decimal form that reads back as the same
 * value. Values with a decimal exponent in [-5, 17) print in positional
 * notation without a trailing ".0" (1.0 prints as "1"); others print as
 * d.ddde[+-]x.
 *
 * Finding the shortest form needs at most three attempts: any decimal with
 * at most DIG significant digits (15 for f64, 6 for f32) survives the trip
 * decimal -> binary -> decimal, so if the shortest form has at most DIG
 * digits, printing with DIG digits gives it followed by zeros. Otherwise
 * it has DIG+1 or more digits, and MAX (17 or 9) always suffice. Subnormal
 * numbers have less precision, so for them every length is tried.
 */
static int round_trips(const char *buf, double x, int is_f32) {
    if (is_f32) return strtof(buf, NULL) == (float)x;
    return strtod(buf, NULL) == x;
}

static void print_float(double x, int is_f32) {
    if (isnan(x)) { out_cstr("NaN"); return; }
    if (isinf(x)) { out_cstr(x < 0 ? "-inf" : "inf"); return; }
    if (x == 0) { out_cstr(signbit(x) ? "-0" : "0"); return; }

    char buf[64];
    int dig = is_f32 ? 6 : 15, maxp = is_f32 ? 9 : 17;
    if (fabs(x) < (is_f32 ? (double)FLT_MIN : DBL_MIN)) dig = 1;
    int p;
    for (p = dig; p < maxp; p++) {
        snprintf(buf, sizeof buf, "%.*e", p - 1, x);
        if (round_trips(buf, x, is_f32)) break;
    }
    if (p == maxp) snprintf(buf, sizeof buf, "%.*e", p - 1, x);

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

    char out[64];
    int n = 0;
    if (neg) out[n++] = '-';
    if (exp >= -5 && exp < 17) {
        if (exp < 0) {
            out[n++] = '0';
            out[n++] = '.';
            for (int i = 0; i < -exp - 1; i++) out[n++] = '0';
            memcpy(out + n, digits, (size_t)nd);
            n += nd;
        } else if (exp + 1 >= nd) {
            memcpy(out + n, digits, (size_t)nd);
            n += nd;
            for (int i = 0; i < exp + 1 - nd; i++) out[n++] = '0';
        } else {
            memcpy(out + n, digits, (size_t)(exp + 1));
            n += exp + 1;
            out[n++] = '.';
            memcpy(out + n, digits + exp + 1, (size_t)(nd - exp - 1));
            n += nd - exp - 1;
        }
    } else {
        out[n++] = digits[0];
        if (nd > 1) {
            out[n++] = '.';
            memcpy(out + n, digits + 1, (size_t)(nd - 1));
            n += nd - 1;
        }
        out[n++] = 'e';
        char eb[8];
        char *ee = eb + sizeof eb;
        char *ep = fmt_u64((uint64_t)(exp < 0 ? -exp : exp), ee);
        if (exp < 0) *--ep = '-';
        memcpy(out + n, ep, (size_t)(ee - ep));
        n += (int)(ee - ep);
    }
    out_bytes(out, (size_t)n);
}

void nex_print_f64(double x) { print_float(x, 0); }

void nex_print_f32(float x) { print_float((double)x, 1); }

void nex_print_newline(void) {
    out_byte('\n');
    if (out_line_buffered) out_flush();
}

int32_t nex_str_eq(const char *a, int64_t an, const char *b, int64_t bn) {
    if (an != bn) return 0;
    if (an == 0) return 1;
    return memcmp(a, b, (size_t)an) == 0;
}

void nex_panic(const char *msg, int64_t msg_len, const char *file, int64_t file_len, int32_t line,
               int32_t col) {
    out_flush();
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
    out_line_buffered = nex_isatty(1);
    nex_user_main();
    out_flush();
    return 0;
}
