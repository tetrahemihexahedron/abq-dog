// Package submission defines text details and rules for dog submissions.
package submission

import "strings"

// Details contains the dog and owner text collected by the submission form.
type Details struct {
	DogName      string
	Description  string
	OwnerName    string
	OwnerEmail   string
	Neighborhood string
}

// Normalize returns a copy with surrounding Unicode whitespace trimmed from all
// fields. It collapses internal whitespace in dog names, owner names, and
// neighborhoods to single spaces, and converts description line endings to LF.
// It does not validate or truncate input.
func Normalize(details Details) Details {
	description := strings.ReplaceAll(details.Description, "\r\n", "\n")
	description = strings.ReplaceAll(description, "\r", "\n")

	details.DogName = collapseWhitespace(details.DogName)
	details.Description = strings.TrimSpace(description)
	details.OwnerName = collapseWhitespace(details.OwnerName)
	details.OwnerEmail = strings.TrimSpace(details.OwnerEmail)
	details.Neighborhood = collapseWhitespace(details.Neighborhood)
	return details
}

func collapseWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}
