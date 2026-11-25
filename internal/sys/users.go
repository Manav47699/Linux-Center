package sys

import (
	"crypto/rand"
	"crypto/sha512"
	"errors"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// User accounts through AccountsService, the same service GNOME, KDE and
// Cinnamon use. It asks polkit for permission itself, so these calls pass
// the "allow interactive authorization" flag.
// ---------------------------------------------------------------------------

type UserAccount struct {
	Path      dbus.ObjectPath
	UID       uint64
	Name      string // login name
	RealName  string
	Admin     bool
	AutoLogin bool
	Icon      string
	Locked    bool
	Current   bool
	// PasswordMode: 0 regular, 1 set at next login, 2 none.
	PasswordMode int32
}

func (u UserAccount) Title() string {
	if u.RealName != "" {
		return u.RealName
	}
	return u.Name
}

const accountsName = "org.freedesktop.Accounts"

func accountsObj() (*dbus.Conn, dbus.BusObject, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, nil, err
	}
	return conn, conn.Object(accountsName, "/org/freedesktop/Accounts"), nil
}

func HasAccountsService() bool {
	_, obj, err := accountsObj()
	if err != nil {
		return false
	}
	var paths []dbus.ObjectPath
	return obj.Call(accountsName+".ListCachedUsers", 0).Store(&paths) == nil
}

