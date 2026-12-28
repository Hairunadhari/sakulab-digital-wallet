// Package ports defines the query and atomic write capabilities needed by use cases.
package ports

import (
  "context"
  "database/sql"
)

type Tx interface {
  Get(dest any, query string, args ...any) error
  Exec(query string, args ...any) error
}
type Database interface {
  GetContext(context.Context, any, string, ...any) error
  SelectContext(context.Context, any, string, ...any) error
  ExecContext(context.Context, string, ...any) (sql.Result, error)
  Write(context.Context, func(Tx) error) error
  IsDuplicate(error) bool
}
