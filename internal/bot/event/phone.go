package event

import "strings"

func CleanPhoneNumber(phone string) string {
	var digits strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	s := digits.String()
	if strings.HasPrefix(s, "08") {
		s = "628" + strings.TrimPrefix(s, "08")
	}
	return s
}

func FormatPairingCode(code string) string {
	cleaned := strings.ReplaceAll(code, "-", "")
	if len(cleaned) == 8 {
		return cleaned[:4] + "-" + cleaned[4:]
	}
	return code
}
