package inspection_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/google/uuid"
	"github.com/shyun-cc/lathe-base/src/api/boot"
	inspection "github.com/shyun-cc/lathe-base/src/api/internal/extensions/example_inspection"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
)

func TestContractAlignment(t *testing.T) {
	server := ghttp.GetServer(t.Name())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	b := boot.RegisterExtensions(server.Group("/"), nil, func(context.Context) (uuid.UUID, error) { return uuid.Nil, errcode.SessionExpired }, nil)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Shutdown() })
	base := fmt.Sprintf("http://127.0.0.1:%d%s", server.GetListenedPort(), inspection.Path)
	for _, route := range []struct{ method, path string }{{"GET", ""}, {"POST", ""}, {"GET", "/id"}, {"PUT", "/id"}, {"POST", "/id/confirm"}, {"POST", "/id/void"}, {"GET", "/id/print"}} {
		req, err := http.NewRequestWithContext(t.Context(), route.method, base+route.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct{ Code int }
		err = json.NewDecoder(res.Body).Decode(&envelope)
		res.Body.Close()
		if err != nil || res.StatusCode != 401 || envelope.Code != int(errcode.SessionExpired) {
			t.Fatalf("%s %s: %d, %d, %v", route.method, route.path, res.StatusCode, envelope.Code, err)
		}
	}
	read := func(path string) string {
		s, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(s)
	}
	web := read("../../../../../apps/web/src/inspection.ts")
	for _, s := range []string{inspection.Path, "perm: '" + b.Perms.ResourceKey + ":view'", b.Perms.ResourceKey + ":print", "ERR_CODE.INSPECTION_VERSION_CONFLICT"} {
		if !strings.Contains(web, s) {
			t.Errorf("missing client mapping %s", s)
		}
	}
	if !strings.Contains(read("../../../../platform-weapp/common/scan-router.ts"), b.Code.Prefix+": '/pages/biz-docs/equipment-inspection/detail'") {
		t.Fatal("missing scan prefix")
	}
	generated := read("../../../../../apps/web/src/generated/errorCodes.gen.ts")
	if !strings.Contains(generated, fmt.Sprintf("INSPECTION_VERSION_CONFLICT: %d", int(errcode.InspectionVersionConflict))) {
		t.Fatal("stale generated client code")
	}
}
