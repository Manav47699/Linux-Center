package sys

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// System snapshots (restore points) through Timeshift or Snapper. Linux
// Centre only shows status and creates snapshots; restoring is left to the
// tool itself, because a wrong restore can leave the system unbootable.
// ---------------------------------------------------------------------------

type SnapshotTool string

const (
	SnapNone      SnapshotTool = ""
	SnapTimeshift SnapshotTool = "timeshift"
	SnapSnapper   SnapshotTool = "snapper"
)

type Snapshot struct {
	ID          string
	When        time.Time
	Description string
}

type SnapshotStatus struct {
	Tool       SnapshotTool
	Configured bool
	Snapshots  []Snapshot // newest last
	RootFS     string     // btrfs, ext4, ...
	Known      bool       // listing needs root; false until it has been read
	GUI        string     // the tool's own app, to restore with
}

func DetectSnapshotTool() SnapshotStatus {
	s := SnapshotStatus{}
	s.RootFS, _ = Run("findmnt", "-no", "FSTYPE", "/")
	switch {
	case Has("snapper") && fileExists("/etc/snapper/configs/root"):
		s.Tool, s.Configured = SnapSnapper, true
		if Has("snapper-gui") {
			s.GUI = "snapper-gui"
		} else if Has("btrfs-assistant") {
			s.GUI = "btrfs-assistant"
		}
	case Has("timeshift"):
		s.Tool = SnapTimeshift
		s.Configured = fileExists("/etc/timeshift/timeshift.json") || fileExists("/etc/timeshift.json")
		if Has("timeshift-launcher") {
			s.GUI = "timeshift-launcher"
		} else if Has("timeshift-gtk") {
			s.GUI = "timeshift-gtk"
		}
	case Has("snapper"):
		s.Tool = SnapSnapper
	}
	return s
}

// ListSnapshots reads the snapshot list (needs administrator access for
// both tools).
func ListSnapshots(s SnapshotStatus) ([]Snapshot, error) {
	switch s.Tool {
	case SnapSnapper:
		out, err := RunRoot("snapper -c root --jsonout list")
		if err != nil {
			return nil, err
		}
		return parseSnapperJSON(out), nil
	case SnapTimeshift:
		out, err := RunRoot("timeshift --list --scripted 2>/dev/null")
		if err != nil && out == "" {
			return nil, err
		}
		return parseTimeshiftList(out), nil
	}
	return nil, errors.New("no snapshot tool is installed")
}

func parseSnapperJSON(out string) []Snapshot {
	// The JSON may be preceded by warnings; start at the first brace.
	if i := strings.IndexByte(out, '{'); i > 0 {
		out = out[i:]
	}
	var doc map[string][]struct {
		Number      int    `json:"number"`
		Date        string `json:"date"`
		Description string `json:"description"`
	}
	if json.Unmarshal([]byte(out), &doc) != nil {
		return nil
	}
	var res []Snapshot
	for _, list := range doc {
		for _, sn := range list {
			if sn.Number == 0 {
				continue // "current"
			}
			t, _ := time.ParseInLocation("2006-01-02 15:04:05", sn.Date, time.Local)
			res = append(res, Snapshot{ID: strconv.Itoa(sn.Number), When: t, Description: sn.Description})
		}
	}
	return res
}

// parseTimeshiftList reads lines like
// "0    >  2024-05-01_10-00-01  O     Before update".
func parseTimeshiftList(out string) []Snapshot {
	var res []Snapshot
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[1] != ">" {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02_15-04-05", f[2], time.Local)
		if err != nil {
			continue
		}
		desc := ""
		if len(f) > 4 {
			desc = strings.Join(f[4:], " ")
		}
		res = append(res, Snapshot{ID: f[2], When: t, Description: desc})
	}
	return res
}

// CreateSnapshot takes a restore point with a description. Timeshift's
// rsync mode can take several minutes.
func CreateSnapshot(s SnapshotStatus, desc string) error {
	desc = strings.Map(func(r rune) rune {
		if r == '\'' || r == '\n' || r == '\\' {
			return ' '
		}
		return r
	}, desc)
	switch s.Tool {
	case SnapSnapper:
		_, err := RunRoot("snapper -c root create --cleanup-algorithm number --description " + Quote(desc))
		return err
	case SnapTimeshift:
		if !s.Configured {
			return errors.New("open Timeshift once to choose where snapshots are stored")
		}
		_, err := RunRoot("timeshift --create --scripted --comments " + Quote(desc))
		return err
	}
	return errors.New("no snapshot tool is installed")
}
