# Parser

Package `compiler/parser`. Grammar: [grammar.ebnf](../specification/grammar.ebnf). Tests: `compiler/parser/parser_test.go`.

## Design

Hand-written recursive descent. Binary expressions use precedence climbing with the table in the grammar. The parser accepts the full planned surface syntax (structs, enums, traits, impls, generics, match, closures, references), so that the syntax design is validated now; the checker decides what compiles.

Notable rules:

- Struct literals are disabled in `if`/`while` conditions, `for` iterables and `match` scrutinees, so `if x == y { ... }` is a condition followed by a block.
- `>>`, `>=` and `>>=` are split when they close a generic argument list (`Vec<Vec<i32>>`).
- `&&x` in a type or expression is `& &x`.
- `else` may follow the closing `}` on the next line.
- In a block, the last expression statement without `;` becomes the block's `Tail`.
- `a < b < c` is reported (NEX-E-PARSE-003) and replaced by a `BadExpr` to avoid follow-on type errors.

## Error recovery

On an error the parser reports once at the current token (further errors at the same token are suppressed), then:

- inside a block, skips to the next statement terminator or the closing `}` at the same nesting depth;
- at top level, skips to the next line that starts a declaration (`fn`, `type`, `enum`, `trait`, `impl`, `const`, `use`, `module`, `pub`, `unsafe`).

Failed nodes are represented by `BadExpr`, `BadType`, `BadPat` and `BadDecl`; the checker ignores them silently. At most 50 syntax errors are reported per file.

## AST

Defined in `compiler/ast`. `nex ast file.nex` prints it as JSON: each node is an object with `"node"` (the Go type name), `"span"` (`start`/`end` byte offsets, `line`, `column`, `end_line`, `end_column`) and its fields in snake_case. `ast.Inspect` walks the tree.
