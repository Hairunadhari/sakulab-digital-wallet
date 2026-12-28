package transport

import (
  "context"
  "strconv"

  "github.com/labstack/echo/v4"

  "sakulab/internal/app"
  d "sakulab/internal/domain"
)

func (a *API) history(g *echo.Group) {
  customer := func(fn endpoint) echo.HandlerFunc { return a.auth("CUSTOMER", false, fn) }

  s := a.S
  list := func(c echo.Context, x context.Context, u app.Actor, i, k string) error {
    n := 20
    if q := c.QueryParam("limit"); q != "" {
      n, _ = strconv.Atoi(q)
    }
    cur := c.QueryParam("cursor")
    if n < 1 || n > 50 || len(cur) > 512 {
      return d.Invalid
    }
    if u.Role == "OPERATOR" {
      return reply(
        c,
        200,
      )(
        s.Reviews(x, u.ID, c.Response().Header().Get("X-Request-ID"), cur, n),
      )
    }
    return reply(c, 200)(s.History(x, u.ID, cur, n))
  }
  g.GET("/transactions", customer(list))
  g.GET("/ops/reviews", a.auth("OPERATOR", false, list))
}
