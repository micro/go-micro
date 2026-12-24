# Copilot instructions

Before changing code, read the repository root `AGENTS.md` and `docs/AGENT_WORKFLOW.md`. They define Go Micro's framework principles, v6 compatibility constraints, context-first investigation, implementation discipline, verification and safety boundaries.

Read linked issues and inspect actual packages, interfaces, public APIs, tests, examples and downstream call paths before proposing or implementing changes.

For cross-package, public API or runtime behaviour changes, investigate first and provide a dependency-ordered plan. Reuse existing small interfaces and established packages; do not add parallel abstractions or move application-specific behaviour into the framework.

Preserve v6 compatibility unless the maintainer explicitly approves a breaking change. Keep model providers optional; make lifecycle, cancellation, retries and resource ownership explicit; avoid hidden background work.

Run relevant tests/checks and report exact commands and outcomes. Keep docs, examples and CLI help aligned with user-facing changes. Leave PRs open for maintainer review.

Do not publish releases, deploy production, expose credentials or perform destructive operations without explicit approval.
