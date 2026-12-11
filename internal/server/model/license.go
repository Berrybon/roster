package model

import "time"

// SoftwareLicense ist ein lizenziertes Produkt mit gekauften Plätzen. Pattern/Exclude
// treffen auf den Namen der installierten Software (ohne Groß-/Kleinschreibung, *
// als Platzhalter, ohne * = „enthält“; mehrere Muster durch Komma getrennt).
type SoftwareLicense struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Pattern   string     `json:"pattern"`
	Exclude   string     `json:"exclude"`
	Seats     int        `json:"seats"` // 0 = nicht begrenzt (nur Übersicht)
	Supplier  string     `json:"supplier"`
	OrderRef  string     `json:"order_ref"`
	ExpiresAt string     `json:"expires_at"` // JJJJ-MM-TT, leer = unbefristet
	Notes     string     `json:"notes"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`

	// Berechnet: Installationen (Geräte) im Sichtbereich des Abrufers und Status
	// ok | over (mehr installiert als gekauft) | expiring | expired.
	Installed int      `json:"installed"`
	Status    []string `json:"status,omitempty"`
}

// LicenseDevice ist ein Gerät, auf dem eine lizenzierte Software installiert ist.
type LicenseDevice struct {
	DeviceID   string     `json:"device_id"`
	Hostname   string     `json:"hostname"`
	SiteName   string     `json:"site_name,omitempty"`
	ClientName string     `json:"client_name,omitempty"`
	Software   string     `json:"software"`
	Version    string     `json:"version"`
	LastSeen   *time.Time `json:"last_seen,omitempty"`
}
