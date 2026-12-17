package main

// Tray, window and exe icon choices.
//
// The eighteen designs he picked from the icon set (01 to 20 minus the coffee and the
// clock), plus the six letters the app shipped before, kept so an older settings file still
// finds its icon. Every new icon exists in both states: grey and thin while the PC is
// allowed to sleep, Cupertino blue and bolder while it is being kept awake.

var IconIDs = []string{
	"i01", "i02", "i03", "i05", "i06", "i08", "i09",
	"i10", "i11", "i12", "i13", "i14", "i15",
	"i16", "i17", "i18", "i19", "i20",
}

// IconNamesAr is the short name of each design, same order as IconIDs.
var IconNamesAr = []string{
	"عين", "قمر وشمس", "زرار الطاقة", "شمعة", "لمبة", "Z بخط", "ستارة",
	"درع", "بطارية", "نبض", "قطة", "سرير ومنبه", "أباجورة",
	"موجات", "حرف N", "قفل", "حلقة", "دخان",
}

// LegacyIcons are the six letters from the previous set: a sun, bolt, cup, power, no-Zz, bulb.
var LegacyIcons = []string{"a", "b", "c", "d", "e", "f"}

// DefaultIcon is the lightbulb, as he asked.
const DefaultIcon = "i06"

func IsLegacyIcon(s string) bool {
	for _, l := range LegacyIcons {
		if s == l {
			return true
		}
	}
	return false
}

func ValidIcon(s string) bool {
	if IsLegacyIcon(s) {
		return true
	}
	for _, id := range IconIDs {
		if s == id {
			return true
		}
	}
	return false
}

// IconIndex is the position of an icon in IconIDs, or -1 for a legacy letter.
func IconIndex(s string) int {
	for i, id := range IconIDs {
		if s == id {
			return i
		}
	}
	return -1
}

// IconNameAr is the picker label for an icon.
func IconNameAr(s string) string {
	if i := IconIndex(s); i >= 0 && i < len(IconNamesAr) {
		return IconNamesAr[i]
	}
	return ""
}
