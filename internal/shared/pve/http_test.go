package pve

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPGetterAndInventory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=mon@pve!ro=geheim" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path + "?" + r.URL.RawQuery {
		case "/api2/json/cluster/resources?type=vm":
			w.Write([]byte(`{"data":[{"type":"lxc","node":"pve1","vmid":100,"name":"dns","status":"running"}]}`))
		case "/api2/json/version?":
			w.Write([]byte(`{"data":{"version":"8.3.1"}}`))
		case "/api2/json/cluster/backup-info/not-backed-up?":
			w.Write([]byte(`{"data":[{"vmid":100}]}`))
		default:
			w.Write([]byte(`{"data":[]}`))
		}
	}))
	defer srv.Close()
	c := &Collector{Get: HTTPGetter(API{BaseURL: srv.URL, TokenID: "mon@pve!ro", TokenSecret: "geheim"})}
	info, err := c.Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != "8.3.1" || len(info.Guests) != 1 || info.Guests[0].BackupJob == nil || *info.Guests[0].BackupJob {
		t.Fatalf("info = %+v", info)
	}
	bad := &Collector{Get: HTTPGetter(API{BaseURL: srv.URL, TokenID: "x", TokenSecret: "y"})}
	if _, err := bad.Inventory(context.Background()); err == nil {
		t.Fatal("falscher Token muss scheitern")
	}
	if Normalize("pve1") != "https://pve1:8006" || Normalize("https://pve1:8006/api2/json/") != "https://pve1:8006" {
		t.Fatal("Normalize")
	}
}
