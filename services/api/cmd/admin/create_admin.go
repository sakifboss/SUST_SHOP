package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/config"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/security"
)

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,31}$`)

type adminInput struct {
	Email, Username, Name string
}

func (in *adminInput) normalize() error {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	in.Name = strings.TrimSpace(in.Name)

	addr, err := mail.ParseAddress(in.Email)
	if err != nil || addr.Address != in.Email || len(in.Email) > 254 {
		return errors.New("--email is not a valid email address")
	}
	if !usernameRe.MatchString(in.Username) {
		return errors.New("--username must be 3-32 chars: a-z, 0-9, dot, underscore, dash (start with a letter or digit)")
	}
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 100 {
		return errors.New("--name must be 2-100 characters")
	}
	return nil
}

func validatePassword(pw string) error {
	n := utf8.RuneCountInString(pw)
	if n < security.MinPasswordLength {
		return fmt.Errorf("password must be at least %d characters", security.MinPasswordLength)
	}
	if len(pw) > security.MaxPasswordLength {
		return fmt.Errorf("password must be at most %d bytes", security.MaxPasswordLength)
	}
	if strings.TrimSpace(pw) != pw {
		return errors.New("password must not start or end with spaces")
	}
	return nil
}

// readPassword reads the password twice. On a terminal input is not echoed;
// when stdin is piped (scripts, CI), two lines are read instead.
func readPassword(in *os.File, out io.Writer) (string, error) {
	fd := int(in.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(out, "Password (min 12 chars): ")
		p1, err := term.ReadPassword(fd)
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		fmt.Fprint(out, "Repeat password: ")
		p2, err := term.ReadPassword(fd)
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		if string(p1) != string(p2) {
			return "", errors.New("passwords do not match")
		}
		return string(p1), nil
	}
	sc := bufio.NewScanner(in)
	var lines []string
	for len(lines) < 2 && sc.Scan() {
		lines = append(lines, strings.TrimRight(sc.Text(), "\r"))
	}
	if len(lines) < 2 {
		return "", errors.New("stdin is not a terminal: provide the password on two lines")
	}
	if lines[0] != lines[1] {
		return "", errors.New("passwords do not match")
	}
	return lines[0], nil
}

func runCreateAdmin(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	var in adminInput
	fs.StringVar(&in.Email, "email", "", "admin email (required)")
	fs.StringVar(&in.Username, "username", "", "admin username (required)")
	fs.StringVar(&in.Name, "name", "", "full name (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := in.normalize(); err != nil {
		return err
	}

	pw, err := readPassword(os.Stdin, os.Stderr)
	if err != nil {
		return err
	}
	if err := validatePassword(pw); err != nil {
		return err
	}
	hash, err := security.HashPassword(pw)
	if err != nil {
		return err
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

	var id int64
	err = pool.QueryRow(ctx,
		`INSERT INTO admin_users (email, username, full_name, password_hash) VALUES ($1, $2, $3, $4) RETURNING id`,
		in.Email, in.Username, in.Name, hash).Scan(&id)
	if database.IsUniqueViolation(err, "") {
		return errors.New("an admin with this email or username already exists")
	}
	if err != nil {
		return fmt.Errorf("insert admin: %w", err)
	}
	fmt.Printf("created admin #%d (%s / %s)\n", id, in.Email, in.Username)
	return nil
}
