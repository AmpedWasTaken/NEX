package diagnostics

import "sort"

// Info describes a registered diagnostic code. Codes are stable: once
// published, a code keeps its meaning. Retired codes stay registered with
// Retired set.
type Info struct {
	Code        string   `json:"code"`
	Severity    Severity `json:"severity"`
	Title       string   `json:"title"`
	Explanation string   `json:"explanation"`
	// Bad is a program that produces this diagnostic. Good is a corrected
	// version that compiles. Both are checked by the test suite against the
	// real compiler. Either may be empty when no single-file example exists
	// (for example toolchain errors).
	Bad  string `json:"bad_example,omitempty"`
	Good string `json:"good_example,omitempty"`
	// Retired marks a code that the compiler no longer emits.
	Retired bool `json:"retired,omitempty"`
}

// Lookup returns the registry entry for a code.
func Lookup(code string) (Info, bool) {
	i, ok := registry[code]
	return i, ok
}

// Codes returns all registered codes in sorted order.
func Codes() []Info {
	out := make([]Info, 0, len(registry))
	for _, i := range registry {
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Code < out[b].Code })
	return out
}

var registry = map[string]Info{}

func register(i Info) {
	if _, dup := registry[i.Code]; dup {
		panic("diagnostics: duplicate code " + i.Code)
	}
	registry[i.Code] = i
}

