package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"ncclone/internal/config"
	"ncclone/internal/db"
	"ncclone/internal/files"
	"ncclone/internal/users"
	"ncclone/internal/vfs"
)

const userUsage = `usage: ncclone [-config file] user <command>
  list
  add <name> [admin]       new account (admin: also administrator)
  passwd <name>            set a new password (also works for the admin when locked out)
  delete <name>
  enable <name> | disable <name>
  admin <name> on|off
Password: env NCCLONE_PASSWORD, else the first line of stdin (visible while typing on a terminal).
Works with the server stopped or running: it talks to the same database. Deleting a user keeps their files.`

// offline opens the database from the config (creating the data dir and migrating on a fresh install)
// and runs fn on the services, so the commands need no running server and work with one too.
func offline(cfgPath string, fn func(ctx context.Context, us *users.Service, vs *vfs.Service) error) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return err
	}
	d, err := db.Open(cfg.Database.Driver, cfg.Database.DSN)
	if err != nil {
		return err
	}
	defer d.Close()
	ctx := context.Background()
	if err := d.Migrate(ctx); err != nil {
		return err
	}
	fs, err := files.New(ctx, d, cfg.DataDir)
	if err != nil {
		return err
	}
	defer fs.Close()
	us := &users.Service{DB: d, Files: fs}
	return fn(ctx, us, vfs.New(fs, us))
}

// userCmd manages accounts straight in the database.
func userCmd(cfgPath string, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(userUsage)
	}
	return offline(cfgPath, func(ctx context.Context, us *users.Service, _ *vfs.Service) error {
		return userRun(ctx, us, args, in, out)
	})
}

func userRun(ctx context.Context, us *users.Service, args []string, in io.Reader, out io.Writer) error {
	cmd, rest := args[0], args[1:]
	if cmd == "list" {
		all, err := us.List(ctx)
		for _, u := range all {
			fmt.Fprintf(out, "%s\tadmin=%t\tdisabled=%t\t%s\n", u.Username, u.IsAdmin, u.Disabled, u.Email)
		}
		return err
	}
	if len(rest) == 0 || !strings.Contains(" add passwd delete enable disable admin ", " "+cmd+" ") {
		return errors.New(userUsage)
	}
	name := rest[0]
	if cmd == "add" {
		pw, err := password(in)
		if err != nil {
			return err
		}
		_, err = us.Create(ctx, name, "", "", pw, len(rest) > 1 && rest[1] == "admin")
		return err
	}
	u, err := us.ByName(ctx, name)
	if err != nil {
		return err
	}
	if u == nil {
		return users.ErrNotFound
	}
	update := func(admin, disabled bool) error {
		return us.Update(ctx, u.ID, u.DisplayName, u.Email, admin, disabled, u.Quota)
	}
	switch cmd {
	case "passwd":
		pw, err := password(in)
		if err != nil {
			return err
		}
		if err := us.SetPassword(ctx, u.ID, pw); err != nil {
			return err
		}
		return us.RevokeAccess(ctx, u.ID) // signs the account out of every browser and client
	case "delete":
		return us.Delete(ctx, u.ID)
	case "enable":
		return update(u.IsAdmin, false)
	case "disable":
		return update(u.IsAdmin, true)
	case "admin":
		if len(rest) < 2 || (rest[1] != "on" && rest[1] != "off") {
			return errors.New(userUsage)
		}
		return update(rest[1] == "on", u.Disabled)
	}
	return errors.New(userUsage)
}

func password(in io.Reader) (string, error) {
	if pw := os.Getenv("NCCLONE_PASSWORD"); pw != "" {
		return pw, nil
	}
	fmt.Fprint(os.Stderr, "new password: ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no password given")
	}
	return strings.TrimRight(line, "\r\n"), nil
}
