package transport

import (
    "context"

    "github.com/labstack/echo/v4"

    "sakulab/internal/app"
)

func (a *API) routes(g *echo.Group) {
    customer := func(fn endpoint) echo.HandlerFunc {
        return a.auth("CUSTOMER", false, fn)
    }
    g.GET("/wallet", customer(func(
        c echo.Context, x context.Context, u app.Actor, i, k string,
    ) error {
        return reply(c, 200)(a.S.Wallet(x, u.ID))
    }))
    a.funding(g)
    a.transfers(g)
    a.history(g)
}
