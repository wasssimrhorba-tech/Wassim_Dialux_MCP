//go:build windows

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/FaintGhost/go-dialux-mcp/internal/desktop"
	"github.com/FaintGhost/go-dialux-mcp/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	log.SetOutput(os.Stderr)
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	root := flag.String("project-root", cwd, "working directory for relative input and output paths")
	appPath := flag.String("dialux-path", "", "DIALux.exe path; auto-discovered when omitted")
	doctor := flag.Bool("doctor", false, "print installation/process information as JSON, then exit")
	version := flag.Bool("version", false, "print server version, then exit")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("unexpected arguments; use --help")
	}
	if *version {
		fmt.Println("dialux-mcp 1.0.0")
		return
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		log.Fatal(err)
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		log.Fatal("--project-root must be an existing directory")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *doctor {
		status, err := (desktop.Desktop{Executable: *appPath}).Status(ctx)
		if err != nil {
			log.Fatal(err)
		}
		out := map[string]any{"dialux": status, "project_root": abs, "transport": "stdio"}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			log.Fatal(err)
		}
		return
	}
	svc := server.New(server.Config{Root: abs, DIALuxPath: *appPath})
	if err := svc.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
