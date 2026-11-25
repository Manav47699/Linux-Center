package sys

import (
	"strings"
	"testing"
)

func TestGnomeSources(t *testing.T) {
	in := "[('xkb', 'us'), ('xkb', 'de+nodeadkeys'), ('ibus', 'mozc-jp')]"
	s := parseGnomeSources(in)
	if len(s) != 3 || s[1].ID != "de+nodeadkeys" || s[2].Type != "ibus" {
		t.Fatalf("got %+v", s)
	}
	if formatGnomeSources(s) != in {
		t.Errorf("round trip = %s", formatGnomeSources(s))
	}
	if len(parseGnomeSources("@a(ss) []")) != 0 {
		t.Error("empty list")
	}
}

func TestLayoutVariant(t *testing.T) {
	s := joinLayoutVariant("us,de,fr", ",nodeadkeys,")
	if len(s) != 3 || s[0].ID != "us" || s[1].ID != "de+nodeadkeys" || s[2].ID != "fr" {
		t.Fatalf("got %+v", s)
	}
	l, v := splitLayoutVariant(append(s, InputSource{Type: "ibus", ID: "mozc-jp"}))
	if l != "us,de,fr" || v != ",nodeadkeys," {
		t.Errorf("split = %q %q", l, v)
	}
}

func TestParseXKBRules(t *testing.T) {
	xml := `<xkbConfigRegistry><layoutList>
<layout><configItem><name>us</name><description>English (US)</description></configItem>
 <variantList><variant><configItem><name>dvorak</name><description>English (Dvorak)</description></configItem></variant></variantList></layout>
<layout><configItem><name>de</name><description>German</description></configItem></layout>
</layoutList></xkbConfigRegistry>`
	l := parseXKBRules(strings.NewReader(xml))
	if len(l) != 3 || l[0].ID != "us+dvorak" || l[2].ID != "de" && l[2].ID != "us" {
		t.Errorf("got %+v", l)
	}
	if !validXKBID.MatchString("us+dvorak") || validXKBID.MatchString("us'; rm") {
		t.Error("id validation")
	}
}
