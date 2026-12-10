package lighting

import "strings"

const frenchOfficePrefix = "inrs_nf_en_12464_1_"

// Profiles are activity references. Obtain applicable thresholds from the cited source.
type officeProfile struct {
	row, activity string
}

var frenchOfficeProfiles = [...]officeProfile{
	{"34.1", "filing and copying"},
	{"34.2", "office reading and writing"},
	{"34.3", "technical drawing"},
	{"34.4", "computer-aided design"},
	{"34.5.1", "meeting rooms"},
	{"34.5.2", "meeting tables"},
	{"34.6", "reception"},
	{"34.7", "archives"},
}

func (p officeProfile) id() string {
	return frenchOfficePrefix + strings.ReplaceAll(p.row, ".", "_")
}

func knownFrenchOfficeProfile(id string) bool {
	for _, profile := range frenchOfficeProfiles {
		if profile.id() == id {
			return true
		}
	}
	return false
}

// FrenchOfficeProfileOptions lists recognized office activity references.
func FrenchOfficeProfileOptions() string {
	options := make([]string, 0, len(frenchOfficeProfiles))
	for _, profile := range frenchOfficeProfiles {
		options = append(options, profile.id()+" ("+profile.activity+")")
	}
	return "Supported criteria_profile values: " + strings.Join(options, "; ") + "."
}
