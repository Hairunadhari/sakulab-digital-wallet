package migrations

import (
  "embed"
  "errors"

  "github.com/golang-migrate/migrate/v4"
  mysql "github.com/golang-migrate/migrate/v4/database/mysql"
  "github.com/golang-migrate/migrate/v4/source/iofs"
  "github.com/jmoiron/sqlx"
)

//go:embed *.sql
var files embed.FS

// Run uses a dedicated pool because multi-statements are only needed for migrations.
func Run(dsn string, down bool) error {
  db, err := sqlx.Open("mysql", dsn)
  if err != nil {
    return err
  }
  defer db.Close()
  driver, err := mysql.WithInstance(db.DB, &mysql.Config{})
  if err != nil {
    return err
  }
  src, err := iofs.New(files, ".")
  if err != nil {
    return err
  }
  m, err := migrate.NewWithInstance("iofs", src, "mysql", driver)
  if err != nil {
    return err
  }
  defer m.Close()
  if down {
    err = m.Steps(-1)
  } else {
    err = m.Up()
  }
  if errors.Is(err, migrate.ErrNoChange) {
    return nil
  }
  return err
}
