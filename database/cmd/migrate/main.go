// Command migrate applies (up) or reverts (down) every migration in migrations/ to the
// database DATABASE_URL names. Run it from the database/ folder.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func main() {
	dir := flag.String("path", "migrations", "folder holding the migration files")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: DATABASE_URL=postgres://… migrate [-path dir] up|down")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 || (flag.Arg(0) != "up" && flag.Arg(0) != "down") {
		flag.Usage()
		os.Exit(2)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	m, err := migrate.New("file://"+*dir, url)
	if err != nil {
		log.Fatal(err)
	}
	defer m.Close()

	if flag.Arg(0) == "up" {
		err = m.Up()
	} else {
		err = m.Down()
	}
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatalf("migrate %s: %v", flag.Arg(0), err)
	}
	version, dirty, err := m.Version()
	switch {
	case errors.Is(err, migrate.ErrNilVersion):
		log.Printf("migrate %s: done, no migration applied", flag.Arg(0))
	case err != nil:
		log.Fatal(err)
	default:
		log.Printf("migrate %s: done, at version %d (dirty %v)", flag.Arg(0), version, dirty)
	}
}
