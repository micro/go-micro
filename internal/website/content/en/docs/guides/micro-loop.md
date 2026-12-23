---
title: "`micro loop` quickstart"
---

In current source, `micro loop` scaffolds a maintainer-driven GitHub Actions
builder. A human selects a scoped issue, Copilot can propose a PR, and CI and
human review remain the merge gates. Published CLI releases may differ.

## 1. Initialize

From the repository root:

```bash
micro loop init
```

By default this writes `.github/workflows/loop-builder.yml` (action name
**Loop: Builder**), `.github/loop/NORTH_STAR.md`, and
`.github/loop/PRIORITIES.md`. The default role is **builder** only. Edit the
North Star and keep a bounded, maintainer-selected queue of existing open issues,
each scoped for one PR. The queue is guidance; the workflow does not select an
issue from it.

The builder has only a manual `workflow_dispatch` trigger: it accepts an existing
open issue number, checks that it is not a PR, and uses the GitHub REST API to
assign `copilot-swe-agent[bot]`. It has no cron and does not auto-merge PRs.

## 2. Configure access

Create a fine-grained **user PAT** with access to the repository and store it as
the repository Actions secret `LOOP_TOKEN`. Grant repository **Metadata: read**
and **Actions, Contents, Issues, and Pull requests: read and write**. The user
must have the necessary repository permissions and a plan/entitlement supporting
Copilot coding agent; enable the agent for the repository or organization as
required by GitHub. Organization policies and token approval may also apply.

To use a different secret name when generating the workflow:

```bash
micro loop init --token-secret MY_LOOP_TOKEN
```

Keep the PAT secret and rotate it according to your security policy. The workflow
uses the token for assignment; it does not establish that the agent can complete
work or open a PR.

## 3. Require CI and human review

Protect the default branch and require appropriate checks and human review
before merging. For Go Micro these include:

```bash
go build ./...
go test ./...
golangci-lint run ./...
```

Require the relevant harness or end-to-end checks too. A successful assignment
or green workflow is not a review, and passing CI alone is not permission to
merge.

## 4. Verify and operate

Run:

```bash
micro loop verify
```

This is a static check for direction, queue, role workflows and applicable
prompts; it warns if no non-loop workflow is present. It cannot verify token
permissions, Copilot availability, branch protection, actual CI requirements, or
that assignment starts a session or produces a PR.

Commit the generated files, then use **Actions → Loop: Builder → Run workflow**
and enter the maintainer-selected issue number. Check the run result and the
issue's assignees, then look for Copilot's eyes reaction/session and a linked PR.
Assignment alone is not proof that a session started or a PR will appear.
There is no automatic retry. Before retrying manually, check the assignee,
session, and linked PR to avoid duplicate work; if Copilot is already assigned,
the workflow leaves the assignment in place rather than restarting it. Review
and merge the resulting PR only after the required checks and human review.

## Optional legacy mention adapter

For an agent that responds to issue mentions, explicitly opt in to the legacy
adapter and choose its roles:

```bash
micro loop init --dispatch mention --agent @agent --roles planner,builder,triage
```

This adapter generates scheduled and event-driven workflows and role prompts
under `.github/loop/prompts/`; check the agent's installation, token, and
permission requirements and audit the generated workflows and prompts before
enabling them. It is not the default Copilot assignment path.

**Warning:** `--roles all` with `--dispatch mention` also generates a scheduled
release workflow that can create tags and trigger releases. Select roles
deliberately; do not enable automated releases without an explicit decision.

## Migrating an existing loop

`micro loop init --force` overwrites selected workflow mechanics, but preserves
existing prompts, North Star, and priorities. It does **not** delete old role
workflows. Explicitly disable or remove unwanted old workflows, especially
scheduled release or mention workflows, and audit old prompts for instructions
to auto-merge or release. Check existing agent sessions separately; replacing a
workflow does not cancel them.
