// Package submission defines text details and rules for dog submissions.
package submission

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxNameRunes         = 80
	maxDescriptionRunes  = 500
	maxNeighborhoodRunes = 100
	maxEmailBytes        = 254
)

// Details contains the dog and owner text collected by the submission form.
type Details struct {
	DogName      string
	Description  string
	OwnerName    string
	OwnerEmail   string
	Neighborhood string
}

// FieldErrors maps form field names to one validation message per invalid field.
type FieldErrors map[string]string

// NormalizeAndValidate normalizes a copy of details and checks the result.
// It returns the normalized details even when validation fails. An empty error
// map means the details are valid.
func NormalizeAndValidate(details Details) (Details, FieldErrors) {
	details = normalize(details)
	return details, validate(details)
}

func normalize(details Details) Details {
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

func validate(details Details) FieldErrors {
	fieldErrors := make(FieldErrors)
	if message := validateDogName(details.DogName); message != "" {
		fieldErrors["dog_name"] = message
	}
	if message := validateDescription(details.Description); message != "" {
		fieldErrors["description"] = message
	}
	if message := validateOwnerName(details.OwnerName); message != "" {
		fieldErrors["owner_name"] = message
	}
	if message := validateOwnerEmail(details.OwnerEmail); message != "" {
		fieldErrors["owner_email"] = message
	}
	if message := validateNeighborhood(details.Neighborhood); message != "" {
		fieldErrors["neighborhood"] = message
	}
	return fieldErrors
}

func validateDogName(value string) string {
	if value == "" {
		return "The dog's name is required."
	}
	if !validText(value, false) {
		return "We couldn't read the dog's name. Please type it again."
	}
	if exceedsRuneLimit(value, maxNameRunes) {
		return "That name is too long for this form. Please give a shorter version."
	}
	return ""
}

func validateDescription(value string) string {
	if !validText(value, true) {
		return "We couldn't read the description. Please type it again."
	}
	if exceedsRuneLimit(value, maxDescriptionRunes) {
		return "The description is too long. Please keep it to just a couple lines."
	}
	return ""
}

func validateOwnerName(value string) string {
	if value == "" {
		return "The dog owner's name is required."
	}
	if !validText(value, false) {
		return "We couldn't read the owner's name. Please type it again."
	}
	if exceedsRuneLimit(value, maxNameRunes) {
		return "The owner's name is too long for this form. Please give a shorter version."
	}
	return ""
}

func validateOwnerEmail(value string) string {
	if value == "" {
		return "The owner's email address is required."
	}
	if len(value) > maxEmailBytes {
		return "The owner's email address is too long."
	}
	if !validEmailAddress(value) {
		return "Please enter the owner's email address in the form name@example.com."
	}
	return ""
}

func validateNeighborhood(value string) string {
	if !validText(value, false) {
		return "We couldn't read the neighborhood. Please type it again."
	}
	if exceedsRuneLimit(value, maxNeighborhoodRunes) {
		return "The neighborhood is too long. Please shorten it."
	}
	return ""
}

func validText(value string, allowLineBreaks bool) bool {
	if !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) && !(allowLineBreaks && r == '\n') {
			return false
		}
	}
	return true
}

func exceedsRuneLimit(value string, limit int) bool {
	return utf8.RuneCountInString(value) > limit
}

func validEmailAddress(value string) bool {
	for _, r := range value {
		if r > unicode.MaxASCII || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	address, err := mail.ParseAddress(value)
	// Parsing also accepts display names, angle brackets, and comments.
	return err == nil && address.Address == value
}
