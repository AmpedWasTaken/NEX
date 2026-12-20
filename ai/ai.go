// Package ai embeds the agent bundle in this directory so that tools such
// as `nex mcp` and `nex context` can serve it.
package ai

import _ "embed"

// QuickReference is LANGUAGE_QUICK_REFERENCE.md: everything that compiles
// in this version of NEX, on one page.
//
//go:embed LANGUAGE_QUICK_REFERENCE.md
var QuickReference string

// SystemPrompt is NEX_SYSTEM_PROMPT.md.
//
//go:embed NEX_SYSTEM_PROMPT.md
var SystemPrompt string
