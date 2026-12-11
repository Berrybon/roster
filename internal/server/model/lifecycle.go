package model

import "time"

// DeviceLifecycle sind die kaufmännischen Daten eines Geräts. Datumsangaben als
// "2006-01-02" (leer = unbekannt).
type DeviceLifecycle struct {
	DeviceID     string `json:"device_id"`
	AssetTag     string `json:"asset_tag"`
	PurchaseDate string `json:"purchase_date"`
	WarrantyEnd  string `json:"warranty_end"`
	Supplier     string `json:"supplier"`
	OrderRef     string `json:"order_ref"`
	Notes        string `json:"notes"`
	// WarrantyStatus: ok | soon | expired | "" (berechnet).
	WarrantyStatus string     `json:"warranty_status,omitempty"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
}

// Garantie-Status.
const (
	WarrantyOK      = "ok"
	WarrantySoon    = "soon"
	WarrantyExpired = "expired"
)

// WarrantyStatusAt bewertet ein Garantieende zum Zeitpunkt now (Tagesgenau: der Tag des
// Garantieendes zählt noch als abgedeckt).
func WarrantyStatusAt(end *time.Time, now time.Time, warnDays int) string {
	if end == nil {
		return ""
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	last := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	switch {
	case last.Before(today):
		return WarrantyExpired
	case !last.After(today.AddDate(0, 0, warnDays)):
		return WarrantySoon
	}
	return WarrantyOK
}
