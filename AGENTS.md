# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Aviary is the ingestion and intelligence service for the Hummingbird project. It collects, normalizes, and correlates:
- SBOMs (Software Bill of Materials)
- CVE feeds
- Vendor security advisories

into a unified system for vulnerability management and software supply chain security.

## Repository Structure

This is a monorepo containing:

- **`services/`**: Go services using Go workspace (`go.work`)
  - Backend services for data ingestion, normalization, and correlation
- **`infra/`**: Infrastructure as code (AWS CDK with Node.js >=24.11.1)
  - Uses Volta for Node version management
  - CDK outputs are in `cdk.out/` (gitignored)

## Build System

This project uses `just` (justfile) as the command runner. The justfile is currently empty but will contain common build, test, and deployment commands.

To list available commands:
```bash
just --list
```

## Code Standards

Follow the `.editorconfig` settings:
- **Indentation**: 2 spaces (except justfile uses tabs with size 4)
- **Line endings**: LF
- **Trailing whitespace**: Trimmed (except in Markdown)
- **Final newline**: Always insert

## Testing Standards

### Table-Driven Tests and Benchmarks

Prefer table-driven tests and benchmarks for better maintainability and readability:

- **Tests**: Use table-driven tests (slice of test cases) instead of individual test functions when testing similar scenarios
- **Benchmarks**: Use table-driven benchmarks with `b.Run()` to group related benchmarks and reduce code duplication
- **Benefits**: Easier to add new test cases, better organization, less boilerplate code

Example:
```go
func BenchmarkFunction(b *testing.B) {
  tests := []struct {
    name string
    args []any
  }{
    {name: "case1", args: []any{"key", "value"}},
    {name: "case2", args: []any{"k1", "v1", "k2", "v2"}},
  }

  for _, tt := range tests {
    b.Run(tt.name, func(b *testing.B) {
      // benchmark code
    })
  }
}
```

## Development Environment

- **Go services**: Use the Go workspace in `services/` directory
- **Infrastructure**: Node.js 24.11.1 (managed by Volta)
- **Code owner**: @p5 (see `.github/CODEOWNERS`)

## Architecture Notes

Since this is an early-stage repository, architecture details will be added as the system develops. Key areas to document as they're implemented:

1. **Data ingestion pipeline**: How SBOMs, CVEs, and advisories are collected
2. **Normalization layer**: How disparate data sources are unified
3. **Correlation engine**: How vulnerabilities are matched across different sources
4. **Storage layer**: Database and schema design for security data
5. **API layer**: How services expose vulnerability intelligence
