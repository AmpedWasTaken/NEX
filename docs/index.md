# NEX documentation

NEX is an AI-native systems programming language: a small, explicit language with native code generation and a compiler built to be used by people and by AI coding agents.

**Current version: compiler 0.1.0, language 0.1 — an early prototype.** Only a core subset of the language compiles today. Every page states what is implemented; [STATUS.md](../STATUS.md) is the authoritative list.

## Start here

- [Installation](getting-started/installation.md)
- [Hello, World](getting-started/hello-world.md)
- [Project structure](getting-started/project-structure.md)
- [A first application](getting-started/first-application.md)

## Language

[Overview](language/overview.md) · [Syntax](language/syntax.md) · [Variables](language/variables.md) · [Types](language/types.md) · [Functions](language/functions.md) · [Control flow](language/control-flow.md) · [Constants](language/constants.md) · [Errors](language/errors.md) · [Modules](language/modules.md)

Designed, not implemented: [Structs](language/structs.md) · [Enums](language/enums.md) · [Generics](language/generics.md) · [Traits](language/traits.md) · [Ownership](language/ownership.md) · [Borrowing](language/borrowing.md) · [Lifetimes](language/lifetimes.md) · [Memory](language/memory.md) · [Concurrency](language/concurrency.md)

## Specification

[Grammar](specification/grammar.ebnf) · [Type system](specification/type-system.md) · [Memory model](specification/memory-model.md) · [Concurrency model](specification/concurrency-model.md) · [Compatibility](specification/compatibility.md) · [Design decisions](decisions/README.md)

## Compiler

[Architecture](compiler/architecture.md) · [Lexer](compiler/lexer.md) · [Parser](compiler/parser.md) · [Semantic analysis](compiler/semantic-analysis.md) · [IR](compiler/ir.md) · [Optimization](compiler/optimization.md) · [Backend](compiler/backend.md) · [Diagnostics](compiler/diagnostics.md)

## Tools and libraries

[Command-line reference](tooling/cli.md) · [Standard library](standard-library/overview.md)

## For AI agents

[AI overview](ai/ai-overview.md) · [Agent guide](ai/agent-guide.md) · [Compiler interface](ai/compiler-interface.md) · [Diagnostics format](ai/diagnostics-format.md) · [Code generation](ai/code-generation.md) · [Context generation](ai/context-generation.md) (planned) · [MCP server](ai/mcp-server.md) (planned) · the [`ai/`](../ai/README.md) bundle
