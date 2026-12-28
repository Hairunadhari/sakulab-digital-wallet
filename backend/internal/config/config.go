package config

import (
  "crypto/rand"
  "encoding/hex"
  "fmt"
  "os"
  "strings"
  "time"

  "github.com/go-sql-driver/mysql"
  "github.com/joho/godotenv"
)

type Config struct {
  DSN, MigrationDSN, Listen, Origin, JWT, Pepper, MockKey, Redis, Broker string
  Local, Secure                                                          bool
}

func get(k, def string) string {
  if s := os.Getenv(k); s != "" {
    return s
  }
  return def
}

func Load() (Config, error) {
  _ = godotenv.Load()
  c := Config{
    Listen:  get("LISTEN", "127.0.0.1:8080"),
    Origin:  get("WEB_ORIGIN", "http://127.0.0.1:3000"),
    JWT:     os.Getenv("JWT_SECRET"),
    Pepper:  os.Getenv("PIN_PEPPER"),
    MockKey: os.Getenv("MOCK_KEY"),
    Redis:   os.Getenv("REDIS_ADDR"),
    Broker:  os.Getenv("AMQP_URL"),
    Local:   os.Getenv("APP_MODE") == "local",
  }
  c.Secure = strings.HasPrefix(c.Origin, "https://")
  if len(c.JWT) < 32 || len(c.Pepper) < 32 || c.Pepper == c.JWT ||
    (c.Local && len(c.MockKey) < 32) ||
    (!c.Secure && !c.Local) {
    return c, fmt.Errorf("check WEB_ORIGIN, APP_MODE and required secrets in .env")
  }
  d := mysql.NewConfig()
  d.User = get("DB_USER", "sakulab")
  d.Passwd = os.Getenv("DB_PASSWORD")
  d.Net = "tcp"
  d.Addr = get("DB_ADDR", "127.0.0.1:3306")
  d.DBName = get("DB_NAME", "sakulab")
  d.ParseTime = true
  d.Timeout = 3 * time.Second
  d.ReadTimeout = 12 * time.Second
  d.WriteTimeout = 8 * time.Second
  d.Params = map[string]string{"time_zone": "'+00:00'"}
  c.DSN = d.FormatDSN()
  d.MultiStatements = true
  c.MigrationDSN = d.FormatDSN()
  return c, nil
}

func Init() error {
  f, e := os.OpenFile(".env", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
  if e != nil {
    return e
  }
  defer f.Close()
  secret := func() string { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }
  _, e = fmt.Fprintf(f, "APP_MODE=local\n"+
    "WEB_ORIGIN=http://127.0.0.1:3000\n"+
    "DB_ADDR=127.0.0.1:3306\n"+
    "DB_NAME=sakulab\n"+
    "DB_USER=sakulab\n"+
    "DB_PASSWORD=%s\n"+
    "JWT_SECRET=%s\n"+
    "PIN_PEPPER=%s\n"+
    "MOCK_KEY=%s\n"+
    "OPERATOR_PASSWORD=%s\n"+
    "BROKER_PASSWORD=%s\n"+
    "GRAFANA_PASSWORD=%s\n", secret(), secret(), secret(), secret(), secret()[:20], secret(), secret()[:20])
  return e
}
