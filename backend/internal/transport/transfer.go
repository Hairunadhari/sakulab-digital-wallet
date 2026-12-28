package transport

import (
  "context"

  "github.com/labstack/echo/v4"

  "sakulab/internal/app"
)

func (a *API) transfers(g *echo.Group) {
  customer := func(fn endpoint) echo.HandlerFunc { return a.auth("CUSTOMER", false, fn) }
  write := func(fn endpoint) echo.HandlerFunc { return a.auth("CUSTOMER", true, fn) }
  s := a.S
  g.POST(
    "/transfer-intents",
    write(func(c echo.Context, x context.Context, u app.Actor, i, k string) error {
      var in struct {
        Recipient string
        Amount    int64
      }
      if e := read(c, &in); e != nil {
        return e
      }
      return reply(c, 201)(s.CreateIntent(x, u.ID, k, in.Recipient, in.Amount))
    }),
  )
  g.GET(
    "/transfer-intents/:id",
    customer(func(c echo.Context, x context.Context, u app.Actor, i, k string) error {
      return reply(c, 200)(s.Intent(x, u.ID, i))
    }),
  )
  g.POST(
    "/transfer-intents/:id/confirm",
    write(func(c echo.Context, x context.Context, u app.Actor, i, k string) error {
      var in struct{ Pin string }
      if e := read(c, &in); e != nil {
        return e
      }
      return reply(c, 200)(s.Confirm(x, u, k, i, in.Pin))
    }),
  )
  g.GET(
    "/transactions/:id",
    customer(func(c echo.Context, x context.Context, u app.Actor, i, k string) error {
      return reply(c, 200)(s.Receipt(x, u.ID, i))
    }),
  )

}
