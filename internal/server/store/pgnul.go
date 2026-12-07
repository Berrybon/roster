package store

import (
	"context"
	"database/sql/driver"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5/stdlib"
)

// Agenten liefern teils Zeichenketten mit Null-Byte (Registry-Werte, DMI/SMBIOS, Ausgaben
// von Programmen). SQLite speichert sie unverändert, PostgreSQL lehnt 0x00 in TEXT ab
// („ungültige Byte-Sequenz für Kodierung UTF8: 0x00“, Discussion #16) – der ganze Checkin
// scheiterte. Statt jede Schreibstelle einzeln abzusichern, entfernt die Verbindung
// Null-Bytes aus jedem String-Argument. database/sql reicht jedes Argument (auch von
// vorbereiteten Anweisungen und Transaktionen) durch CheckNamedValue der Verbindung.

// nulStrippingConnector liefert pgx-Verbindungen, die Null-Bytes aus Argumenten entfernen.
type nulStrippingConnector struct{ driver.Connector }

func (c nulStrippingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if pc, ok := conn.(*stdlib.Conn); ok {
		return nulStrippingConn{pc}, nil
	}
	return conn, nil
}

// nulStrippingConn bettet *stdlib.Conn ein, damit alle Treiber-Schnittstellen (ExecerContext,
// QueryerContext, ConnBeginTx, SessionResetter …) erhalten bleiben.
type nulStrippingConn struct{ *stdlib.Conn }

func (c nulStrippingConn) CheckNamedValue(nv *driver.NamedValue) error {
	nv.Value = stripNul(nv.Value)
	return c.Conn.CheckNamedValue(nv)
}

// stripNul entfernt Null-Bytes aus Strings, *string und benannten String-Typen; alles
// andere bleibt unverändert.
func stripNul(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if strings.IndexByte(x, 0) >= 0 {
			return strings.ReplaceAll(x, "\x00", "")
		}
		return x
	case *string:
		if x != nil && strings.IndexByte(*x, 0) >= 0 {
			s := strings.ReplaceAll(*x, "\x00", "")
			return &s
		}
		return x
	}
	if _, ok := v.(driver.Valuer); ok {
		return v
	}
	if rv := reflect.ValueOf(v); rv.Kind() == reflect.String && strings.IndexByte(rv.String(), 0) >= 0 {
		return strings.ReplaceAll(rv.String(), "\x00", "")
	}
	return v
}
