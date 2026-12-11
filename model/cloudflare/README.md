# Cloudflare

Clairic implements `model.Decider` through the Workers AI REST API.
Use a Workers AI API token and your account ID:

```go
import (
    "context"
    "fmt"
    "os"

    "go-micro.dev/v6/model"
    "go-micro.dev/v6/model/cloudflare"
)

func decide(ctx context.Context) error {
    d := cloudflare.NewProvider(
        model.WithAPIKey(os.Getenv("CLOUDFLARE_API_TOKEN")),
        model.WithBaseURL("https://api.cloudflare.com/client/v4/accounts/" +
            os.Getenv("CLOUDFLARE_ACCOUNT_ID") + "/ai"),
    )
    response, err := d.Decide(ctx, &model.DecisionRequest{
        State: "Help! My payouts have been failing for three days.",
        Questions: map[string]model.Question{
            "urgent": {Type: model.Boolean, Instructions: "Does this convey urgency?"},
        },
    })
    if err != nil {
        return err
    }
    answer := response.Answers["urgent"]
    fmt.Println(answer.Value, answer.Confidence)
    return nil
}
```

Importing this package also registers `model.NewDecider("cloudflare", opts...)`.
The default model is `@cf/cloudflare/clairic`. `clairic` is also accepted.
The base URL ends in `/ai`, without `/v1` or `/run`.

Supported question types are `model.Boolean`, `model.Text`, `model.Number` and
`model.Date`. State and instructions must be text; instructions may be omitted.
Answers use `Value` (bool, string, float64, or nil). Dates are ISO date strings.
A nil value means the model could not determine an answer; it is distinct from
false, zero and an empty string.

Confidence follows Clairic's semantics: for boolean, text and number it measures
the returned value, including null. For dates it measures the best non-null
candidate, even when `Value` is nil. When supplied, `Probabilities["null"]` retains
Clairic's `p_null`. Neither is converted to Jev's `Noul` probability.

This implementation does not yet support estimates, forecasts, lists, objects,
images or PDFs. Jev's `Noul`, `Choice`, `Score`, and question criteria are rejected.
Invalid or incomplete answers return an error. HTTP errors retain `model.HTTPError`;
requests respect context cancellation and are not retried automatically.

For Cloudflare chat models, use the existing [OpenAI provider](../README.md#cloudflare-workers-ai).

API references: [Clairic](https://developers.cloudflare.com/workers-ai/models/clairic/)
and [Workers AI REST](https://developers.cloudflare.com/workers-ai/get-started/rest-api/).
