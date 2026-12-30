# Model Package

The `model` package provides interfaces for AI model providers. It supports decisions (`Decider`), text generation (`Model`), image generation (`ImageModel`), and video generation (`VideoModel`).

## Interfaces

### Decisions (Decider)

```go
type Decider interface {
    Init(...Option) error
    Options() Options
    Decide(context.Context, *DecisionRequest) (*DecisionResponse, error)
    String() string
}
```

Deciders evaluate named questions against input and return values and probabilities.
They are registered separately from text-generation providers.
[TypeSafe](typesafe/README.md) implements yes/no probabilities, choices, and scores.
[Cloudflare Clairic](cloudflare/README.md) returns typed boolean, text, number and date answers.

### Text Generation (Model)

The Model interface follows the same patterns as other go-micro packages (Registry, Client, Broker):

```go
type Model interface {
    Init(...Option) error
    Options() Options
    Generate(ctx context.Context, req *Request, opts ...GenerateOption) (*Response, error)
    Stream(ctx context.Context, req *Request, opts ...GenerateOption) (Stream, error)
    String() string
}
```

### Discovery and incremental generation

Providers can implement the optional `ModelLister` interface. Call
`model.ListModels(ctx, provider)` for sorted, unique catalog IDs; providers without
a catalog return `model.ErrModelsUnsupported`.

Pass `model.WithTokenHandler(func(text string) { ... })` to `Generate` to receive
text while preserving automatic tool execution. OpenAI, Anthropic, Gemini, Groq,
Mistral, Together, and MiniMax implement this option. Other providers may ignore
it. Text can include progress between tool calls; the returned `Response` still
contains the completed result. `GenerateWithRetry` does not retry after visible
text has been emitted.

## Quick Start

```go
import (
    "context"
    "go-micro.dev/v6/model"
    _ "go-micro.dev/v6/model/anthropic"
    _ "go-micro.dev/v6/model/openai"
)

// Create a model
m := model.New("openai",
    model.WithAPIKey("your-api-key"),
    model.WithModel("gpt-4o"),
)

// Generate a response
req := &model.Request{
    Prompt:       "What is Go?",
    SystemPrompt: "You are a helpful programming assistant",
}

resp, err := m.Generate(context.Background(), req)
if err != nil {
    log.Fatal(err)
}

fmt.Println(resp.Reply)
```

### Image Generation (ImageModel)

```go
type ImageModel interface {
    GenerateImage(ctx context.Context, req *ImageRequest, opts ...GenerateOption) (*ImageResponse, error)
    String() string
}
```

```go
import (
    "go-micro.dev/v6/model"
    _ "go-micro.dev/v6/model/atlascloud"
)

ig := model.NewImage("atlascloud",
    model.WithAPIKey("your-api-key"),
)

resp, err := ig.GenerateImage(context.Background(), &model.ImageRequest{
    Prompt: "A Go gopher in space",
    Size:   "1024x1024",
})

fmt.Println(resp.Images[0].URL)
```

Providers that support image generation: **Atlas Cloud**, **OpenAI**.

For MiniMax H3, import `go-micro.dev/v6/model/openai` and use
`model.NewImage("openai", model.WithBaseURL(baseURL), model.WithAPIKey(key))`.
Set `baseURL` to `https://api.minimax.io` or `https://api.minimax.cn` to match
the key's region. Pass `MiniMax-H3-Image` or `MiniMax-H3-Image-Highspeed` in
`ImageRequest.Model`. Allow at least ten minutes for the request. A partial
generation returns both the successful images and an error identifying each
failed image. Handle both return values before deciding whether to request
another image. Repeating a request can incur another charge.

### Video Generation (VideoModel)

```go
type VideoModel interface {
    GenerateVideo(ctx context.Context, req *VideoRequest, opts ...GenerateOption) (*VideoResponse, error)
    String() string
}
```

