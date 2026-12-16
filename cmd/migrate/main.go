// Command migrate applies the embedded goose migrations to POSTGRES_URI; up, down, status, version.
package main

import (
	"database/sql"
	"flag"
	"log"

	"bizMate/db/migrations"
	"bizMate/utils"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	command := flag.String("command", "up", "goose command: up, down, status, version")
	flag.Parse()

	utils.SetupEnv("cmd/migrate/.env.local")

	db, err := sql.Open("pgx", utils.Env.PostgresUrl)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatal(err)
	}
	if err := goose.Run(*command, db, "."); err != nil {
		log.Fatal(err)
	}
}
