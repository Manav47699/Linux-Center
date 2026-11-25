package sys

import (
	"errors"
	"os/user"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// Fingerprint login (fprintd). Turning it on for login and sudo uses the
// distribution's own tool (pam-auth-update or authselect); PAM files are
// never edited by hand because a mistake there can lock everyone out.
// ---------------------------------------------------------------------------

const fprintName = "net.reactivated.Fprint"

func fprintDevice() (*dbus.Conn, dbus.BusObject, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, nil, err
	}
	var dev dbus.ObjectPath
	if err := conn.Object(fprintName, "/net/reactivated/Fprint/Manager").Call(fprintName+".Manager.GetDefaultDevice", 0).Store(&dev); err != nil {
		return nil, nil, errors.New("no fingerprint reader found")
	}
	return conn, conn.Object(fprintName, dev), nil
}

// HasFingerprintReader reports whether fprintd sees a supported reader.
func HasFingerprintReader() bool {
	if !Has("fprintd-list") && !fileExists("/usr/libexec/fprintd") && !fileExists("/usr/lib/fprintd/fprintd") {
		return false
	}
	_, _, err := fprintDevice()
	return err == nil
}

// Finger names fprintd uses, in the order people usually enrol them.
var FingerNames = []struct{ ID, Title string }{
	{"right-index-finger", "Right index finger"},
	{"left-index-finger", "Left index finger"},
	{"right-thumb", "Right thumb"},
	{"left-thumb", "Left thumb"},
	{"right-middle-finger", "Right middle finger"},
	{"left-middle-finger", "Left middle finger"},
}

func currentUserName() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}

func EnrolledFingers() []string {
	_, dev, err := fprintDevice()
	if err != nil {
		return nil
	}
	var fingers []string
	dev.Call(fprintName+".Device.ListEnrolledFingers", 0, currentUserName()).Store(&fingers)
	return fingers
}

// EnrollFinger runs a full enrolment. progress gets plain-language
// messages ("Lift and touch again") and the stage count.
func EnrollFinger(finger string, progress func(msg string, stage, stages int)) error {
	conn, dev, err := fprintDevice()
	if err != nil {
		return err
	}
	if err := dbusErr(dev.Call(fprintName+".Device.Claim", dbus.FlagAllowInteractiveAuthorization, currentUserName()).Err); err != nil {
		return err
	}
	defer dev.Call(fprintName+".Device.Release", 0)
	stages := 5
	if v, err := dev.GetProperty(fprintName + ".Device.num-enroll-stages"); err == nil {
		if n, ok := v.Value().(int32); ok && n > 0 {
			stages = int(n)
		}
	}
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(dev.Path()), dbus.WithMatchInterface(fprintName+".Device"), dbus.WithMatchMember("EnrollStatus")); err != nil {
		return err
	}
	ch := make(chan *dbus.Signal, 16)
	conn.Signal(ch)
	defer conn.RemoveSignal(ch)
	if err := dbusErr(dev.Call(fprintName+".Device.EnrollStart", dbus.FlagAllowInteractiveAuthorization, finger).Err); err != nil {
		return err
	}
	defer dev.Call(fprintName+".Device.EnrollStop", 0)
	progress("Touch the sensor", 0, stages)
	stage := 0
	timeout := time.After(2 * time.Minute)
	for {
		select {
		case sig := <-ch:
			if sig.Path != dev.Path() || len(sig.Body) < 2 {
				continue
			}
			result, _ := sig.Body[0].(string)
			done, _ := sig.Body[1].(bool)
			switch result {
			case "enroll-completed":
				progress("Done", stages, stages)
				return nil
			case "enroll-stage-passed":
				stage++
				progress("Lift your finger and touch again", stage, stages)
			case "enroll-retry-scan", "enroll-remove-and-retry":
				progress("That didn't read well. Try again", stage, stages)
			case "enroll-swipe-too-short":
				progress("Swipe more slowly", stage, stages)
			case "enroll-finger-not-centered":
				progress("Centre your finger on the sensor", stage, stages)
			case "enroll-duplicate":
				return errors.New("this finger is already enrolled")
			case "enroll-data-full":
				return errors.New("the reader's memory is full. Delete some fingerprints first")
			case "enroll-disconnected":
				return errors.New("the reader was disconnected")
			default:
				if done {
					return errors.New("enrolment failed. Try again")
				}
			}
		case <-timeout:
			return errors.New("timed out waiting for the sensor")
		}
	}
}

func DeleteFingerprints() error {
	_, dev, err := fprintDevice()
	if err != nil {
		return err
	}
	if err := dbusErr(dev.Call(fprintName+".Device.Claim", dbus.FlagAllowInteractiveAuthorization, currentUserName()).Err); err != nil {
		return err
	}
	defer dev.Call(fprintName+".Device.Release", 0)
	err = dev.Call(fprintName+".Device.DeleteEnrolledFingers2", dbus.FlagAllowInteractiveAuthorization).Err
	if err != nil {
		err = dev.Call(fprintName+".Device.DeleteEnrolledFingers", dbus.FlagAllowInteractiveAuthorization, currentUserName()).Err
	}
	return dbusErr(err)
}

// FingerprintLogin reports whether fingerprints are accepted for login and
// sudo, and whether this distro has a tool to change that.
func FingerprintLogin() (enabled, canChange bool) {
	for _, f := range []string{"/etc/pam.d/common-auth", "/etc/pam.d/system-auth", "/etc/pam.d/system-local-login"} {
		if strings.Contains(ReadFile(f), "pam_fprintd") {
			enabled = true
		}
	}
	return enabled, Has("pam-auth-update") || Has("authselect")
}

func SetFingerprintLogin(on bool) error {
	switch {
	case Has("pam-auth-update"):
		flag := "--disable"
		if on {
			flag = "--enable"
		}
		_, err := RunRoot("pam-auth-update --package " + flag + " fprintd")
		return err
	case Has("authselect"):
		verb := "disable-feature"
		if on {
			verb = "enable-feature"
		}
		_, err := RunRoot("authselect " + verb + " with-fingerprint && authselect apply-changes")
		return err
	}
	return errors.New("turn on fingerprint login with your distribution's own tools")
}
