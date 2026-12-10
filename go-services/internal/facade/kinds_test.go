package facade

import "testing"

func TestIsRegistrationKind(t *testing.T) {
	for _, k := range []string{"registration_application", "title_application", "temp_tag", "lien_filing", "vehicle_permit_application"} {
		if !isRegistrationKind(k) {
			t.Errorf("isRegistrationKind(%q) = false, want true", k)
		}
	}
	for _, k := range []string{"", "status_check", "vehicle_permit"} {
		if isRegistrationKind(k) {
			t.Errorf("isRegistrationKind(%q) = true, want false", k)
		}
	}
}
