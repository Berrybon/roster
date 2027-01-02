package collect

import (
	"encoding/json"

	"github.com/boonkerz/roster/internal/shared"
)

// applySmartctl übernimmt die Werte aus „smartctl -a -j“ (smartmontools ≥ 7).
func applySmartctl(d *shared.PhysicalDisk, raw []byte) {
	var s struct {
		Model  string `json:"model_name"`
		Serial string `json:"serial_number"`
		Status *struct {
			Passed bool `json:"passed"`
		} `json:"smart_status"`
		Temp *struct {
			Current int `json:"current"`
		} `json:"temperature"`
		PowerOn *struct {
			Hours int `json:"hours"`
		} `json:"power_on_time"`
		Rotation *int `json:"rotation_rate"`
		NVMe     *struct {
			PercentUsed int `json:"percentage_used"`
		} `json:"nvme_smart_health_information_log"`
		ATA *struct {
			Table []struct {
				ID    int `json:"id"`
				Value int `json:"value"`
			} `json:"table"`
		} `json:"ata_smart_attributes"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return
	}
	if s.Model != "" {
		d.Model = s.Model
	}
	if s.Serial != "" {
		d.Serial = s.Serial
	}
	if s.Status != nil {
		if s.Status.Passed {
			d.Health = "OK"
		} else {
			d.Health = "Fehler"
		}
	}
	if s.Temp != nil && s.Temp.Current > 0 {
		d.TempC = intPtr(s.Temp.Current)
	}
	if s.PowerOn != nil && s.PowerOn.Hours > 0 {
		d.PowerOnHours = intPtr(s.PowerOn.Hours)
	}
	if s.Rotation != nil && d.MediaType != "NVMe" {
		if *s.Rotation == 0 {
			d.MediaType = "SSD"
		} else {
			d.MediaType = "HDD"
		}
	}
	if s.NVMe != nil {
		d.WearPct = intPtr(s.NVMe.PercentUsed)
	} else if s.ATA != nil && d.MediaType == "SSD" {
		// Verbleibende Lebensdauer als normalisierter Wert (100 = neu) in einem der
		// üblichen Attribute: 231 SSD_Life_Left, 233 Media_Wearout, 177 Wear_Leveling, 202.
	wear:
		for _, id := range []int{231, 233, 177, 202} {
			for _, a := range s.ATA.Table {
				if a.ID == id && a.Value > 0 && a.Value <= 100 {
					d.WearPct = intPtr(100 - a.Value)
					break wear
				}
			}
		}
	}
	if d.WearPct != nil && *d.WearPct >= 90 && d.Health == "OK" {
		d.Health = "Warnung"
	}
}