func UserAccounts() ([]UserAccount, error) {
	conn, obj, err := accountsObj()
	if err != nil {
		return nil, err
	}
	var paths []dbus.ObjectPath
	if err := obj.Call(accountsName+".ListCachedUsers", 0).Store(&paths); err != nil {
		return nil, err
	}
	// The current user might not be "cached" (never logged in graphically).
	var self dbus.ObjectPath
	if obj.Call(accountsName+".FindUserById", 0, int64(os.Getuid())).Store(&self) == nil {
		found := false
		for _, p := range paths {
			found = found || p == self
		}
		if !found {
			paths = append(paths, self)
		}
	}
	var out []UserAccount
	for _, p := range paths {
		var props map[string]dbus.Variant
		if conn.Object(accountsName, p).Call("org.freedesktop.DBus.Properties.GetAll", 0, accountsName+".User").Store(&props) != nil {
			continue
		}
		if vBool(props["SystemAccount"]) {
			continue
		}
		u := UserAccount{Path: p, UID: vUint(props["Uid"]), Name: vString(props["UserName"]), RealName: vString(props["RealName"]),
			AutoLogin: vBool(props["AutomaticLogin"]), Icon: vString(props["IconFile"]), Locked: vBool(props["Locked"])}
		if v, ok := props["AccountType"].Value().(int32); ok {
			u.Admin = v == 1
		}
		if v, ok := props["PasswordMode"].Value().(int32); ok {
			u.PasswordMode = v
		}
		if u.Icon != "" && !fileExists(u.Icon) {
			u.Icon = ""
		}
		u.Current = u.UID == uint64(os.Getuid())
		out = append(out, u)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Current != out[j].Current {
			return out[i].Current
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func userCall(u UserAccount, method string, args ...any) error {
	conn, err := dbus.SystemBus()
	if err != nil {
		return err
	}
	return dbusErr(conn.Object(accountsName, u.Path).Call(accountsName+".User."+method, dbus.FlagAllowInteractiveAuthorization, args...).Err)
}

// dbusErr turns "org.freedesktop.Accounts.Error.PermissionDenied: ..." into
// something a person can read.
func dbusErr(err error) error {
	if err == nil {
		return nil
	}
	var de dbus.Error
	if errors.As(err, &de) {
		if strings.Contains(de.Name, "PermissionDenied") || strings.Contains(de.Name, "NotAuthorized") {
			return ErrAuthCancelled
		}
		if len(de.Body) > 0 {
			if s, ok := de.Body[0].(string); ok {
				return errors.New(s)
			}
		}
	}
	return err
}

func adminCount(all []UserAccount) int {
	n := 0
	for _, u := range all {
		if u.Admin {
			n++
		}
	}
	return n
}

// SetUserAdmin changes the account type, refusing to remove the last
// administrator (nobody could then install updates or fix anything).
func SetUserAdmin(u UserAccount, admin bool, all []UserAccount) error {
	if !admin && u.Admin && adminCount(all) <= 1 {
		return errors.New("at least one account must stay an administrator")
	}
	t := int32(0)
	if admin {
		t = 1
	}
	return userCall(u, "SetAccountType", t)
}

func SetUserRealName(u UserAccount, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, ":\n") {
		return errors.New("enter a name without colons")
	}
	return userCall(u, "SetRealName", name)
}

func SetUserAutoLogin(u UserAccount, on bool) error { return userCall(u, "SetAutomaticLogin", on) }

func SetUserIcon(u UserAccount, path string) error { return userCall(u, "SetIconFile", path) }

// SetUserPassword hashes the password here so the plain text never leaves
// this process (not even as a command-line argument).
func SetUserPassword(u UserAccount, password string) error {
	if len(password) < 4 {
		return errors.New("use at least 4 characters")
	}
	hash, err := sha512Crypt(password, "")
	if err != nil {
		return err
	}
	if err := userCall(u, "SetPasswordMode", int32(0)); err != nil {
		return err
	}
	return userCall(u, "SetPassword", hash, "")
}

var validLogin = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// LoginNameFor suggests a login name from a full name: "Anna Smith" → "anna".
func LoginNameFor(fullName string) string {
	f := strings.Fields(strings.ToLower(fullName))
	if len(f) == 0 {
		return ""
	}
	var b strings.Builder
	for _, r := range f[0] {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' && b.Len() > 0 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// CreateUser adds a standard or administrator account. The new user picks
// their password at first login unless one is given.
func CreateUser(fullName, login string, admin bool, password string) error {
	if !validLogin.MatchString(login) {
		return errors.New("the login name may only use lowercase letters, digits, - and _, and must start with a letter")
	}
	_, obj, err := accountsObj()
	if err != nil {
		return err
	}
	t := int32(0)
	if admin {
		t = 1
	}
	var path dbus.ObjectPath
	if err := dbusErr(obj.Call(accountsName+".CreateUser", dbus.FlagAllowInteractiveAuthorization, login, strings.TrimSpace(fullName), t).Store(&path)); err != nil {
		return err
	}
	u := UserAccount{Path: path, Name: login}
	if password != "" {
		return SetUserPassword(u, password)
	}
	// 1 = "set a password at next login".
	return userCall(u, "SetPasswordMode", int32(1))
}

// DeleteUser removes an account, optionally with its home folder. The
// current user and the last administrator can't be removed.
func DeleteUser(u UserAccount, removeFiles bool, all []UserAccount) error {
	if u.Current {
		return errors.New("you can't remove the account you're using")
	}
	if u.Admin && adminCount(all) <= 1 {
		return errors.New("you can't remove the last administrator")
	}
	_, obj, err := accountsObj()
	if err != nil {
		return err
	}
	return dbusErr(obj.Call(accountsName+".DeleteUser", dbus.FlagAllowInteractiveAuthorization, int64(u.UID), removeFiles).Err)
}

// ---------------------------------------------------------------------------
// SHA-512 crypt ("$6$"), as specified by Ulrich Drepper and used by glibc.
// ---------------------------------------------------------------------------

const cryptAlphabet = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

func sha512Crypt(password, salt string) (string, error) {
	if salt == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		for i := range b {
			b[i] = cryptAlphabet[int(b[i])%len(cryptAlphabet)]
		}
		salt = string(b)
	}
	rounds := 5000
	customRounds := false
	if r, ok := strings.CutPrefix(salt, "rounds="); ok {
		if i := strings.IndexByte(r, '$'); i > 0 {
			if n, err := strconv.Atoi(r[:i]); err == nil {
				rounds = min(max(n, 1000), 999999999)
				customRounds = true
				salt = r[i+1:]
			}
		}
	}
	if len(salt) > 16 {
		salt = salt[:16]
	}
	pw, sl := []byte(password), []byte(salt)

	b := sha512.New()
	b.Write(pw)
	b.Write(sl)
	b.Write(pw)
	bSum := b.Sum(nil)

	a := sha512.New()
	a.Write(pw)
	a.Write(sl)
	for i := len(pw); i > 0; i -= 64 {
		a.Write(bSum[:min(i, 64)])
	}
	for i := len(pw); i > 0; i >>= 1 {
		if i&1 != 0 {
			a.Write(bSum)
		} else {
			a.Write(pw)
		}
	}
	aSum := a.Sum(nil)

	dp := sha512.New()
	for range pw {
		dp.Write(pw)
	}
	dpSum := dp.Sum(nil)
	p := make([]byte, 0, len(pw))
	for i := len(pw); i > 0; i -= 64 {
		p = append(p, dpSum[:min(i, 64)]...)
	}

	ds := sha512.New()
	for i := 0; i < 16+int(aSum[0]); i++ {
		ds.Write(sl)
	}
	dsSum := ds.Sum(nil)
	s := make([]byte, 0, len(sl))
	for i := len(sl); i > 0; i -= 64 {
		s = append(s, dsSum[:min(i, 64)]...)
	}

	c := aSum
	for i := 0; i < rounds; i++ {
		h := sha512.New()
		if i&1 != 0 {
			h.Write(p)
		} else {
			h.Write(c)
		}
		if i%3 != 0 {
			h.Write(s)
		}
		if i%7 != 0 {
			h.Write(p)
		}
		if i&1 != 0 {
			h.Write(c)
		} else {
			h.Write(p)
		}
		c = h.Sum(nil)
	}

	var out strings.Builder
	out.WriteString("$6$")
	if customRounds {
		out.WriteString("rounds=" + strconv.Itoa(rounds) + "$")
	}
	out.WriteString(salt)
	out.WriteByte('$')
	enc := func(b2, b1, b0 byte, n int) {
		w := uint(b2)<<16 | uint(b1)<<8 | uint(b0)
		for ; n > 0; n-- {
			out.WriteByte(cryptAlphabet[w&0x3f])
			w >>= 6
		}
	}
	order := [][3]int{
		{0, 21, 42}, {22, 43, 1}, {44, 2, 23}, {3, 24, 45}, {25, 46, 4}, {47, 5, 26}, {6, 27, 48},
		{28, 49, 7}, {50, 8, 29}, {9, 30, 51}, {31, 52, 10}, {53, 11, 32}, {12, 33, 54}, {34, 55, 13},
		{56, 14, 35}, {15, 36, 57}, {37, 58, 16}, {59, 17, 38}, {18, 39, 60}, {40, 61, 19}, {62, 20, 41},
	}
	for _, o := range order {
		enc(c[o[0]], c[o[1]], c[o[2]], 4)
	}
	enc(0, 0, c[63], 2)
	return out.String(), nil
}
