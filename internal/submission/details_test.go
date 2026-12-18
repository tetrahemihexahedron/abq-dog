package submission

import (
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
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
			if got := Normalize(tt.input); got != tt.want {
				t.Errorf("Normalize() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
