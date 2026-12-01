// Package boot wires built-in extensions into a platform server.
package boot

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/google/uuid"
	inspection "github.com/shyun-cc/lathe-base/src/api/internal/extensions/example_inspection"
	"github.com/shyun-cc/lathe-base/src/api/pkg/docslot"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
	"github.com/shyun-cc/shw-gf-lib/response"
)

type Scope = inspection.Scope
type Resolve = inspection.Resolve
type Session func(context.Context) (uuid.UUID, error)

func reply(r *ghttp.Request, data any, err error) {
	if err == nil {
		response.Success(r, data)
		return
	}
	status, code := http.StatusInternalServerError, 500
	var business errcode.Code
	if errors.As(err, &business) {
		code = int(business)
		status = code / 100
	} else if errors.Is(err, sql.ErrNoRows) {
		status, code = 404, 404
	}
	r.Response.WriteHeader(status)
	response.Error(r, http.StatusText(status), code)
}
func RegisterExtensions(group *ghttp.RouterGroup, db *sql.DB, session Session, resolve Resolve) docslot.DocBundle {
	m := inspection.Module{DB: db, Resolve: resolve}
	bind := func(method, path, action string) {
		register := map[string]func(string, any, ...any) *ghttp.RouterGroup{"GET": group.GET, "PUT": group.PUT, "POST": group.POST}[method]
		register(inspection.Path+path, func(r *ghttp.Request) {
			ctx := r.Context()
			actor, err := session(ctx)
			if err != nil || actor == uuid.Nil {
				reply(r, nil, errcode.SessionExpired)
				return
			}
			var id uuid.UUID
			if path != "" {
				id, err = uuid.Parse(r.GetRouter("id").String())
				if err != nil {
					reply(r, nil, errcode.InvalidInput)
					return
				}
			}
			var data any
			switch action {
			case "view":
				if path == "" {
					var after uuid.UUID
					if raw := r.GetQuery("after").String(); raw != "" {
						after, err = uuid.Parse(raw)
						if err != nil {
							reply(r, nil, errcode.InvalidInput)
							return
						}
					}
					data, err = m.List(ctx, actor, after)
				} else {
					data, err = m.Read(ctx, actor, id)
				}
			case "print":
				data, err = m.FetchAuthorizedProjection(ctx, id)
			default:
				key, e := uuid.Parse(r.Header.Get("Idempotency-Key"))
				if e != nil {
					reply(r, nil, errcode.InvalidInput)
					return
				}
				var in inspection.Mutation
				if e = json.Unmarshal(r.GetBody(), &in); e != nil {
					reply(r, nil, errcode.InvalidInput)
					return
				}
				data, err = m.Mutate(ctx, actor, key, id, action, in)
			}
			reply(r, data, err)
		})
	}
	bind("GET", "", "view")
	bind("GET", "/{id}", "view")
	bind("GET", "/{id}/print", "print")
	bind("POST", "", "create")
	bind("PUT", "/{id}", "update")
	bind("POST", "/{id}/confirm", "confirm")
	bind("POST", "/{id}/void", "void")
	return m.Bundle()
}
