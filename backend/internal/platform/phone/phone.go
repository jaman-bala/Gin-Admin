// Package phone normalizes phone numbers to the single form stored and
// compared everywhere (login, user CRUD, superuser seeding).
package phone

import "strings"

// Normalize strips spaces and dashes, then ensures a leading "+".
// "996500500500" → "+996500500500", "+996 500 500 500" → "+996500500500"
func Normalize(phone string) string {
	phone = strings.ReplaceAll(phone, " ", "")
	phone = strings.ReplaceAll(phone, "-", "")
	if phone != "" && !strings.HasPrefix(phone, "+") {
		phone = "+" + phone
	}
	return phone
}
