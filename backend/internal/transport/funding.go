package transport

import (
  "context"

  "github.com/google/uuid"
  "github.com/labstack/echo/v4"

  "sakulab/internal/app"
  d "sakulab/internal/domain"
)

func (a *API) funding(g *echo.Group) {
  customer := func(fn endpoint) echo.HandlerFunc { return a.auth("CUSTOMER", false, fn) }
  write := func(fn endpoint) echo.HandlerFunc { return a.auth("CUSTOMER", true, fn) }
  s := a.S
  if a.S.C.Local {
    g.POST("/mock/payment-events", func(c echo.Context) error {
      if !app.Equal(a.S.C.MockKey, c.Request().Header.Get("X-Mock-Key")) {
        return d.Unauthenticated
      }
      var in app.Event
      if err := read(c, &in); err != nil {
        return err
      }
      result, er := a.S.Receive(c.Request().Context(), in)
      return reply(c, 200)(map[string]string{"outcome": result}, er)
    })
  }
  g.POST(
    "/top-ups",
    write(func(c echo.Context, x context.Context, u app.Actor, i, k string) error {
      var in struct{ Amount int64 }
      if e := read(c, &in); e != nil {
        return e
      }
      return reply(c, 201)(s.CreateTopUp(x, u.ID, k, in.Amount))
    }),
  )
  g.GET(
    "/top-ups/:id",
    customer(func(c echo.Context, x context.Context, u app.Actor, i, k string) error {
      return reply(c, 200)(s.TopUp(x, u.ID, i))
    }),
  )
  // This convenience endpoint is never registered outside the local simulator.
  if s.C.Local {
    g.POST(
      "/top-ups/:id/simulate",
      customer(func(c echo.Context, x context.Context, u app.Actor, i, k string) error {
        var in struct{ Result string }
        if e := read(c, &in); e != nil {
          return e
        }
        f, e := s.TopUp(x, u.ID, i)
        if e != nil {
          return e
        }
        n := f.Amount
        if in.Result == "MISMATCH" {
          n++
          if n > 1000000 {
            n -= 2
          }
          in.Result = "SUCCEEDED"
        }
        _, e = s.Receive(
          x,
          app.Event{
            ID:       "web-" + uuid.NewString(),
            Ref:      f.Ref,
            Amount:   n,
            Currency: "IDR",
            Result:   in.Result,
          },
        )
        if e != nil {
          return e
        }
        return reply(c, 200)(s.TopUp(x, u.ID, i))
      }),
    )
  }

}
