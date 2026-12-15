package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	homebase "github.com/localitas/localitas-app-homebase"
	"github.com/localitas/localitas-go"
	"github.com/urfave/cli/v3"
)

var (
	version = "dev"
	commit  = "unknown"
)

func envOrFileToken() string {
	if t := os.Getenv("LOCALITAS_API_TOKEN"); t != "" {
		return t
	}
	return client.DefaultToken()
}

func main() {
	app := &cli.Command{
		Name:    "homebase-server",
		Usage:   "Homebase IoT control panel",
		Version: version + " (" + commit + ")",
		Commands: []*cli.Command{
			serveCommand(),
			migrateCommand(),
		},
		DefaultCommand: "serve",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return serveAction(ctx, cmd)
		},
	}

	if err := app.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

func commonFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "listen", Value: "127.0.0.1:0", Usage: "listen address (core reaches the app over loopback; a container passes :8000)"},
		&cli.StringFlag{Name: "core-url", Value: client.DefaultCoreURL(), Usage: "base URL of the Localitas core API"},
		&cli.StringFlag{Name: "base-path", Value: "/", Usage: "URL prefix for <base href>"},
		&cli.StringFlag{Name: "token", Value: envOrFileToken(), Usage: "bearer token for API calls"},
		&cli.StringFlag{Name: "sidecar-url", Usage: "URL of the Matter sidecar (default: through core, as the app homebase-matter)"},
		&cli.StringFlag{Name: "hap-pin", Value: "00102003", Usage: "HomeKit pairing PIN"},
	}
}

func newClient(cmd *cli.Command) *client.Client {
	c := client.New(cmd.String("core-url"))
	if t := cmd.String("token"); t != "" {
		c = c.WithToken(t)
	}
	return c
}

// startPlugins starts following core for plugins, trying again while core
// is not up yet (homebase can start before it).
func startPlugins(ctx context.Context, plugins *homebase.PluginRegistry) {
	wait := time.Second
	for {
		err := plugins.Start(ctx)
		if err == nil {
			return
		}
		slog.Warn("plugins not followed yet; trying again", "retry_in", wait, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(2*wait, 30*time.Second)
	}
}

func serveCommand() *cli.Command {
	return &cli.Command{
		Name:   "serve",
		Usage:  "Start the Homebase server",
		Flags:  commonFlags(),
		Action: serveAction,
	}
}

func serveAction(ctx context.Context, cmd *cli.Command) error {
	coreURL := cmd.String("core-url")
	basePath := cmd.String("base-path")
	token := cmd.String("token")
	sidecarURL := cmd.String("sidecar-url")
	if sidecarURL == "" {
		sidecarURL = homebase.MatterThroughCore(coreURL)
	}
	hapPin := cmd.String("hap-pin")
	c := newClient(cmd)

	a := homebase.New(c, basePath, sidecarURL)
	a.Sidecar.SetToken(token)

	dbID, err := a.Install(ctx)
	if err != nil {
		return fmt.Errorf("install: %w", err)
	}
	slog.Info("database ready", "db_id", dbID)

	if err := a.InitStore(coreURL, dbID, token); err != nil {
		return fmt.Errorf("init store: %w", err)
	}
	defer a.Store.Close()

	hapBridge := homebase.NewHAPBridge(a.Sidecar, a.Store, hapPin)
	a.HAP = hapBridge

	hapCtx, hapCancel := context.WithCancel(ctx)
	defer hapCancel()
	if err := hapBridge.Start(hapCtx); err != nil {
		slog.Error("HAP bridge failed to start", "error", err)
	} else {
		slog.Info("HAP bridge started", "pin", hapPin)
	}

	plugins := homebase.NewPluginRegistry(c, coreURL, a.Store, hapBridge)
	a.Plugins = plugins
	go startPlugins(hapCtx, plugins)

	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	mux.HandleFunc("GET /health.json", homebase.HandleHealth)
	mux.HandleFunc("GET /roles.json", homebase.HandleRoles)

	ln, err := net.Listen("tcp", cmd.String("listen"))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	fmt.Printf("homebase-server listening on http://localhost:%d\n", addr.Port)

	announcement := c.Announce(ln)

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		slog.Info("shutting down")
		hapCancel()
		if err := announcement.Withdraw(); err != nil {
			slog.Warn("withdraw from core failed", "error", err)
		}
		os.Exit(0)
	}()

	return http.Serve(ln, mux)
}

func migrateCommand() *cli.Command {
	return &cli.Command{
		Name:  "migrate",
		Usage: "Run database migrations without starting the server",
		Flags: commonFlags(),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			c := newClient(cmd)
			a := homebase.New(c, "/", homebase.MatterThroughCore(cmd.String("core-url")))
			dbID, err := a.Install(ctx)
			if err != nil {
				return fmt.Errorf("migrate: %w", err)
			}
			slog.Info("migrations complete", "db_id", dbID)
			return nil
		},
	}
}