func init() {
	// ---- Lexical errors -------------------------------------------------
	register(Info{
		Code: "NEX-E-LEX-001", Severity: Error, Title: "invalid character",
		Explanation: "The source contains a character that cannot start any NEX token, such as `$` or `` ` ``.",
		Bad:         "fn main() {\n    let price = $5\n}\n",
		Good:        "fn main() {\n    let price = 5\n    println(price)\n}\n",
	})
	register(Info{
		Code: "NEX-E-LEX-002", Severity: Error, Title: "unterminated string literal",
		Explanation: "A string literal was not closed before the end of the line. String literals cannot span lines; use `\\n` for a line break.",
		Bad:         "fn main() {\n    println(\"hello)\n}\n",
		Good:        "fn main() {\n    println(\"hello\")\n}\n",
	})
	register(Info{
		Code: "NEX-E-LEX-003", Severity: Error, Title: "invalid escape sequence",
		Explanation: "Only these escapes are valid in string and character literals: `\\n` `\\r` `\\t` `\\\\` `\\\"` `\\'` `\\0` `\\xHH` (HH at most 7F) and `\\u{H...}` (a Unicode scalar value).",
		Bad:         "fn main() {\n    println(\"tab:\\q\")\n}\n",
		Good:        "fn main() {\n    println(\"tab:\\t\")\n}\n",
	})
	register(Info{
		Code: "NEX-E-LEX-004", Severity: Error, Title: "invalid character literal",
		Explanation: "A character literal must contain exactly one Unicode scalar value (or one escape) between single quotes. Use double quotes for strings.",
		Bad:         "fn main() {\n    let c = 'ab'\n}\n",
		Good:        "fn main() {\n    let c = 'a'\n    println(c)\n}\n",
	})
	register(Info{
		Code: "NEX-E-LEX-005", Severity: Error, Title: "malformed numeric literal",
		Explanation: "A numeric literal has an invalid digit for its base, no digits after a base prefix, a malformed exponent, or an unknown type suffix. Valid suffixes are the numeric type names: `i8` `i16` `i32` `i64` `isize` `u8` `u16` `u32` `u64` `usize` `f32` `f64`.",
		Bad:         "fn main() {\n    let x = 12q\n}\n",
		Good:        "fn main() {\n    let x = 12u8\n    println(x)\n}\n",
	})
	register(Info{
		Code: "NEX-E-LEX-006", Severity: Error, Title: "unterminated block comment",
		Explanation: "A `/*` block comment has no matching `*/`. Block comments nest, so every `/*` needs its own `*/`.",
		Bad:         "fn main() {\n    /* outer /* inner */\n}\n",
		Good:        "fn main() {\n    /* outer /* inner */ */\n}\n",
	})

	// ---- Syntax errors --------------------------------------------------
	register(Info{
		Code: "NEX-E-PARSE-001", Severity: Error, Title: "unexpected token",
		Explanation: "The parser found a token that cannot appear at this point. The message names what was expected.",
		Bad:         "fn main() {\n    let = 5\n}\n",
		Good:        "fn main() {\n    let x = 5\n    println(x)\n}\n",
	})
	register(Info{
		Code: "NEX-E-PARSE-002", Severity: Error, Title: "missing statement terminator",
		Explanation: "Statements end at a newline or `;`. Two statements were written on one line without a `;` between them.",
		Bad:         "fn main() {\n    let a = 1 let b = 2\n}\n",
		Good:        "fn main() {\n    let a = 1; let b = 2\n    println(a + b)\n}\n",
	})
	register(Info{
		Code: "NEX-E-PARSE-003", Severity: Error, Title: "chained comparison",
		Explanation: "Comparison operators do not associate: `a < b < c` is rejected because it does not mean what it reads as. Combine two comparisons with `&&`.",
		Bad:         "fn check(a: i32, b: i32, c: i32) -> bool {\n    a < b < c\n}\n",
		Good:        "fn check(a: i32, b: i32, c: i32) -> bool {\n    a < b && b < c\n}\n",
	})
	register(Info{
		Code: "NEX-E-PARSE-004", Severity: Error, Title: "invalid assignment target",
		Explanation: "The left side of `=` or a compound assignment must be a place, such as a variable name. Assignment is a statement in NEX, not an expression.",
		Bad:         "fn main() {\n    let mut x = 1\n    x + 1 = 2\n}\n",
		Good:        "fn main() {\n    let mut x = 1\n    x = x + 2\n    println(x)\n}\n",
	})
	register(Info{
		Code: "NEX-E-PARSE-005", Severity: Error, Title: "misplaced module declaration",
		Explanation: "A `module` declaration must be the first item in a file and may appear only once.",
		Bad:         "fn helper() {}\nmodule tools\n",
		Good:        "module tools\n\nfn helper() {}\n",
	})

	// ---- Name resolution ------------------------------------------------
	register(Info{
		Code: "NEX-E-NAME-001", Severity: Error, Title: "unknown name",
		Explanation: "A name is used that is not declared in any enclosing scope. Check the spelling; the compiler suggests a close match when one exists.",
		Bad:         "fn main() {\n    let count = 1\n    println(cout)\n}\n",
		Good:        "fn main() {\n    let count = 1\n    println(count)\n}\n",
	})
	register(Info{
		Code: "NEX-E-NAME-002", Severity: Error, Title: "duplicate definition",
		Explanation: "Two top-level items, or two parameters of one function, have the same name. Local `let` bindings may shadow each other; items and parameters may not.",
		Bad:         "fn f() {}\nfn f() {}\n",
		Good:        "fn f() {}\nfn g() {}\n",
	})
	register(Info{
		Code: "NEX-E-NAME-003", Severity: Error, Title: "unknown type",
		Explanation: "A type name does not name a built-in or declared type. Built-in types are `bool` `char` `str` `i8` `i16` `i32` `i64` `isize` `u8` `u16` `u32` `u64` `usize` `f32` `f64`.",
		Bad:         "fn f(x: int) {}\n",
		Good:        "fn f(_x: i32) {}\n",
	})
	register(Info{
		Code: "NEX-E-NAME-004", Severity: Error, Title: "missing main function",
		Explanation: "An executable needs a `fn main()` entry point. `nex check` accepts files without `main`; `nex build` and `nex run` do not.",
	})
	register(Info{
		Code: "NEX-E-NAME-005", Severity: Error, Title: "reserved name",
		Explanation: "The names of built-in functions (`print`, `println`, `panic`, `assert`) cannot be used for top-level items.",
		Bad:         "fn println(x: i32) {}\n",
		Good:        "fn show(x: i32) {\n    println(x)\n}\n",
	})

	// ---- Type errors ----------------------------------------------------
	register(Info{
		Code: "NEX-E-TYPE-001", Severity: Error, Title: "mismatched types",
		Explanation: "An expression has a different type than its context requires. NEX never converts between types implicitly; use `as` for numeric conversions.",
		Bad:         "fn half(x: i64) -> i32 {\n    x / 2\n}\n",
		Good:        "fn half(x: i64) -> i32 {\n    (x / 2) as i32\n}\n",
	})
	register(Info{
		Code: "NEX-E-TYPE-002", Severity: Error, Title: "wrong number of arguments",
		Explanation: "A call passes more or fewer arguments than the function declares.",
		Bad:         "fn add(a: i32, b: i32) -> i32 {\n    a + b\n}\n\nfn main() {\n    println(add(1))\n}\n",
		Good:        "fn add(a: i32, b: i32) -> i32 {\n    a + b\n}\n\nfn main() {\n    println(add(1, 2))\n}\n",
	})
	register(Info{
		Code: "NEX-E-TYPE-003", Severity: Error, Title: "not callable",
		Explanation: "Only functions can be called. The callee expression has a non-function type.",
		Bad:         "fn main() {\n    let x = 3\n    x(1)\n}\n",
		Good:        "fn x(v: i32) {\n    println(v)\n}\n\nfn main() {\n    x(1)\n}\n",
	})
	register(Info{
		Code: "NEX-E-TYPE-004", Severity: Error, Title: "invalid operand types",
		Explanation: "An operator is applied to operand types it does not support, or to operands of two different types. Arithmetic needs two numbers of the same type, `&&` and `||` need `bool`, and ordering comparisons are not defined for `str` or `bool`.",
		Bad:         "fn main() {\n    let ok = true\n    println(ok + 1)\n}\n",
		Good:        "fn main() {\n    let ok = true\n    println((ok as i32) + 1)\n}\n",
	})
	register(Info{
		Code: "NEX-E-TYPE-005", Severity: Error, Title: "unused expression value",
		Explanation: "An expression whose value is thrown away has no effect, which usually means a mistake (for example `x + 1` instead of `x += 1`). The results of function calls may be discarded.",
		Bad:         "fn main() {\n    let mut x = 1\n    x + 1\n    println(x)\n}\n",
		Good:        "fn main() {\n    let mut x = 1\n    x += 1\n    println(x)\n}\n",
	})
	register(Info{
		Code: "NEX-E-TYPE-006", Severity: Error, Title: "literal out of range",
		Explanation: "An integer literal does not fit in its type. Give the literal a wider type, for example with a suffix such as `5_000_000_000i64`.",
		Bad:         "fn main() {\n    let b: u8 = 256\n}\n",
		Good:        "fn main() {\n    let b: u16 = 256\n    println(b)\n}\n",
	})
	register(Info{
		Code: "NEX-E-TYPE-007", Severity: Error, Title: "invalid cast",
		Explanation: "`as` converts only between numeric types, from `bool` to an integer, from `char` to an integer, and from `u8` to `char`.",
		Bad:         "fn main() {\n    let s = \"5\"\n    let n = s as i32\n}\n",
		Good:        "fn main() {\n    let c = '5'\n    let n = (c as i32) - ('0' as i32)\n    println(n)\n}\n",
	})
	register(Info{
		Code: "NEX-E-TYPE-008", Severity: Error, Title: "invalid main signature",
		Explanation: "`main` takes no parameters and returns nothing.",
		Bad:         "fn main() -> i32 {\n    0\n}\n",
		Good:        "fn main() {\n    println(0)\n}\n",
	})
	register(Info{
		Code: "NEX-E-TYPE-009", Severity: Error, Title: "type cannot be printed",
		Explanation: "`print` and `println` accept one value of type `str`, `bool`, `char`, an integer type or a float type.",
		Bad:         "fn main() {\n    println(())\n}\n",
		Good:        "fn main() {\n    println(\"()\")\n}\n",
	})

	// ---- Mutability -----------------------------------------------------
	register(Info{
		Code: "NEX-E-MUT-001", Severity: Error, Title: "assignment to immutable binding",
		Explanation: "Bindings are immutable by default. Declare the binding with `let mut` (or the parameter with `mut`) to allow assignment.",
		Bad:         "fn main() {\n    let count = 0\n    count += 1\n}\n",
		Good:        "fn main() {\n    let mut count = 0\n    count += 1\n    println(count)\n}\n",
	})
	register(Info{
		Code: "NEX-E-MUT-002", Severity: Error, Title: "cannot assign to item",
		Explanation: "Functions and constants are not variables and cannot be assigned to.",
		Bad:         "const LIMIT = 10\n\nfn main() {\n    LIMIT = 20\n}\n",
		Good:        "const LIMIT = 10\n\nfn main() {\n    let mut limit = LIMIT\n    limit = 20\n    println(limit)\n}\n",
	})

	// ---- Control flow ---------------------------------------------------
	register(Info{
		Code: "NEX-E-CTRL-001", Severity: Error, Title: "break or continue outside a loop",
		Explanation: "`break` and `continue` can only be used inside `loop`, `while` or `for`.",
		Bad:         "fn main() {\n    break\n}\n",
		Good:        "fn main() {\n    loop {\n        break\n    }\n}\n",
	})

	// ---- Constants ------------------------------------------------------
	register(Info{
		Code: "NEX-E-CONST-001", Severity: Error, Title: "not a constant expression",
		Explanation: "A `const` initializer may only use literals, other constants, arithmetic, comparison, logical and bitwise operators, and `as` casts. Function calls are not yet allowed.",
		Bad:         "fn size() -> i32 {\n    4\n}\n\nconst SIZE = size()\n",
		Good:        "const SIZE = 4 * 1024\n",
	})
	register(Info{
		Code: "NEX-E-CONST-002", Severity: Error, Title: "constant evaluation failed",
		Explanation: "Evaluating a constant overflowed its type, divided by zero, or shifted by too many bits. Constant arithmetic follows the same rules as runtime arithmetic, but errors are reported at compile time.",
		Bad:         "const BIG: u8 = 200 + 100\n",
		Good:        "const BIG: u16 = 200 + 100\n",
	})
	register(Info{
		Code: "NEX-E-CONST-003", Severity: Error, Title: "constant depends on itself",
		Explanation: "Constants are evaluated at compile time, so a constant cannot be defined in terms of itself, directly or through other constants.",
		Bad:         "const A: i32 = B + 1\nconst B: i32 = A + 1\n",
		Good:        "const A: i32 = 1\nconst B: i32 = A + 1\n",
	})

	// ---- Not yet supported ---------------------------------------------
	register(Info{
		Code: "NEX-E-UNSUP-001", Severity: Error, Title: "feature not yet supported",
		Explanation: "The program uses syntax that the NEX parser accepts but the compiler cannot yet check or compile, such as structs, enums, traits, generics, references, `match` or closures. See STATUS.md for the list of implemented features. The compiler never silently ignores such code.",
		Bad:         "type Point = {\n    x: i32\n    y: i32\n}\n",
	})

	// ---- Build ----------------------------------------------------------
	register(Info{
		Code: "NEX-E-BUILD-001", Severity: Error, Title: "native toolchain not found",
		Explanation: "`nex build` and `nex run` turn LLVM IR into an executable with `clang`. Install LLVM (see docs/getting-started/installation.md), put `clang` on PATH, or set the `NEX_CLANG` environment variable to the full path of `clang`.",
	})
	register(Info{
		Code: "NEX-E-BUILD-002", Severity: Error, Title: "native toolchain failed",
		Explanation: "`clang` reported an error while compiling or linking the generated code. The message includes clang's output. If the NEX program passed `nex check`, this is a compiler bug; please report it.",
	})

	// ---- Warnings -------------------------------------------------------
	register(Info{
		Code: "NEX-W-NAME-001", Severity: Warning, Title: "unused variable",
		Explanation: "A local variable or parameter is never read. Remove it, or start its name with `_` to show it is intentionally unused.",
		Bad:         "fn main() {\n    let unused = 5\n}\n",
		Good:        "fn main() {\n    let _unused = 5\n}\n",
	})
	register(Info{
		Code: "NEX-W-MUT-001", Severity: Warning, Title: "unnecessary mut",
		Explanation: "A binding is declared `mut` but never assigned after its declaration. Remove `mut`.",
		Bad:         "fn main() {\n    let mut x = 5\n    println(x)\n}\n",
		Good:        "fn main() {\n    let x = 5\n    println(x)\n}\n",
	})
}
