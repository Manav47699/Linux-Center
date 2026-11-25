package sys

import (
	"strings"
	"testing"
)

// Test vectors from Drepper's SHA-crypt specification.
func TestSHA512Crypt(t *testing.T) {
	cases := []struct{ salt, pw, want string }{
		{"saltstring", "Hello world!", "$6$saltstring$svn8UoSVapNtMuq1ukKS4tPQd8iKwSMHWjl/O817G3uBnIFNjnQJuesI68u4OTLiBFdcbYEdFCoEOfaS35inz1"},
		{"rounds=10000$saltstringsaltstring", "Hello world!", "$6$rounds=10000$saltstringsaltst$OW1/O6BYHV6BcXZu8QVeXbDWra3Oeqh0sbHbbMCVNSnCM/UrjmM0Dp8vOuZeHBy/YTBmSK6H9qs/y3RnOaw5v."},
		{"rounds=1400$anotherlongsaltstring", "a very much longer text to encrypt.  This one even stretches over morethan one line.", "$6$rounds=1400$anotherlongsalts$POfYwTEok97VWcjxIiSOjiykti.o/pQs.wPvMxQ6Fm7I6IoYN3CmLs66x9t0oSwbtEW7o7UmJEiDwGqd8p4ur1"},
	}
	for _, c := range cases {
		got, err := sha512Crypt(c.pw, c.salt)
		if err != nil || got != c.want {
			t.Errorf("salt %q:\n got  %s\n want %s", c.salt, got, c.want)
		}
	}
	h, _ := sha512Crypt("secret", "")
	if !strings.HasPrefix(h, "$6$") || len(strings.Split(h, "$")[2]) != 16 {
		t.Errorf("random salt hash = %s", h)
	}
}

func TestLoginName(t *testing.T) {
	if LoginNameFor("Anna Smith") != "anna" || LoginNameFor("  ") != "" || LoginNameFor("4ever Young") != "ever" {
		t.Errorf("got %q %q", LoginNameFor("Anna Smith"), LoginNameFor("4ever Young"))
	}
	if !validLogin.MatchString("anna") || validLogin.MatchString("Anna") || validLogin.MatchString("a;b") {
		t.Error("validation")
	}
}

func TestLastAdminProtection(t *testing.T) {
	all := []UserAccount{{Name: "me", Admin: true, Current: true}, {Name: "kid"}}
	if err := SetUserAdmin(all[0], false, all); err == nil {
		t.Error("demoted the last admin")
	}
	if err := DeleteUser(all[0], false, all); err == nil {
		t.Error("deleted the current user")
	}
	other := []UserAccount{{Name: "me", Current: true}, {Name: "boss", Admin: true}}
	if err := DeleteUser(other[1], false, other); err == nil {
		t.Error("deleted the last admin")
	}
}