```go
import (
    "go-micro.dev/v6/model"
    _ "go-micro.dev/v6/model/atlascloud"
)

vg := model.NewVideo("atlascloud",
    model.WithAPIKey("your-api-key"),
)

resp, err := vg.GenerateVideo(context.Background(), &model.VideoRequest{
    Prompt:   "Microservices nodes animating with data flowing between them",
    Images:   []string{"https://example.com/diagram.png"}, // optional: image-to-video
    Duration: 6,
})

fmt.Println(resp.URL)
```

Providers that support video generation: **Atlas Cloud**.

## Options

Configure the model using functional options:

```go
m := model.New("anthropic",
    model.WithAPIKey("your-key"),              // Required
    model.WithModel("claude-sonnet-4-20250514"), // Optional, uses provider default
    model.WithBaseURL("https://api.anthropic.com"), // Optional, uses provider default
)
```

You can also update options after creation:

```go
m.Init(
    model.WithModel("gpt-4o-mini"),
    model.WithAPIKey("new-key"),
)
```

## Using Tools

The model can automatically execute tool calls when provided with a tool handler:

```go
// Define a tool handler. It mirrors a go-micro RPC handler: context
// first, the call in, a result out.
toolHandler := func(ctx context.Context, call model.ToolCall) model.ToolResult {
    // Execute the tool and return results
    switch call.Name {
    case "get_weather":
        return model.ToolResult{ID: call.ID, Value: map[string]string{"temp": "72F"}, Content: `{"temp": "72F"}`}
    default:
        return model.ToolResult{ID: call.ID, Content: `{"error": "unknown tool"}`}
    }
}

// Create model with tool handler
m := model.New("openai",
    model.WithAPIKey("your-key"),
    model.WithToolHandler(toolHandler),
)

// Provide tools in the request
req := &model.Request{
    Prompt: "What's the weather?",
    SystemPrompt: "You are a helpful assistant",
    Tools: []model.Tool{
        {
            Name:        "get_weather",
            Description: "Get current weather",
            Properties: map[string]any{
                "location": map[string]any{
                    "type": "string",
                    "description": "City name",
                },
            },
        },
    },
}

// Generate will automatically call tools and return final answer
resp, err := m.Generate(context.Background(), req)
fmt.Println(resp.Answer) // Final answer after tool execution
```

## Response Structure

```go
type Response struct {
    Reply     string      // Initial reply from model
    ToolCalls []ToolCall  // Tools the model wants to call
    Answer    string      // Final answer (after tool execution if handler provided)
}
```

- `Reply`: The model's first response
- `ToolCalls`: List of tools the model requested (if any)
- `Answer`: The final answer after tools are executed (only set if ToolHandler is provided)

## Provider capability matrix

The CLI can print the provider capabilities registered in the current build:

```bash
micro ai providers
```

For automation and docs generation, emit the same matrix as stable JSON:

```bash
micro ai providers --json
```

It reports support from Go Micro's provider registry, so the matrix reflects the model, image, and video interfaces available to this binary rather than external provider marketing claims.

## Supported Providers

### Anthropic Claude

```go
m := model.New("anthropic",
    model.WithAPIKey("sk-ant-..."),
    model.WithModel("claude-sonnet-5-5"), // default
)
```

Default model: `claude-sonnet-5-5`
Default base URL: `https://api.anthropic.com`

### OpenAI GPT

```go
m := model.New("openai",
    model.WithAPIKey("sk-..."),
    model.WithModel("gpt-6-luna"), // default
)
```

Default model: `gpt-6-luna` (sent with `reasoning_effort: "none"` unless you set an effort, and with `max_completion_tokens` instead of `max_tokens`)
Default base URL: `https://api.openai.com`

### OpenAI-compatible endpoints

Use `openai` with your endpoint, API key and model name; a separate provider is
not needed for an API that implements OpenAI Chat Completions.

```sh
export MICRO_AI_PROVIDER=openai
export MICRO_AI_BASE_URL=https://api.example.com
export MICRO_AI_API_KEY=your-key
export MICRO_AI_MODEL=your-model
micro chat
```

For direct Go use, import `go-micro.dev/v6/model/openai` to register it:

```go
m := model.New("openai",
    model.WithBaseURL("https://api.example.com"),
    model.WithAPIKey("your-key"),
    model.WithModel("your-model"),
)
```

