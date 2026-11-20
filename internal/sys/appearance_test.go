package sys

import "testing"

func TestParseYaru(t *testing.T) {
	cases := []struct {
		in     string
		accent string
		dark   bool
		ok     bool
	}{
		{"Yaru", "", false, true},
		{"Yaru-dark", "", true, true},
		{"Yaru-blue", "blue", false, true},
		{"Yaru-blue-dark", "blue", true, true},
		{"Yaru-prussiangreen-dark", "prussiangreen", true, true},
		{"Adwaita-dark", "", false, false},
		{"Yaruish", "", false, false},
	}
	for _, c := range cases {
		a, d, ok := parseYaru(c.in)
		if a != c.accent || d != c.dark || ok != c.ok {
			t.Errorf("parseYaru(%q) = %q,%v,%v; want %q,%v,%v", c.in, a, d, ok, c.accent, c.dark, c.ok)
		}
		if ok && yaruName(a, d) != c.in {
			t.Errorf("yaruName round trip %q -> %q", c.in, yaruName(a, d))
		}
	}
}

func TestSetDesktopKey(t *testing.T) {
	in := "[Desktop Entry]\nName=Foo\nExec=foo\n\n[Desktop Action new]\nName=New\n"
	got := setDesktopKey(in, "PrefersNonDefaultGPU", "true")
	want := "[Desktop Entry]\nName=Foo\nExec=foo\n\nPrefersNonDefaultGPU=true\n[Desktop Action new]\nName=New\n"
	if got != want {
		t.Fatalf("add:\n%q\nwant\n%q", got, want)
	}
	if back := setDesktopKey(got, "PrefersNonDefaultGPU", ""); back != in {
		t.Fatalf("remove:\n%q", back)
	}
	single := setDesktopKey("[Desktop Entry]\nName=Foo\n", "PrefersNonDefaultGPU", "true")
	if single != "[Desktop Entry]\nName=Foo\nPrefersNonDefaultGPU=true\n" {
		t.Fatalf("single: %q", single)
	}
}
