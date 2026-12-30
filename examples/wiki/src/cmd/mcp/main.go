// Command mcp serves the generated read-only Wiki catalog over stdio.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	"example.com/wiki/app/internal/agent"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	srv, err := agent.New(os.Getenv("WIKI_ENDPOINT"), os.Getenv("WIKI_SPACE_ID"), os.Getenv("WIKI_AGENT_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	if err = srv.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
