package teacher

import "testing"

// A student may not look like the teacher, or like the reader, in the chat.
func TestSenderName(t *testing.T) {
	for in, want := range map[string]string{
		"Ayşe Yılmaz": "Ayşe Yılmaz",
		"Öğretmen":    "Öğretmen (öğrenci)",
		" ÖĞRETMEN ":  "ÖĞRETMEN (öğrenci)",
		"ogretmen":    "ogretmen (öğrenci)",
		"Öğretmen.":   "Öğretmen. (öğrenci)",
		"Siz":         "Siz (öğrenci)",
		"Hoca":        "Hoca (öğrenci)",
		"":            "Öğrenci",
		"Öğretmenim":  "Öğretmenim (öğrenci)",
	} {
		if got := senderName(in); got != want {
			t.Errorf("senderName(%q) = %q, want %q", in, got, want)
		}
	}
}
