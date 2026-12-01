// Command admin is the operator CLI.
//
//	admin migrate up|down|status
//	admin create-admin --email a@b.c --username owner --name "Full Name"
//	admin seed   (refuses to run when APP_ENV=production)
//	admin seed-remote --site https://shop.example --username owner
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/config"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
)

const usage = `Usage:
  admin migrate up|down|status
  admin create-admin --email EMAIL --username USERNAME --name "FULL NAME"
  admin seed                (development only: demo categories, products, settings)
  admin seed-remote --site URL --username USER
                            (add the demo catalog to a running shop through its admin API)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "migrate":
		err = runMigrate(ctx, os.Args[2:])
	case "create-admin":
		err = runCreateAdmin(ctx, os.Args[2:])
	case "seed":
		err = runSeed(ctx)
	case "seed-remote":
		err = runSeedRemote(ctx, os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func runMigrate(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("migrate needs exactly one of: up, down, status")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := database.Connect(ctx, cfg.DatabaseURL, nil)
	if err != nil {
		return err
	}
	defer pool.Close()
	m, err := database.NewMigrator(pool)
	if err != nil {
		return err
	}
	defer m.Close()

	switch args[0] {
	case "up":
		n, err := m.Up(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("applied %d migration(s)\n", n)
	case "down":
		if err := m.Down(ctx); err != nil {
			return err
		}
		fmt.Println("rolled back 1 migration")
	case "status":
		return m.Status(ctx, os.Stdout)
	default:
		return fmt.Errorf("unknown migrate command %q (want up, down, status)", args[0])
	}
	return nil
}
