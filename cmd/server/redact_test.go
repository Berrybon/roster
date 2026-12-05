package main

import "testing"

func TestRedactDSN(t *testing.T) {
	for in, want := range map[string]string{
		"postgres://inv:geheim@db:5432/inv?sslmode=require": "postgres://inv:xxxxx@db:5432/inv?sslmode=require",
		"sqlite:///var/lib/roster/inventory.db":             "sqlite:///var/lib/roster/inventory.db",
		"host=db user=inv password=geheim dbname=inv":       "host=db user=inv password=xxxxx dbname=inv",
		"host=db password='ge heim' dbname=inv":             "host=db password=xxxxx dbname=inv",
	} {
		if got := redactDSN(in); got != want {
			t.Errorf("%q → %q, erwartet %q", in, got, want)
		}
	}
}
