package pbs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakePBS liefert aufgezeichnete Antworten (PBS 4.2, Testumgebung) aus.
func fakePBS(t *testing.T, over map[string]string) *httptest.Server {
	now := time.Now().Unix()
	ts := func(off int64) string { return itoa(now - off) }
	resp := map[string]string{
		"/version":                `{"version":"4.2","release":"0"}`,
		"/status/datastore-usage": `[{"store":"test","total":1000,"used":300,"avail":700},{"store":"offsite","total":1000,"used":900,"avail":100}]`,
		"/admin/gc":               `[{"store":"test","last-run-state":"OK","last-run-endtime":` + ts(3600) + `,"pending-bytes":5},{"store":"offsite"}]`,
		"/admin/datastore/test/snapshots": `[{"backup-type":"ct","backup-id":"100","backup-time":` + ts(7200) + `,"verification":{"state":"ok"}},
			{"backup-type":"ct","backup-id":"100","backup-time":` + ts(90000) + `,"verification":{"state":"failed"}},
			{"backup-type":"vm","backup-id":"200","backup-time":` + ts(100) + `}]`,
		"/admin/datastore/offsite/snapshots": `[]`,
		"/admin/verify":                      `[{"id":"verify-test","store":"test","schedule":"daily","last-run-state":"OK","last-run-endtime":` + ts(600) + `}]`,
		"/admin/sync":                        `[{"id":"sync-offsite","store":"offsite","remote":"self","remote-store":"test","last-run-state":"connection error","last-run-endtime":` + ts(600) + `}]`,
		"/admin/prune":                       `[{"id":"old","store":"test","last-run-endtime":` + ts(10*86400) + `}]`,
	}
	for k, v := range over {
		resp[k] = v
	}
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PBSAPIToken=roster@pbs!monitor:geheim" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := resp[strings.TrimPrefix(r.URL.Path, "/api2/json")]
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"data":` + body + `}`))
	}))
}

func itoa(v int64) string { b, _ := json.Marshal(v); return string(b) }

func TestCollectAndEval(t *testing.T) {
	srv := fakePBS(t, nil)
	defer srv.Close()
	get := HTTPGetter(API{BaseURL: srv.URL, TokenID: "roster@pbs!monitor", TokenSecret: "geheim"})
	st, err := Collect(context.Background(), get)
	if err != nil {
		t.Fatal(err)
	}
	if st.Version != "4.2" || len(st.Datastores) != 2 || len(st.Jobs) != 3 {
		t.Fatalf("stand: %+v", st)
	}
	d := st.Datastores[1] // sortiert: offsite, test
	if d.Name != "test" || d.Groups != 2 || d.Snapshots != 3 || d.VerifyFailed != 1 || d.Unverified != 1 || d.UsedPct != 30 || d.GCState != "OK" {
		t.Fatalf("test: %+v", d)
	}
	if st.Jobs[0].Kind != "verify" || st.Jobs[1].Kind != "sync" || st.Jobs[1].Remote != "self:test" {
		t.Fatalf("jobs: %+v", st.Jobs)
	}
	status, out := Eval(DefaultRules(), st, time.Now())
	for _, want := range []string{"offsite: 90 % belegt", "1 Snapshot(s) mit fehlgeschlagener Verifikation (ct/100", "Sync-Job sync-offsite (offsite): fehlgeschlagen: connection error", "Prune-Job old (test): letzter Lauf vor 10 Tagen"} {
		if !strings.Contains(out, want) {
			t.Errorf("fehlt %q in %q", want, out)
		}
	}
	if status != "failing" || strings.Contains(out, "Garbage") {
		t.Fatalf("%s: %s", status, out)
	}
	// Ausnahmen und abgeschaltete Regeln: alles grün.
	r := Rules{Exclude: "offsite, old"}
	st.Datastores[1].VerifyFailed = 0
	if status, out = Eval(r, st, time.Now()); status != "passing" {
		t.Fatalf("mit Ausnahmen: %s", out)
	}
}

func TestCollectErrors(t *testing.T) {
	srv := fakePBS(t, nil)
	defer srv.Close()
	_, err := Collect(context.Background(), HTTPGetter(API{BaseURL: srv.URL, TokenID: "roster@pbs!monitor", TokenSecret: "falsch"}))
	if err == nil || !strings.Contains(err.Error(), "Token ungültig") {
		t.Fatalf("falscher token: %v", err)
	}
	// Snapshots ohne Recht: Datastore meldet den Fehler, Abruf als Ganzes klappt.
	srv2 := fakePBS(t, map[string]string{"/status/datastore-usage": `[{"store":"geheim","total":10,"used":1}]`})
	defer srv2.Close()
	st, err := Collect(context.Background(), HTTPGetter(API{BaseURL: srv2.URL, TokenID: "roster@pbs!monitor", TokenSecret: "geheim"}))
	if err != nil || !strings.Contains(st.Datastores[0].Error, "Benutzer UND der Token") {
		t.Fatalf("%v %+v", err, st)
	}
	if status, out := Eval(DefaultRules(), st, time.Now()); status != "failing" || !strings.Contains(out, "geheim: nicht lesbar") {
		t.Fatal(out)
	}
}

func TestNormalize(t *testing.T) {
	if Normalize("pbs1") != "https://pbs1:8007" || Normalize("https://pbs1:8007/api2/json/") != "https://pbs1:8007" {
		t.Fatal(Normalize("pbs1"))
	}
}
