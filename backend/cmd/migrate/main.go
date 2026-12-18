package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

func main() {
	var migrationsDir string
	flag.StringVar(&migrationsDir, "path", "./migrations", "migrations directory")
	flag.Parse()

	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: migrate [-path ./migrations] up|down|version|bridge-preview")
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()
	command := flag.Arg(0)

	switch command {
	case "bridge-preview":
		if err := database.BridgePreview(ctx, cfg.DatabaseURL, migrationsDir); err != nil {
			fmt.Fprintf(os.Stderr, "preview bridge error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Preview schema reconciled. Run migrate up before starting the API.")
	case "up":
		if err := database.Up(ctx, cfg.DatabaseURL, migrationsDir); err != nil {
			fmt.Fprintf(os.Stderr, "migrate up error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("migrations applied")
	case "down":
		if err := database.Down(ctx, cfg.DatabaseURL, migrationsDir); err != nil {
			fmt.Fprintf(os.Stderr, "migrate down error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("migration reverted")
	case "version":
		version, dirty, err := database.Version(ctx, cfg.DatabaseURL, migrationsDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "migrate version error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("version=%d dirty=%t\n", version, dirty)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q; expected up, down, or version\n", command)
		os.Exit(1)
	}
}
