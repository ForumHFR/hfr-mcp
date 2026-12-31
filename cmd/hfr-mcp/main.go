package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/ForumHFR/hfr-mcp/internal/config"
	"github.com/ForumHFR/hfr-mcp/internal/hfr"
	hfrmcp "github.com/ForumHFR/hfr-mcp/internal/mcp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Println("hfr-mcp", hfr.Version)
		return
	}

	cfg := config.Load()

	// Create HFR client (login will happen lazily on first tool call)
	client := hfr.NewClient()
	client.SetExpectedLogin(cfg.ExpectLogin)
	client.SetAllowUnguarded(cfg.AllowUnguarded)
	if err := client.SetBrowserProfile(cfg.BrowserProfile); err != nil {
		log.Fatal(err)
	}

	// Without credentials, reads are anonymous and the other tools are refused.
	login := hfrmcp.LoginFunc(func() error { return hfr.ErrNoCredentials })
	if cfg.Login == "" || cfg.Passwd == "" {
		fmt.Fprintln(os.Stderr, "HFR: no credentials, read-only")
	} else {
		login = hfrmcp.LazyLogin(func() error {
			fmt.Fprintln(os.Stderr, "HFR: logging in as", cfg.Login)
			err := client.Login(cfg.Login, cfg.Passwd)
			if err != nil {
				fmt.Fprintln(os.Stderr, "HFR: login failed:", err)
			} else {
				fmt.Fprintln(os.Stderr, "HFR: logged in as", cfg.Login)
			}
			return err
		})
	}

	// Create MCP server
	srv := mcp.NewServer(
		&mcp.Implementation{
			Name:    "hfr-mcp",
			Version: hfr.Version,
		},
		nil,
	)

	hfrmcp.RegisterTools(srv, client, login)

	// Run over stdio
	fmt.Fprintln(os.Stderr, "HFR MCP server starting (stdio)")
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("MCP server error: %v", err)
	}
}
