package main

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/glog"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shyun-cc/shw-gf-lib/logging"
	"github.com/shyun-cc/shw-gf-lib/middleware"
	"github.com/shyun-cc/shw-gf-lib/response"
	"github.com/shyun-cc/shw-gf-lib/tracex"
)

func main() {
	ctx := initLogging()
	if err := run(ctx, os.Args[1:]); err != nil {
		glog.Error(ctx, err.Error())
		os.Exit(1)
	}
}

func initLogging() context.Context {
	ctx, processTraceID := tracex.Ensure(context.Background())
	logging.Setup()

	// The public shw-gf-lib formatter omits id when GoFrame logs without a trace.
	formatJSON := glog.GetDefaultHandler()
	glog.SetDefaultHandler(func(ctx context.Context, in *glog.HandlerInput) {
		if in.TraceId == "" {
			in.TraceId = processTraceID
		}
		formatJSON(ctx, in)
	})
	return ctx
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 || (args[0] != "serve" && args[0] != "migrate") {
		return errors.New("usage: lathe {serve|migrate}")
	}

	glog.Info(ctx, "Starting lathe", "command", args[0])
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return errors.New("invalid PostgreSQL connection configuration")
	}
	defer db.Close()

	if args[0] == "migrate" {
		return migrateUp(ctx, db)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return errors.New("PORT must be an integer between 1 and 65535")
	}
	addr := net.JoinHostPort("", port)
	server := ghttp.GetServer("lathe")
	server.SetAddr(addr)
	server.SetDumpRouterMap(false)
	server.Use(middleware.Trace)
	if root := os.Getenv("LATHE_WEB_ROOT"); root != "" {
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			return errors.New("LATHE_WEB_ROOT must point to the built Web directory")
		}
		server.SetServerRoot(root)
	}
	server.BindHandler("GET:/health", func(r *ghttp.Request) {
		response.Success(r, map[string]string{"status": "ok"})
	})
	server.BindHandler("GET:/ready", func(r *ghttp.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			r.Response.WriteHeader(http.StatusServiceUnavailable)
			r.Response.WriteJsonExit(map[string]string{
				"status":  "unavailable",
				"traceId": tracex.FromCtx(ctx),
			})
		}
		response.Success(r, map[string]string{"status": "ready"})
	})
	bindBusiness(server, db, os.Getenv("LATHE_API_TOKEN"))
	if err := server.Start(); err != nil {
		return err
	}
	ghttp.Wait()
	return nil
}
