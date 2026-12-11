package api

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

// Ablauf- und Backup-Läufe dürfen nur sichtbar/bedienbar sein, wenn ihr Gerät im
// Daten-Scope liegt – die zufällige Lauf-ID allein reicht nicht.
func TestRunsRespectScope(t *testing.T) {
	st, err := store.Open(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.CreateClient(ctx, &model.Client{ID: "c1", Name: "K"}))
	must(st.CreateSite(ctx, &model.Site{ID: "sA", ClientID: "c1", Name: "A"}))
	must(st.CreateSite(ctx, &model.Site{ID: "sB", ClientID: "c1", Name: "B"}))
	for id, site := range map[string]string{"dA": "sA", "dB": "sB"} {
		must(st.CreateDevice(ctx, &model.Device{ID: id, Hostname: "pc-" + id}, auth.HashToken(id)))
		site := site
		must(st.SetDeviceSite(ctx, id, &site))
	}
	must(st.CreateUser(ctx, &model.User{ID: "tech", Username: "tech", Role: model.RoleTech, AuthSource: model.AuthLocal}))
	must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t-tech", UserID: "tech", Label: "x"}, auth.HashToken("tok-tech")))
	must(st.SetUserScope(ctx, "tech", nil, []string{"sB"}))

	// Ablauf-Läufe: einer mit Testgerät in A (fremd), einer in B mit Rollout-Gerät in A.
	flow := &model.Flow{Name: "F"}
	must(st.SaveFlow(ctx, flow))
	foreign := &model.FlowRun{FlowID: flow.ID, FlowName: "F", TestDeviceID: "dA"}
	must(st.CreateFlowRun(ctx, foreign))
	own := &model.FlowRun{FlowID: flow.ID, FlowName: "F", TestDeviceID: "dB"}
	must(st.CreateFlowRun(ctx, own))
	must(st.AddPendingFlowRunDevices(ctx, own.ID, []string{"dA", "dB"}))

	// Backup-Läufe je Standort.
	must(st.CreatePolicy(ctx, &model.Policy{ID: "p1", Name: "P"}))
	bk := &model.PolicyBackup{PolicyID: "p1", Name: "B", Type: "script", Config: map[string]any{}}
	must(st.SaveBackup(ctx, bk))
	runA := &model.BackupRun{BackupID: bk.ID, DeviceID: "dA", TriggerType: "manual", Status: "ok", ScheduledAt: time.Now()}
	must(st.InsertBackupRun(ctx, runA))
	runB := &model.BackupRun{BackupID: bk.ID, DeviceID: "dB", TriggerType: "manual", Status: "ok", ScheduledAt: time.Now()}
	must(st.InsertBackupRun(ctx, runB))

	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")
	call := func(method, path, body string) (int, string) {
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("Authorization", "Bearer tok-tech")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/v1/flow-runs/" + foreign.ID, ""},
		{"POST", "/api/v1/flow-runs/" + foreign.ID + "/test", ""},
		{"POST", "/api/v1/flow-runs/" + foreign.ID + "/rollout", `{"target_type":"devices","device_ids":["dB"]}`},
		{"POST", "/api/v1/flow-runs/" + foreign.ID + "/cancel", ""},
		{"POST", "/api/v1/flow-runs/" + foreign.ID + "/resume", ""},
		{"DELETE", "/api/v1/flow-runs/" + foreign.ID, ""},
		{"GET", "/api/v1/backup-runs/" + runA.ID, ""},
	} {
		// 403 heißt: schon die Rolle darf das nicht (Löschen nur mit Skript-Rechten).
		if code, body := call(c.method, c.path, c.body); code != 404 && code != 403 {
			t.Errorf("%s %s: %d %s – erwartet 404", c.method, c.path, code, body)
		}
	}
	if _, err := st.GetFlowRun(ctx, foreign.ID); err != nil {
		t.Fatalf("fremder Lauf wurde gelöscht: %v", err)
	}

	code, body := call("GET", "/api/v1/flow-runs/"+own.ID, "")
	if code != 200 || !strings.Contains(body, `"dB"`) || strings.Contains(body, `"dA"`) {
		t.Fatalf("eigener Lauf: %d %s – Gerät aus A muss ausgeblendet sein", code, body)
	}
	if code, body := call("GET", "/api/v1/backup-runs/"+runB.ID, ""); code != 200 {
		t.Fatalf("eigener Backup-Lauf: %d %s", code, body)
	}
}
