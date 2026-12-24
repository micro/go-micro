# Repository agent instructions

> **Agent workflow:** Before changing code, read [docs/AGENT_WORKFLOW.md](docs/AGENT_WORKFLOW.md). It defines context-first investigation, framework design, compatibility, implementation, verification and safety expectations. Copilot also receives repository-wide instructions from `.github/copilot-instructions.md`.

These instructions apply to the entire repository.

## Engineering principles

- Go Micro is an agent harness and service framework for Go.
  Services are first-class; AI and model credentials must remain optional.
- When choosing harness work, reproduce a real task from an existing project.
  Measure time to a verified edit, retries, recovery after interruption or
  effort to expose a service as a tool. Aim for an order-of-magnitude gain
  where possible. Compare like-for-like with the same model and task checks.
  Keep workspace-specific features in Mu, the personal AI workspace built on Go Micro.
- Prefer small Go interfaces, sensible defaults and standard Go conventions.
  Reuse existing packages, tests and harnesses before adding abstractions.
- Preserve compatibility within v6. Do not reintroduce removed subsystems or
  undertake a breaking redesign without an explicit maintainer decision.
- Keep product-specific behaviour in reference applications, not the framework.
- For user-facing changes, keep CLI help, README, website and examples aligned.
  Clearly distinguish published releases from current-source capabilities.
- Reproduce bugs before fixing them; add focused regression tests and verify
  real process boundaries where practical. Distinguish local fixtures, live
  integrations and static inspection. Report unrun checks and blockers.
- Do not publish releases or expose credentials as part of an implementation task.
- Use the existing adoption checklist (#5096) for related work rather than
  opening competing roadmaps.

## Pull requests from Codex tasks

When a Codex task makes repository changes and the requested outcome is a PR:

1. Keep the change focused on the assigned issue or prompt.
2. Run the relevant verification commands and capture their results
   (`go build ./...`, `go test ./...`, `golangci-lint run ./...`).
3. Check `git status --short` and review the diff before finishing.
4. Create a uniquely-named branch under the `codex/` prefix (do not work on
   `master`, and do not use a generic name like `work`):

   ```sh
   git switch -c codex/<issue-number>-<short-slug>
   ```
5. Stage the intended files and commit on that branch.
6. Open the pull request yourself with the GitHub CLI, which is installed in the
   environment and whose `origin` points at this repository, and leave it open for maintainer review:

   ```sh
   git push -u origin HEAD
   gh pr create --base master --label codex \
     --title "<concise title>" \
     --body "<summary of the change and testing, including 'Closes #<issue>'>"
   ```

The branch should start with `codex/` and the PR should carry the `codex`
label. Delegated implementation tasks should not enable auto-merge unless
explicitly requested by the maintainer. The maintainer reviews the final diff,
checks CI and resolves review concerns before merging. Never bypass branch
protections or merge unverified changes.

Do not just say that a PR was opened, and do **not** rely on the `make_pr` tool:
in this environment `make_pr` only records the title/body and never pushes a
branch or creates a PR. The task is not complete until `gh pr create` has opened
a real pull request and printed its URL.
