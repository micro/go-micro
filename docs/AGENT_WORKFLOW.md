# Go Micro agent engineering workflow

This document supplements the root `AGENTS.md`, which remains authoritative for repository principles, compatibility and commands.

## Work from context, not isolated prompts

Before implementation:
1. Read root `AGENTS.md`, the issue, linked parent/related issues and relevant recent PRs.
2. Inspect actual packages, interfaces, options, call paths, examples and tests. Search for existing capabilities before adding abstractions.
3. Trace the public API from caller to implementation and identify downstream compatibility implications.
4. Decide whether the change belongs in the framework, a driver/plugin, a reference application or documentation. Keep workspace-specific behaviour in Mu.
5. Check lifecycle, concurrency, cancellation, platform/build-tag and integration expectations relevant to the change.

For cross-package changes, public API changes, runtime behaviour changes or ambiguous tasks, investigate first and provide a dependency-ordered plan before editing. State the user problem, existing abstractions to reuse, affected APIs/packages, compatibility risks, alternatives, required tests and documentation. For small local fixes, do this proportionately and proceed. Ask rather than guess when a public API or compatibility decision is unclear.

## Framework design

- Go Micro is an agent harness and service framework. Services are first-class; AI/model credentials and provider-specific dependencies remain optional.
- Prefer small interfaces, explicit dependencies, sensible defaults and standard Go conventions.
- Reuse established packages, registries, options, codecs, transports and test harnesses. Do not add parallel abstractions.
- Keep framework primitives general and composable. Put product-specific orchestration, UI and business rules in applications.
- Preserve v6 compatibility. Do not reintroduce removed subsystems, change defaults incompatibly or undertake breaking redesign without an explicit maintainer decision.
- Avoid unnecessary dependencies, global state, hidden goroutines, unbounded retries, surprising background work and implicit network/model calls.
- Make lifecycle, cancellation, timeouts, concurrency, error propagation and resource ownership explicit.
- Distinguish released behaviour from capabilities present only on the current branch.

## Implementation and verification

- Reproduce reported behaviour where practical; add focused regression tests, including error/cancellation cases where relevant.
- Make the smallest coherent change. Avoid opportunistic refactors and unrelated churn.
- Preserve existing interfaces and semantics unless explicitly required.
- Keep README, website docs, CLI help, examples and API references aligned with user-facing changes.
- Run relevant checks and report exact commands/results. Common checks:
  ```sh
  go build ./...
  go test ./...
  golangci-lint run ./...
  ```
- Where practical, test real process boundaries and integrations. Distinguish unit tests, fixtures, live integrations, static inspection and manual checks.
- Review `git status --short` and the full diff. Do not claim unrun checks passed.

## Coordinated agent work

- Treat issues as connected engineering intent; use existing adoption/roadmap checklists rather than competing plans.
- For broad outcomes, establish one dependency-ordered plan and clear ownership of shared interfaces/package boundaries.
- Do not let parallel agents independently change the same public interface or core abstraction.
- Inspect open PRs for overlap before implementing.
- PRs explain the problem, design, compatibility impact, changed packages, exact tests, docs/examples updated and remaining risks.
- Leave PRs open for maintainer review. Do not enable auto-merge or bypass branch protection unless explicitly authorised.

## Safety

Agents may make scoped code/docs changes and prepare reviewable PRs. Do not publish releases, deploy production, expose/rotate credentials or perform destructive operations as part of an implementation task. Keep autonomous work bounded, observable and cancellable; no unbounded loops or unapproved paid-provider usage.

## Completion report

Report the outcome, design and reused abstractions, compatibility impact, exact files and PR/issue links, exact checks/results, docs/examples updated, and remaining gaps. A green build alone does not prove correctness for downstream users.
