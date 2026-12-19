package submission

import (
	"strings"
	"testing"
)

func TestNormalizeAndValidateDetails(t *testing.T) {
	preserved := Details{
		DogName:      "Zoë 🐕",
		Description:  "Curious  & playful!\nLikes <sticks>.",
		OwnerName:    "Mari\u0301a O’Neil",
		OwnerEmail:   "Sam.Example+Dogs@EXAMPLE.COM",
		Neighborhood: "Los Ranchos",
	}
	invalid := Details{
		DogName:      "Bis\x00cochito",
		Description:  "A\xff dog.\tFriendly.",
		OwnerName:    "Sam\x7fExample",
		OwnerEmail:   "Sam Example <sam@example.com>",
		Neighborhood: "Nob\xffHill",
	}
	long := Details{Description: strings.Repeat("🐕", 600)}

	for _, tt := range []struct {
		name  string
		input Details
		want  Details
	}{
		{
			name:  "empty fields",
			input: Details{},
			want:  Details{},
		},
		{
			name: "whitespace-only fields",
			input: Details{
				DogName:      " \t\u2003",
				Description:  "\r\n \t\r",
				OwnerName:    "\u00a0\n",
				OwnerEmail:   " \t\r\n",
				Neighborhood: "\u2003\u00a0",
			},
			want: Details{},
		},
		{
			name: "surrounding Unicode whitespace",
			input: Details{
				DogName:      " \t\u2003Biscochito\u00a0\r\n",
				Description:  "\r\n\u00a0A friendly dog.\u2003 ",
				OwnerName:    "\u2003Sam Example\t",
				OwnerEmail:   " \tSam.Example+Dogs@EXAMPLE.COM\r\n",
				Neighborhood: "\u2003Nob Hill\u00a0",
			},
			want: Details{
				DogName:      "Biscochito",
				Description:  "A friendly dog.",
				OwnerName:    "Sam Example",
				OwnerEmail:   "Sam.Example+Dogs@EXAMPLE.COM",
				Neighborhood: "Nob Hill",
			},
		},
		{
			name: "single-line whitespace is collapsed",
			input: Details{
				DogName:      "  Mr.\t  Pickles  ",
				OwnerName:    " Mary \r\n Ann\u00a0\u2003Smith ",
				Neighborhood: " North\u2028\u2029\t Valley ",
			},
			want: Details{
				DogName:      "Mr. Pickles",
				OwnerName:    "Mary Ann Smith",
				Neighborhood: "North Valley",
			},
		},
		{
			name: "email internal whitespace is preserved",
			input: Details{
				OwnerEmail: " \tSam.Example \t\r\n @EXAMPLE.COM\r\n",
			},
			want: Details{
				OwnerEmail: "Sam.Example \t\r\n @EXAMPLE.COM",
			},
		},
		{
			name: "description line endings",
			input: Details{
				Description: "\r\nFirst line. \r\n  Second line.\rThird line.\n\nFourth line.\r\n",
			},
			want: Details{
				Description: "First line. \n  Second line.\nThird line.\n\nFourth line.",
			},
		},
		{
			name:  "meaningful content is preserved",
			input: preserved,
			want:  preserved,
		},
		{
			name:  "invalid input is not repaired",
			input: invalid,
			want:  invalid,
		},
		{
			name:  "long input is not truncated",
			input: long,
			want:  long,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := NormalizeAndValidate(tt.input)
			if got != tt.want {
				t.Errorf("NormalizeAndValidate() details = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestNormalizeAndValidateFieldErrors(t *testing.T) {
	// A 64-byte local part, @, and a 189-byte domain make 254 bytes.
	emailAtLimit := strings.Repeat("a", 64) + "@" +
		strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." +
		strings.Repeat("d", 61)

	for _, tt := range []struct {
		name  string
		input Details
		want  []string
	}{
		{
			name: "valid details",
			input: Details{
				DogName:      "Zoë 🐕",
				Description:  "Curious & playful!\nLikes <sticks>.",
				OwnerName:    "Mari\u0301a O’Neil",
				OwnerEmail:   "Sam.Example+Dogs@EXAMPLE.COM",
				Neighborhood: "Los Ranchos",
			},
			want: []string{},
		},
		{
			name: "optional fields are empty",
			input: Details{
				DogName:    "Oso",
				OwnerName:  "Sam",
				OwnerEmail: "sam@example.com",
			},
			want: []string{},
		},
		{
			name: "whitespace is normalized before validation",
			input: Details{
				DogName:      "  Oso\r\n Dog ",
				Description:  " \r\n\t ",
				OwnerName:    " Sam\t Example ",
				OwnerEmail:   " sam@example.com ",
				Neighborhood: " \u00a0 ",
			},
			want: []string{},
		},
		{
			name:  "required fields are missing",
			input: Details{},
			want:  []string{"dog_name", "owner_name", "owner_email"},
		},
		{
			name: "required fields contain only whitespace",
			input: Details{
				DogName:    " \t ",
				OwnerName:  "\u00a0",
				OwnerEmail: " \r\n ",
			},
			want: []string{"dog_name", "owner_name", "owner_email"},
		},
		{
			name: "field length limits are inclusive",
			input: Details{
				DogName:      strings.Repeat("🐕", 80),
				Description:  strings.Repeat("é", 500),
				OwnerName:    strings.Repeat("名", 80),
				OwnerEmail:   emailAtLimit,
				Neighborhood: strings.Repeat("ñ", 100),
			},
			want: []string{},
		},
		{
			name: "field length limits are exceeded",
			input: Details{
				DogName:      strings.Repeat("🐕", 81),
				Description:  strings.Repeat("é", 501),
				OwnerName:    strings.Repeat("名", 81),
				OwnerEmail:   emailAtLimit + "d",
				Neighborhood: strings.Repeat("ñ", 101),
			},
			want: []string{"dog_name", "description", "owner_name", "owner_email", "neighborhood"},
		},
		{
			name: "invalid UTF-8",
			input: Details{
				DogName:      "\xff",
				Description:  "\xff",
				OwnerName:    "\xff",
				OwnerEmail:   "\xff",
				Neighborhood: "\xff",
			},
			want: []string{"dog_name", "description", "owner_name", "owner_email", "neighborhood"},
		},
		{
			name: "disallowed control characters",
			input: Details{
				DogName:      "Oso\x00",
				Description:  "A\tdog.",
				OwnerName:    "Sam\x7f",
				OwnerEmail:   "sam\n@example.com",
				Neighborhood: "Nob\u0080Hill",
			},
			want: []string{"dog_name", "description", "owner_name", "owner_email", "neighborhood"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, got := NormalizeAndValidate(tt.input)
			assertErrorFields(t, got, tt.want)
		})
	}
}

func TestNormalizeAndValidateEmail(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "address must be bare",
			input: "<sam@example.com>",
			want:  []string{"owner_email"},
		},
		{
			name:  "address must be ASCII",
			input: "sám@example.com",
			want:  []string{"owner_email"},
		},
		{
			name:  "malformed address",
			input: "not-an-address",
			want:  []string{"owner_email"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			details := Details{
				DogName:    "Oso",
				OwnerName:  "Sam",
				OwnerEmail: tt.input,
			}
			_, got := NormalizeAndValidate(details)
			assertErrorFields(t, got, tt.want)
		})
	}
}

func assertErrorFields(t *testing.T, got FieldErrors, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("validation errors = %v, want errors for %v", got, want)
	}
	for _, field := range want {
		if got[field] == "" {
			t.Errorf("missing validation message for %q", field)
		}
	}
}
