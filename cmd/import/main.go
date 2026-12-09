// Command import loads a year's quiz from a YAML file into the database.
//
//	go run ./cmd/import questions/2026.yaml
//	go run ./cmd/import -check questions/2026.yaml   # validate only
//
// It uses the same DB_DRIVER and DATABASE_URL settings as the server.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/timgrob/grobr-app-backend/internal/config"
	"github.com/timgrob/grobr-app-backend/internal/db"
	"github.com/timgrob/grobr-app-backend/internal/importer"
	"github.com/timgrob/grobr-app-backend/internal/quiz"
)

func main() {
	check := flag.Bool("check", false, "only validate the file, do not touch the database")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: import [-check] <quiz.yaml>\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *check); err != nil {
		fmt.Fprintf(os.Stderr, "import failed:\n%v\n", err)
		os.Exit(1)
	}
}

func run(path string, checkOnly bool) error {
	f, err := importer.ParseFile(path)
	if err != nil {
		return err
	}
	if err := f.Validate(); err != nil {
		return err
	}
	if checkOnly {
		n := 0
		for _, c := range f.Categories {
			n += len(c.Questions)
		}
		fmt.Printf("%s is valid: quiz %d, %d categories, %d questions\n", path, f.Year, len(f.Categories), n)
		return nil
	}

	ctx := context.Background()
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	database, err := db.Open(ctx, cfg.DBDriver, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := database.Migrate(ctx); err != nil {
		return err
	}
	sum, err := importer.Import(ctx, quiz.NewStore(database.DB), f)
	if err != nil {
		return err
	}
	state := "unpublished (set published: true to show it)"
	if f.Published {
		state = "published"
	}
	fmt.Printf("Imported quiz %d: %d categories, %d questions (replaced %d existing), %s\n",
		sum.Year, sum.Categories, sum.Questions, sum.ReplacedQuestions, state)
	return nil
}
