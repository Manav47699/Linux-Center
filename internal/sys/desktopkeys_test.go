package sys

import "testing"

func TestTranslateOnKDE(t *testing.T) {
	deskOnce.Do(func() {})
	old := desk
	defer func() { desk = old }()
	desk = deskKDE
	if a, handled, _ := translate(SchemaNightLight, "night-light-enabled"); !handled || a == nil {
		t.Error("night light should map to kwinrc")
	}
	if a, handled, _ := translate(SchemaDock, "dock-position"); !handled || a != nil {
		t.Error("GNOME-only keys must be hidden on KDE")
	}
	if _, handled, _ := translate("org.freedesktop.other", "x"); handled {
		t.Error("non-GNOME schemas pass through")
	}
	desk = deskXfce
	if a, _, _ := translate(SchemaKeyboard, "repeat-interval"); a == nil {
		t.Error("xfce repeat rate")
	}
	desk = deskGNOME
	if _, handled, cs := translate(SchemaInterface, "cursor-size"); handled || cs != "" {
		t.Error("GNOME passes through")
	}
	if stripGVariant("uint32 300") != "300" || stripGVariant("'x'") != "x" {
		t.Error("strip")
	}
}
