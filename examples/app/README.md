# Tasks app

One task service, one agent, and a browser UI in one executable.

From the repository root:

```sh
go run ./examples/app --demo
```

Open http://127.0.0.1:8080 and sign in with `alice` / `alice-demo`, or `bob` / `bob-demo`. Use a separate browser profile for the second account. These are public demo credentials; the example binds to loopback.

Add a task in the UI, then ask `list tasks`, `add task Review the proposal`, or `complete task 1`. Both the UI and agent use the same task service. Chat streams text and tool activity; Stop cancels unfinished work without undoing completed actions.

Demo mode is scripted, not an AI model. It exercises the real agent, tool discovery, RPC and streaming without credentials or external requests.

For a live model, set `MICRO_AI_PROVIDER`, `MICRO_AI_MODEL`, `MICRO_AI_API_KEY`, `TASKS_ALICE_PASSWORD` and `TASKS_BOB_PASSWORD`, then omit `--demo`. `MICRO_AI_BASE_URL` is optional and follows the selected provider's convention.

Tasks and histories reset on restart. The task service enforces ownership on direct and agent-mediated calls. The RPC wrapper authenticates the app bridge and binds conversation sessions to the authenticated user. This local example is not a distributed authentication system.

```sh
go test -race ./internal/test/app ./examples/app
```

Tests cover shared task operations, concurrent session isolation, forged identities, tool-aware streaming, cancellation and a local OpenAI protocol fixture. No live model is required. See [app](../../app) for the composition API.
