package parser

import (
	"strings"
	"unicode"
)

// shopNames maps commodity-kiosk entity names from Game.log to readable places.
// shopName is the terminal identifier on SendCommodityBuyRequest / SellRequest.
var shopNames = map[string]string{
	"SCShop_ht_delta_rayari_m_store": "Rayari Deltana Research Outpost",
	"SCShop_ht_delta_shubin_m_store": "Shubin Mining Facility (microTech)",
	"SCShop_Admin_lt_base_g":         "Admin · Lagrange Station",
}

// locationNames maps RequestLocationInventory Location[...] identifiers.
var locationNames = map[string]string{
	"RR_CRU_L4":                          "CRU-L4 Shallow Fields Station",
	"RR_CRU_L1":                          "CRU-L1 Ambitious Dream Station",
	"RR_CRU_L5":                          "CRU-L5 Beautiful Glen Station",
	"RR_HUR_L1":                          "HUR-L1 Green Glade Station",
	"RR_HUR_L2":                          "HUR-L2 Faithful Dream Station",
	"RR_HUR_L3":                          "HUR-L3 Thundering Express Station",
	"RR_HUR_L4":                          "HUR-L4 Melodic Fields Station",
	"RR_HUR_L5":                          "HUR-L5 High Course Station",
	"RR_MIC_L1":                          "MIC-L1 Shallow Frontier Station",
	"RR_MIC_L2":                          "MIC-L2 Long Forest Station",
	"RR_MIC_L3":                          "MIC-L3 Endless Odyssey Station",
	"RR_MIC_L4":                          "MIC-L4 Red Crossroads Station",
	"RR_MIC_L5":                          "MIC-L5 Modern Icarus Station",
	"RR_ARC_L1":                          "ARC-L1 Wide Forest Station",
	"RR_ARC_L2":                          "ARC-L2 Lively Pathway Station",
	"RR_ARC_L3":                          "ARC-L3 Modern Express Station",
	"RR_ARC_L4":                          "ARC-L4 Faint Glen Station",
	"RR_ARC_L5":                          "ARC-L5 Yellow Core Station",
	"RR_HUR_LEO":                         "Everus Harbor",
	"RR_CRU_LEO":                         "Port Olisar",
	"RR_MIC_LEO":                         "Port Tressler",
	"RR_ARC_LEO":                         "Baijini Point",
	"Stanton4_NewBabbage":                "New Babbage",
	"Stanton1_Lorville":                  "Lorville",
	"Stanton3_Area18":                    "Area18",
	"Stanton2_Orison":                    "Orison",
	"Stanton4a_RayariHydro_Kaltag":       "Rayari Kaltag Research Outpost",
	"Stanton4b_RayariHydro_McGarth":      "Rayari McGrath Research Outpost",
	"Stanton4b_RayariHydro_McGrath":      "Rayari McGrath Research Outpost",
	"Stanton4_RayariHydro_Deltana":       "Rayari Deltana Research Outpost",
	"Stanton1_HurdynMining_HDMSPinewood": "HDMS-Pinewood",
}

// tokenNames expands identifier fragments used in shop and location ids.
var tokenNames = map[string]string{
	"ht":      "microTech",
	"hur":     "Hurston",
	"cru":     "Crusader",
	"arc":     "ArcCorp",
	"mic":     "microTech",
	"rayari":  "Rayari",
	"shubin":  "Shubin",
	"admin":   "Admin",
	"delta":   "Delta",
	"hydro":   "HydroFarm",
	"store":   "Store",
	"base":    "Base",
	"lt":      "Lagrange",
	"leo":     "LEO",
	"stanton": "Stanton",
}

// PrettyShop turns a raw shopName into a readable location.
// lastLocation is the most recent RequestLocationInventory id, used when the
// shop id is a generic terminal (for example Admin at a Lagrange station).
func PrettyShop(shop, lastLocation string) string {
	if shop == "" {
		return PrettyLocation(lastLocation)
	}
	if name, ok := shopNames[shop]; ok {
		if shop == "SCShop_Admin_lt_base_g" && lastLocation != "" {
			if loc := PrettyLocation(lastLocation); loc != "" && loc != lastLocation {
				return "Admin · " + loc
			}
			if loc := PrettyLocation(lastLocation); loc != "" {
				return "Admin · " + loc
			}
		}
		return name
	}
	pretty := prettyIdent(strings.TrimPrefix(shop, "SCShop_"))
	if pretty == "" {
		return shop
	}
	return pretty
}

// PrettyLocation maps a RequestLocationInventory identifier to a display name.
func PrettyLocation(id string) string {
	if id == "" {
		return ""
	}
	if name, ok := locationNames[id]; ok {
		return name
	}
	if pretty := prettyIdent(id); pretty != "" {
		return pretty
	}
	return id
}

func prettyIdent(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	parts := strings.FieldsFunc(id, func(r rune) bool {
		return r == '_' || r == '-' || r == '/'
	})
	if len(parts) == 0 {
		return id
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		low := strings.ToLower(p)
		if name, ok := tokenNames[low]; ok {
			out = append(out, name)
			continue
		}
		if isAllDigits(p) {
			out = append(out, p)
			continue
		}
		out = append(out, titleToken(p))
	}
	return strings.Join(out, " ")
}

func titleToken(s string) string {
	runes := []rune(strings.ToLower(s))
	if len(runes) == 0 {
		return s
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
