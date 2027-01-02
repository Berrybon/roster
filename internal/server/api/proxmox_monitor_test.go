package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

func TestProxmoxMonitorPoll(t *testing.T) {
	fresh := time.Now().Add(-3 * time.Hour).Unix()
	fail := false
	pveSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api2/json/cluster/resources":
			if r.URL.Query().Get("type") == "storage" {
				fmt.Fprint(w, `{"data":[{"type":"storage","node":"pve1","storage":"pbs","content":"backup","shared":1,"status":"available"}]}`)
				return
			}
			fmt.Fprint(w, `{"data":[{"type":"lxc","node":"pve1","vmid":100,"name":"dns","status":"running"},{"type":"qemu","node":"pve1","vmid":101,"name":"db","status":"running"}]}`)
		case "/api2/json/nodes/pve1/storage/pbs/content":
			fmt.Fprintf(w, `{"data":[{"volid":"pbs:backup/ct/100/x","vmid":100,"ctime":%d,"size":1000}]}`, fresh)
		case "/api2/json/version":
			fmt.Fprint(w, `{"data":{"version":"8.3.1"}}`)
		default:
			fmt.Fprint(w, `{"data":[]}`)
		}
	}))
	defer pveSrv.Close()

	st, err := store.Open(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	h := &model.ProxmoxHost{ID: "h1", Name: "pve", BaseURL: pveSrv.URL, TokenID: "ro@pve!mon", TokenSecret: "s"}
	if err := st.CreateProxmoxHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	rules := model.ProxmoxMonitorRules{MaxAgeHours: 26, IncludeStopped: true}
	if err := st.SetProxmoxMonitor(ctx, "h1", true, rules); err != nil {
		t.Fatal(err)
	}
	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")

	s.pollProxmoxHost(ctx, "h1")
	got, err := st.GetProxmoxHost(ctx, "h1")
	if err != nil {
		t.Fatal(err)
	}
	if got.MonitorStatus != "failing" || !strings.Contains(got.MonitorOutput, "101 db (kein Backup)") || len(got.Guests) != 2 || got.PVEVersion != "8.3.1" {
		t.Fatalf("Stand: %+v", got)
	}

	// Abruf scheitert: Fehler merken, letzter Gäste-Stand bleibt.
	fail = true
	s.pollProxmoxHost(ctx, "h1")
	got, _ = st.GetProxmoxHost(ctx, "h1")
	if got.MonitorStatus != "unknown" || !strings.Contains(got.MonitorError, "403") || len(got.Guests) != 2 {
		t.Fatalf("nach Fehler: %+v", got)
	}

	// Ausschalten leert den Stand.
	if err := st.SetProxmoxMonitor(ctx, "h1", false, rules); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetProxmoxHost(ctx, "h1")
	if got.Monitor || got.MonitorStatus != "" || len(got.Guests) != 0 {
		t.Fatalf("aus: %+v", got)
	}
}
