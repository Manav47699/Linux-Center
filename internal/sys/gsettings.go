package sys

import (
	"errors"
	"strconv"
	"strings"
	"sync"
)

// GSettings wraps the gsettings CLI. Every control in the UI that maps to a
// desktop setting first checks KeyExists so that unsupported desktops simply
// don't show it, rather than showing a switch that does nothing.

var (
	schemaOnce sync.Once
	schemas    map[string]bool
	keyMu      sync.Mutex
	keyCache   = map[string]bool{}
)

func loadSchemas() {
	schemas = map[string]bool{}
	if !Has("gsettings") {
		return
	}
	out, _ := Run("gsettings", "list-schemas")
	for _, s := range strings.Fields(out) {
		schemas[s] = true
	}
}

func SchemaExists(schema string) bool {
	schemaOnce.Do(loadSchemas)
	return schemas[schema]
}

func KeyExists(schema, key string) bool {
	if alt, handled, cs := translate(schema, key); handled {
		if alt == nil {
			return false
		}
		_, ok := alt.get()
		return ok
	} else if cs != "" && gKeyExists(cs, key) {
		return true
	}
	return gKeyExists(schema, key)
}

func gKeyExists(schema, key string) bool {
	if !SchemaExists(schema) {
		return false
	}
	id := schema + " " + key
	keyMu.Lock()
	v, ok := keyCache[id]
	keyMu.Unlock()
	if ok {
		return v
	}
	_, err := Run("gsettings", "range", schema, key)
	keyMu.Lock()
	keyCache[id] = err == nil
	keyMu.Unlock()
	return err == nil
}

// GGet returns the raw value with GVariant string quotes removed.
func GGet(schema, key string) string {
	if alt, handled, cs := translate(schema, key); handled {
		if alt == nil {
			return ""
		}
		v, _ := alt.get()
		return v
	} else if cs != "" && gKeyExists(cs, key) {
		schema = cs
	}
	out, err := Run("gsettings", "get", schema, key)
	if err != nil {
		return ""
	}
	out = strings.TrimPrefix(out, "uint32 ")
	out = strings.TrimPrefix(out, "int32 ")
	return strings.Trim(out, "'")
}

func GBool(schema, key string) bool { return GGet(schema, key) == "true" }

func GFloat(schema, key string) float64 {
	v, _ := strconv.ParseFloat(GGet(schema, key), 64)
	return v
}

func GInt(schema, key string) int {
	v, _ := strconv.Atoi(GGet(schema, key))
	return v
}

func GSet(schema, key, value string) error {
	if alt, handled, cs := translate(schema, key); handled {
		if alt == nil {
			return errors.New("this setting isn't available on this desktop")
		}
		return alt.set(value)
	} else if cs != "" && gKeyExists(cs, key) {
		schema = cs
	}
	_, err := Run("gsettings", "set", schema, key, value)
	return err
}

func GSetBool(schema, key string, v bool) error {
	return GSet(schema, key, strconv.FormatBool(v))
}

func GSetString(schema, key, v string) error { return GSet(schema, key, v) }

// GEnumValues returns the allowed values of an enum key.
func GEnumValues(schema, key string) []string {
	out, err := Run("gsettings", "range", schema, key)
	if err != nil || !strings.HasPrefix(out, "enum") {
		return nil
	}
	var vals []string
	for _, l := range strings.Split(out, "\n")[1:] {
		vals = append(vals, strings.Trim(strings.TrimSpace(l), "'"))
	}
	return vals
}

// Common schemas.
const (
	SchemaInterface     = "org.gnome.desktop.interface"
	SchemaNightLight    = "org.gnome.settings-daemon.plugins.color"
	SchemaPower         = "org.gnome.settings-daemon.plugins.power"
	SchemaSession       = "org.gnome.desktop.session"
	SchemaNotifications = "org.gnome.desktop.notifications"
	SchemaBackground    = "org.gnome.desktop.background"
	SchemaMouse         = "org.gnome.desktop.peripherals.mouse"
	SchemaTouchpad      = "org.gnome.desktop.peripherals.touchpad"
	SchemaKeyboard      = "org.gnome.desktop.peripherals.keyboard"
	SchemaSound         = "org.gnome.desktop.sound"
	SchemaWM            = "org.gnome.desktop.wm.preferences"
	SchemaMutter        = "org.gnome.mutter"
	SchemaDock          = "org.gnome.shell.extensions.dash-to-dock"
	SchemaPrivacy       = "org.gnome.desktop.privacy"
	SchemaScreensaver   = "org.gnome.desktop.screensaver"
	SchemaLocation      = "org.gnome.system.location"
)
