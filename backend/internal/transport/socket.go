package transport

import (
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

func (a *API) socket(c echo.Context) error {
	up := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == a.S.C.Origin },
	}
	conn, e := up.Upgrade(c.Response(), c.Request(), nil)
	if e != nil {
		return nil
	}
	defer conn.Close()
	conn.SetReadLimit(2048)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var msg struct{ Token string }
	if conn.ReadJSON(&msg) != nil {
		return nil
	}
	ctx := c.Request().Context()
	actor, e := a.S.Authorize(ctx, msg.Token)
	if e != nil || actor.Role != "CUSTOMER" {
		return nil
	}
	ch, stop := a.Hub.Subscribe(actor.ID)
	if conn.WriteJSON(map[string]string{"type": "ready"}) != nil {
		stop()
		return nil
	}
	defer stop()
	_ = conn.SetReadDeadline(time.Time{})
	closed := make(chan struct{})
	go func() { defer close(closed); _, _, _ = conn.ReadMessage() }()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		kind := "ping"
		select {
		case <-closed:
			return nil
		case <-ctx.Done():
			return nil
		case <-tick.C:
		case <-ch:
			kind = "changed"
		}
		if _, e := a.S.Authorize(ctx, msg.Token); e != nil {
			return nil
		}
		_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if conn.WriteJSON(map[string]string{"type": kind}) != nil {
			return nil
		}
	}
}
