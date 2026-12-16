package gateway

import (
	"context"
	"github.com/urfave/cli/v2"
	"testing"
)

func TestMCPGRPCOptions(t *testing.T) {
	for _, target := range []string{"billing=localhost:50051", "missing-address", "=localhost:50051", "billing=bad-address"} {
		t.Run(target, func(t *testing.T) {
			app := &cli.App{Flags: gatewayFlags(), Action: func(c *cli.Context) error {
				opts, err := buildMCPOptions(c, "127.0.0.1:3000")
				if target != "billing=localhost:50051" {
					if err == nil {
						t.Fatal("invalid gRPC target accepted")
					}
					return nil
				}
				if err != nil {
					t.Fatal(err)
				}
				if len(opts.ReflectedGRPCTargets) != 1 || opts.ReflectedGRPCTargets[0].Name != "billing" || len(opts.ReflectedGRPCTargets[0].DialOptions) != 1 {
					t.Fatalf("targets: %#v", opts.ReflectedGRPCTargets)
				}
				if !opts.FrameworkTools {
					t.Fatal("framework opt-in not applied")
				}
				return nil
			}}
			if err := app.RunContext(context.Background(), []string{"test", "--mcp-grpc", target, "--mcp-framework-tools"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
