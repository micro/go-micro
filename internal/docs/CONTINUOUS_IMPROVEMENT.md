# Continuous Improvement Loop

Go Micro is an agent harness and service framework. This charter applies the
framework's thesis to its own development while keeping maintainers in control
of scope, evaluation, and releases.

> **North Star.** Every increment must advance [`THESIS.md`](THESIS.md): a
> holistic agent harness and service framework encapsulating the lifecycle of
> **services → agents → workflows**. Judge changes against that product scope,
> not just activity or clean code.

## Direction and scope

Maintainers choose a bounded queue of small, independently verifiable tasks.
Use the roadmap, scoped open issues, tests, documentation drift, and real
dogfooding friction as signals. Each selected issue should describe one concern,
acceptance criteria, and checks suitable for one PR. Humans own brand and
positioning, breaking public API decisions, broad default changes, architecture,
dependencies, and release decisions.

The current-source `micro loop init` defaults to the **builder** role only:
it generates `Loop: Builder`, a manual `workflow_dispatch` workflow. A
maintainer supplies an existing, open scoped issue number. The workflow uses
GitHub's REST API and a user PAT in the `LOOP_TOKEN` repository secret to assign
`copilot-swe-agent[bot]`. It does not create an issue, schedule runs, or
auto-merge PRs. The queue is a planning aid, not an automatically consumed
work list. Published CLI releases may differ from current source.

## Evaluation and operation

1. Select an open issue from the bounded maintainer-curated queue; review its
   scope and whether work is already in progress.
2. Run **Loop: Builder** in GitHub Actions with that issue number.
3. Check the workflow result and the issue's assignees. Assignment is not proof
   of a started session or a PR. Look for Copilot's eyes reaction/session and a
   linked PR; inspect the session and PR status before deciding what to do next.
4. There is no automatic retry. Before any manual retry, check the assignee,
   session, and linked PR to avoid duplicate work. An already-assigned issue is
   left assigned; rerunning does not restart an agent session.
5. Require CI checks through branch protection and have a human review the diff,
   scope, and results before merging. CI and the harness are separate evaluators,
   not a substitute for human judgment.

Set up the user PAT, Copilot access, branch protection, and the static
`micro loop verify` check as described in the
[`micro loop` guide](../website/content/en/docs/guides/micro-loop.md). Static
verification cannot prove authorization, assignment, session startup, or PR
creation. Disable the workflow to stop new dispatches; also inspect and manage
any already-running agent sessions.

## Legacy roles and migration

The mention-based adapter is an explicit opt-in, for example
`micro loop init --dispatch mention --agent @agent --roles planner,builder,triage`.
Its scheduled and event-driven workflows and editable role prompts are separate
from the default manual Copilot builder. Audit their behavior and agent-specific
requirements before enabling them.

**Warning:** `--roles all` with the mention adapter includes a scheduled release
workflow that can create tags and trigger releases. Do not select it casually;
release authority remains a human decision.

When migrating, `micro loop init --force` replaces the selected generated
workflow but preserves existing prompts, North Star, and queue; it does **not**
delete workflows for old roles. Explicitly disable or remove unwanted old
workflows, including scheduled release and mention workflows, and audit old
prompts for obsolete autonomous-merge or release instructions. Merely switching
the default builder does not make the rest of an existing installation safe.

## Vulnerability maintenance

Maintain security as a continuing responsibility: assess dependency and attack
surface findings, scope fixes, and handle sensitive reports through responsible
disclosure rather than publishing exploit details. Security fixes receive human
review.

`govulncheck.yml` runs weekly and on manual dispatch, separately from PR
validation. It uses the toolchain in `go.mod` and a pinned scanner version.
Findings still fail the maintenance run. Do not require this scheduled check in
branch protection.
