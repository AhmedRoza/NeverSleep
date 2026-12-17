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

// BonusIconIDs is the eight 3D designs plus his neon crescent, a separate extra set shown
// under its own heading beneath the eighteen. Same sizes and states, same picker.
var BonusIconIDs = []string{"d01", "d02", "d03", "d04", "d06", "d07", "d08", "d09", "d11"}

// BonusIconNamesAr is the short name of each 3D design, same order as BonusIconIDs.
var BonusIconNamesAr = []string{
	"قمر لامع", "سحابة طينية", "عين كريستال", "زرار نحاسي",
	"Z نيون", "درع معدني", "حلقة جيلي", "لمبة سيراميك",
	"هلال نيون",
}

// LegacyIcons are the six letters from the previous set: a sun, bolt, cup, power, no-Zz, bulb.
var LegacyIcons = []string{"a", "b", "c", "d", "e", "f"}

// DefaultIcon is his own artwork, the neon crescent: what a fresh install shows. The
// lightbulb is still there in the eighteen, as an ordinary choice.
const DefaultIcon = "d11"

// IconVerCurrent is the settings marker for the icon defaults in force. 1 = the eighteen with
// the lightbulb as default, 2 = his crescent as default.
const IconVerCurrent = 2

func IsLegacyIcon(s string) bool {
	for _, l := range LegacyIcons {
		if s == l {
			return true
		}
	}
	return false
}

func IsBonusIcon(s string) bool {
	for _, id := range BonusIconIDs {
		if s == id {
			return true
		}
	}
	return false
}

// AllIconIDs is every icon the app ships: the eighteen, the eight 3D extras, the letters.
func AllIconIDs() []string {
	all := make([]string, 0, len(IconIDs)+len(BonusIconIDs)+len(LegacyIcons))
	all = append(all, IconIDs...)
	all = append(all, BonusIconIDs...)
	all = append(all, LegacyIcons...)
	return all
}

func ValidIcon(s string) bool {
	if IsLegacyIcon(s) || IsBonusIcon(s) {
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
	for i, id := range BonusIconIDs {
		if s == id && i < len(BonusIconNamesAr) {
			return BonusIconNamesAr[i]
		}
	}
	return ""
}