Use the base URL **without `/v1`**: the provider appends `/v1/chat/completions`
for chat and `/v1/models` for model discovery. A path prefix is allowed: a base
URL of `https://example.com/api` sends chat requests to
`https://example.com/api/v1/chat/completions`. The CLI also accepts `--base_url`.
Streaming, tool calling and other features depend on what the endpoint and
selected model actually support.

### Cloudflare Workers AI

Cloudflare chat models use the existing OpenAI provider:

```sh
export MICRO_AI_PROVIDER=openai
export MICRO_AI_BASE_URL="https://api.cloudflare.com/client/v4/accounts/${CLOUDFLARE_ACCOUNT_ID}/ai"
export MICRO_AI_API_KEY="$CLOUDFLARE_API_TOKEN"
export MICRO_AI_MODEL=@cf/meta/llama-3.1-8b-instruct
micro chat
```

Set `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_API_TOKEN` to your account ID and
Workers AI token first. The base URL excludes `/v1`; Go Micro appends it.
Streaming and tool support depend on the selected model. This covers Chat
Completions, not every Workers AI task or its Responses API.

Clairic uses a different API: see the [Cloudflare decider](cloudflare/README.md).

### Google Gemini

```go
m := model.New("gemini",
    model.WithAPIKey("your-key"),
    model.WithModel("gemini-3.8-flash"), // default
)
```

Default model: `gemini-3.8-flash`
Default base URL: `https://generativelanguage.googleapis.com`

Google Gemini uses its own API format with `system_instruction`, `contents` (not `messages`), and `functionDeclarations` for tool calling. The provider handles the translation automatically.

### Groq

```go
m := model.New("groq",
    model.WithAPIKey("your-key"),
    model.WithModel("openai/gpt-oss-120b"), // default
)
```

Default model: `openai/gpt-oss-120b`
Default base URL: `https://api.groq.com/openai`

Groq provides ultra-fast inference for open-weight models via an OpenAI-compatible endpoint.

### Mistral

```go
m := model.New("mistral",
    model.WithAPIKey("your-key"),
    model.WithModel("mistral-large-latest"), // default
)
```

Default model: `mistral-large-latest`
Default base URL: `https://api.mistral.ai`

Mistral AI is a European AI company offering high-performance models via an OpenAI-compatible endpoint.

### Together AI

```go
m := model.New("together",
    model.WithAPIKey("your-key"),
    model.WithModel("meta-llama/Llama-3.3-70B-Instruct-Turbo"), // default
)
```

Default model: `meta-llama/Llama-3.3-70B-Instruct-Turbo`
Default base URL: `https://api.together.xyz`

Together AI provides fast inference for open-weight models via an OpenAI-compatible endpoint.

### Atlas Cloud

```go
m := model.New("atlascloud",
    model.WithAPIKey("your-key"),
    model.WithModel("llama-3.3-70b"), // default
)
```

Default model: `llama-3.3-70b`
Default base URL: `https://api.atlascloud.ai`

Atlas Cloud is an enterprise AI infrastructure platform offering high-performance LLM APIs. It exposes an OpenAI-compatible chat completions endpoint with tool calling support.

### MiniMax

```go
m := model.New("minimax",
    model.WithAPIKey("your-key"),
    model.WithModel("MiniMax-M3.1-Flash"), // default
)
```

Default model: `MiniMax-M3.1-Flash`
Default base URL: `https://api.minimax.io`

Select MiniMax M4 with `model.WithModel("MiniMax-M4")`. It supports a 1,000,000-token
context window and up to 262,144 output tokens. M4, M3.1 Flash, and M3 use Chat
Completions. For the China endpoint, set `model.WithBaseURL("https://api.minimax.cn")`.
Explicit model IDs, including saved legacy IDs and custom deployments, are preserved.

