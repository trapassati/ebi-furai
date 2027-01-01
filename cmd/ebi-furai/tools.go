package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/trapassati/ebi-furai/internal/backup"
	"github.com/trapassati/ebi-furai/internal/config"
	"github.com/trapassati/ebi-furai/internal/db"
	"github.com/trapassati/ebi-furai/internal/store"
	"github.com/trapassati/ebi-furai/internal/update"
)

// healthcheck is used by the Docker HEALTHCHECK (the image has no curl) and
// by scripts/install.sh, to know whether an update works.
func healthcheck() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.ListenAddr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// runBackup makes a backup now. With no argument it is one of the automatic
// backups (compressed, in BACKUP_DIR, rotated with the others); with a path
// it writes a plain copy of the database there. Both are consistent while
// the server is running (VACUUM INTO).
func runBackup(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	conn, err := db.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()
	if len(args) == 0 || args[0] == "" {
		info, err := backup.NewManager(conn, cfg.BackupDir, cfg.BackupDaily, cfg.BackupWeekly, cfg.Location).Create(context.Background())
		if err != nil {
			return err
		}
		fmt.Println(filepath.Join(cfg.BackupDir, info.Name))
		return nil
	}
	dest := args[0]
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("%s already exists", dest)
	}
	if _, err := conn.Exec(`VACUUM INTO ?`, dest); err != nil {
		return err
	}
	fmt.Println(dest)
	return nil
}

// reset2FA turns off the two-step verification of a user who lost the
// phone and the recovery codes (also for the admin, who has nobody else to
// ask): docker compose exec ebi-furai /ebi-furai reset-2fa <user>
func reset2FA(args []string) error {
	if len(args) != 1 || args[0] == "" {
		return fmt.Errorf("usage: reset-2fa <user>")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	conn, err := db.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()
	st := store.New(conn)
	id, err := st.UserIDByName(args[0])
	if err != nil {
		return fmt.Errorf("user %q: %w", args[0], err)
	}
	if err := st.DisableTOTP(id); err != nil {
		return err
	}
	fmt.Printf("two-step verification turned off for %s\n", args[0])
	return nil
}

// verifyRelease checks the signature of a new version: the program already
// installed decides whether to trust the next one. Without arguments it lists
// the keys it trusts.
func verifyRelease(args []string) error {
	if len(args) == 0 {
		keys, err := update.ReleaseKeys()
		for _, k := range keys {
			fmt.Println(k)
		}
		return err
	}
	if len(args) != 2 {
		return errors.New("use: verify-release <file> <signature>")
	}
	message, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	signature, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	return update.VerifyRelease(message, signature)
}
