package main

import (
    "log"
    "net/http"
    "os"

    "github.com/labstack/echo/v4"

    "sakulab/internal/config"
    "sakulab/internal/store"
    "sakulab/migrations"
)

func main() {
    cmd := "serve"
    if len(os.Args) > 1 {
        cmd = os.Args[1]
    }
    if cmd == "init" {
        if err := config.Init(); err != nil {
            log.Fatal(err)
        }
        return
    }
    cfg, err := config.Load()
    if err != nil {
        log.Fatal(err)
    }
    if cmd == "migrate" {
        if err := migrations.Run(cfg.MigrationDSN, false); err != nil {
            log.Fatal(err)
        }
        log.Println("schema ready")
        return
    }

    db, err := store.Open(cfg.DSN)
    if err != nil {
        log.Fatal(err)
    }
    defer db.Close()

    e := echo.New()
    e.GET("/healthz", func(c echo.Context) error {
        return c.JSON(200, map[string]string{"status": "ok"})
    })
    e.GET("/readyz", func(c echo.Context) error {
        var count int
        query := "SELECT COUNT(*) FROM accounts WHERE kind='CLEARING'"
        if err := db.Get(&count, query); err != nil || count != 1 {
            return c.NoContent(http.StatusServiceUnavailable)
        }
        return c.JSON(200, map[string]string{"database": "ready"})
    })
    e.Logger.Fatal(e.Start(cfg.Listen))
}
