package main

import (
	"context"
	"database/sql"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shyun-cc/lathe-base/src/api/schema"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "migrate" || os.Getenv("DATABASE_URL") == "" {
		log.Fatal("usage: set DATABASE_URL and run core migrate")
	}
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := schema.Up(context.Background(), db); err != nil {
		log.Fatal(err)
	}
}