M4 and Flash always use adaptive thinking. `model.WithEffort` accepts `low`, `medium`,
`high`, `xhigh`, or `max`. Omitting it retains the API default (`max`). Disabling
thinking or selecting an unsupported effort returns an error before sending a
request. M3 supports adaptive or disabled thinking and ignores reasoning effort.
These settings apply to generation, streaming, and tool follow-ups. Returned
reasoning content is preserved in tool history, including streamed reasoning
fragments, without exposing it through the visible-text callback.

The model picker lists the provider’s live catalog in alphabetical order, without
filtering model families or preferring specific routes. Explicit `/model ID`
selections remain available independently of the picker.

See the [MiniMax model guide](https://platform.minimax.io/docs/guides/models-intro.md).

### Ollama

Import `go-micro.dev/v6/model/ollama` to register the provider, then configure a
local server and an installed model:

```go
m := model.New("ollama",
    model.WithBaseURL("http://localhost:11434"),
    model.WithModel("llama3.2"),
)
```

The local provider does not require an API key. See the
[Ollama provider](ollama/) for cloud configuration and protocol selection.

## Auto-Detection

Use `AutoDetectProvider()` to detect the provider from a base URL:

```go
provider := model.AutoDetectProvider("https://api.anthropic.com")
// Returns "anthropic"

m := model.New(provider, model.WithAPIKey("..."))
```

## Adding a New Provider

See the full **[AI Provider Integration Guide](../internal/website/content/en/docs/guides/ai-provider-guide.md)** for a step-by-step walkthrough, checklist, and design notes.

Quick summary:

1. Create `model/yourprovider/yourprovider.go` implementing `model.Model`.
2. Call `model.Register("yourprovider", ...)` in `init()`.
3. Add tests in `model/yourprovider/yourprovider_test.go`.
4. Users enable the provider with a blank import:

```go
import _ "go-micro.dev/v6/model/yourprovider"
```

We welcome contributions and sponsorships from AI infrastructure companies — see the guide for details.

## Comparison with Other Packages

The model package follows the same patterns as other go-micro packages:

**Registry:**
```go
r := registry.NewRegistry(registry.Addrs("..."))
r.Register(service)
```

**Client:**
```go
c := client.NewClient(client.Retries(3))
c.Call(ctx, req, rsp)
```

**AI:**
```go
m := model.New("openai", model.WithAPIKey("..."))
m.Generate(ctx, req)
```

All use:
- `Init()` to update options
- `Options()` to get current options
- `String()` to get the implementation name
- Functional options pattern

## Testing

```bash
go test ./model/...
```

## Examples

See the [CLI chat implementation](../cmd/micro/chat/chat.go) for a complete example of using the model package with tool execution.


### Agent and workflow configuration

On the development branch, Go agents and workflows use the same environment
variables as the CLI: `MICRO_AI_PROVIDER`, `MICRO_AI_MODEL`,
`MICRO_AI_BASE_URL`, and `MICRO_AI_API_KEY`. Explicit Go options override them.
If no generic API key is set, the selected provider's key is used, such as
`MISTRAL_API_KEY` or `OPENAI_API_KEY`. With no provider or endpoint configured,
the default is OpenAI. An unknown provider is an error.

Chat can also save project settings and prompt for configuration. Go programs
do not read chat's saved credentials. When connecting to a running agent,
configure the model in that agent's process.

Direct `model.New` calls continue to take explicit options. An empty provider
name selects OpenAI; an unregistered name returns nil.

### OpenRouter

Import `go-micro.dev/v6/model/openrouter` to register the provider, then use
`model.New("openrouter", model.WithAPIKey(key), model.WithModel("vendor/model"))`.
The default model is `openrouter/auto`; choose a model with tool support for agents.
The default base URL is `https://openrouter.ai/api` (the provider appends `/v1`).
Model discovery and tool calling are supported. Tool-driven replies are buffered;
reasoning metadata is preserved between tool calls. Text-only streaming is available.

For the CLI:

```sh
export OPENROUTER_API_KEY="your-key"
micro chat --provider openrouter --model "vendor/model"
```

Replace `vendor/model` with an OpenRouter model ID. Agent and flow configuration
also recognise `OPENROUTER_API_KEY`; `MICRO_AI_API_KEY` remains an override.
