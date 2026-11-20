package sys

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// CleanupTask is one row of the "Free up space" card.
type CleanupTask struct {
	ID          string
	Title       string
	Description string
	Size        uint64 // bytes that would be freed; 0 when unknown
	SizeKnown   bool
	NeedsRoot   bool
	Run         func() error
}

// CleanupTasks measures every applicable cleanup. It touches the disk and
// runs package managers, so call it off the UI goroutine.
func CleanupTasks() []CleanupTask {
	home, _ := os.UserHomeDir()
	var tasks []CleanupTask

	trash := filepath.Join(home, ".local/share/Trash")
	tasks = append(tasks, CleanupTask{
		ID: "trash", Title: "Trash", Description: "Files you deleted but haven't emptied yet",
		Size: DirSize(trash), SizeKnown: true,
		Run: func() error {
			if Has("gio") {
				if _, err := Run("gio", "trash", "--empty"); err == nil {
					return nil
				}
			}
			for _, sub := range []string{"files", "info", "expunged"} {
				clearDir(filepath.Join(trash, sub))
			}
			return nil
		},
	})

	cache := filepath.Join(home, ".cache")
	tasks = append(tasks, CleanupTask{
		ID: "cache", Title: "App cache", Description: "Temporary files apps keep to load faster; they are rebuilt when needed",
		Size: DirSize(cache), SizeKnown: true,
		Run: func() error { clearDir(cache); return nil },
	})

	switch PackageManager() {
	case "apt-get":
		tasks = append(tasks, CleanupTask{
			ID: "pkgcache", Title: "Downloaded packages", Description: "Installer files left behind after updates",
			Size: DirSize("/var/cache/apt/archives"), SizeKnown: true, NeedsRoot: true,
			Run: func() error { _, err := RunRoot("apt-get " + aptLock + "clean"); return err },
		})
		if n, size := aptAutoremove(); n > 0 {
			tasks = append(tasks, CleanupTask{
				ID: "autoremove", Title: "Unused packages", Description: fmt.Sprintf("%d package(s) installed as dependencies that nothing needs any more", n),
				Size: size, SizeKnown: size > 0, NeedsRoot: true,
				Run: func() error {
					_, err := RunRoot("DEBIAN_FRONTEND=noninteractive apt-get " + aptLock + "autoremove -y")
					return err
				},
			})
		}
	case "dnf":
		cacheDir := "/var/cache/dnf"
		if dirExists("/var/cache/libdnf5") {
			cacheDir = "/var/cache/libdnf5"
		}
		tasks = append(tasks, CleanupTask{
			ID: "pkgcache", Title: "Package cache", Description: "Cached package metadata and downloads",
			Size: DirSize(cacheDir), SizeKnown: true, NeedsRoot: true,
			Run: func() error { _, err := RunRoot("dnf clean all"); return err },
		})
		tasks = append(tasks, CleanupTask{
			ID: "autoremove", Title: "Unused packages", Description: "Packages installed as dependencies that nothing needs any more",
			NeedsRoot: true,
			Run:       func() error { _, err := RunRoot("dnf -y autoremove"); return err },
		})
	case "zypper":
		tasks = append(tasks, CleanupTask{
			ID: "pkgcache", Title: "Package cache", Description: "Downloaded packages and repository metadata",
			Size: DirSize("/var/cache/zypp"), SizeKnown: true, NeedsRoot: true,
			Run: func() error { _, err := RunRoot("zypper -n clean --all"); return err },
		})
	case "xbps-install":
		tasks = append(tasks, CleanupTask{
			ID: "pkgcache", Title: "Package cache", Description: "Old package downloads and orphaned dependencies",
			Size: DirSize("/var/cache/xbps"), SizeKnown: true, NeedsRoot: true,
			Run: func() error { _, err := RunRoot("xbps-remove -Oo -y"); return err },
		})
	case "rpm-ostree":
		tasks = append(tasks, CleanupTask{
			ID: "pkgcache", Title: "Update cache", Description: "Temporary files and cached repository data from system updates",
			NeedsRoot: true,
			Run:       func() error { _, err := RunRoot("rpm-ostree cleanup -bm"); return err },
		})
	case "pacman":
		tasks = append(tasks, CleanupTask{
			ID: "pkgcache", Title: "Package cache", Description: "Old versions of packages kept by pacman",
			Size: DirSize("/var/cache/pacman/pkg"), SizeKnown: true, NeedsRoot: true,
			Run: func() error {
				if Has("paccache") {
					_, err := RunRoot("paccache -rk1")
					return err
				}
				_, err := RunRoot("pacman -Sc --noconfirm")
				return err
			},
		})
		if out, err := Run("pacman", "-Qdtq"); err == nil && strings.TrimSpace(out) != "" {
			n := len(strings.Fields(out))
			tasks = append(tasks, CleanupTask{
				ID: "autoremove", Title: "Unused packages", Description: fmt.Sprintf("%d package(s) installed as dependencies that nothing needs any more", n),
				NeedsRoot: true,
				// Re-queried as root so the list can't go stale in between.
				Run: func() error {
					_, err := RunRoot(`orphans="$(pacman -Qdtq)"; [ -z "$orphans" ] || pacman -Rns --noconfirm -- $orphans`)
					return err
				},
			})
		}
	}

	if Has("journalctl") {
		size := journalSize()
		if size > 120<<20 {
			tasks = append(tasks, CleanupTask{
				ID: "journal", Title: "Old system logs", Description: "Keeps the most recent 100 MB of logs",
				Size: size - 100<<20, SizeKnown: true, NeedsRoot: true,
				Run: func() error { _, err := RunRoot("journalctl --vacuum-size=100M"); return err },
			})
		}
	}

	if Has("snap") {
		if revs, size := disabledSnaps(); len(revs) > 0 {
			tasks = append(tasks, CleanupTask{
				ID: "snaps", Title: "Old Snap versions", Description: fmt.Sprintf("%d previous version(s) kept for rollback", len(revs)),
				Size: size, SizeKnown: true, NeedsRoot: true,
				Run: func() error {
					var sb strings.Builder
					for _, r := range revs {
						fmt.Fprintf(&sb, "snap remove %s --revision=%s; ", Quote(r[0]), Quote(r[1]))
					}
					_, err := RunRoot(sb.String())
					return err
				},
			})
		}
	}

	if Has("flatpak") {
		tasks = append(tasks, CleanupTask{
			ID: "flatpak", Title: "Unused Flatpak runtimes", Description: "Shared libraries no installed app depends on",
			Run: func() error {
				_, err := RunTimeout(5*time.Minute, "flatpak", "uninstall", "--unused", "-y", "--noninteractive")
				return err
			},
		})
	}

	if st, err := os.Stat("/var/crash"); err == nil && st.IsDir() {
		if size := DirSize("/var/crash"); size > 0 {
			tasks = append(tasks, CleanupTask{
				ID: "crash", Title: "Crash reports", Description: "Diagnostic dumps from apps that crashed",
				Size: size, SizeKnown: true, NeedsRoot: true,
				Run: func() error { _, err := RunRoot("rm -rf /var/crash/*"); return err },
			})
		}
	}

	thumbs := filepath.Join(home, ".thumbnails")
	if size := DirSize(thumbs); size > 0 {
		tasks = append(tasks, CleanupTask{
			ID: "thumbs", Title: "Old thumbnail cache", Description: "Preview images from older desktop versions",
			Size: size, SizeKnown: true,
			Run: func() error { return os.RemoveAll(thumbs) },
		})
	}
	return tasks
}

func clearDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

var journalRe = regexp.MustCompile(`take up ([0-9.]+)([KMGT])`)

func journalSize() uint64 {
	out, _ := Run("journalctl", "--disk-usage")
	m := journalRe.FindStringSubmatch(out)
	if m == nil {
		return DirSize("/var/log/journal")
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	mult := map[string]float64{"K": 1 << 10, "M": 1 << 20, "G": 1 << 30, "T": 1 << 40}[m[2]]
	return uint64(v * mult)
}

func aptAutoremove() (int, uint64) {
	out, err := Run("apt-get", "-s", "autoremove")
	if err != nil {
		return 0, 0
	}
	n := 0
	var size uint64
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "Remv" {
			n++
			pkg := f[1]
			if s, err := Run("dpkg-query", "-W", "-f=${Installed-Size}", pkg); err == nil {
				kb, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
				size += kb * 1024
			}
		}
	}
	return n, size
}

func disabledSnaps() ([][2]string, uint64) {
	out, err := Run("snap", "list", "--all")
	if err != nil {
		return nil, 0
	}
	var revs [][2]string
	var size uint64
	for _, l := range strings.Split(out, "\n")[1:] {
		f := strings.Fields(l)
		if len(f) >= 6 && strings.Contains(f[len(f)-1], "disabled") {
			revs = append(revs, [2]string{f[0], f[2]})
			if st, err := os.Stat(fmt.Sprintf("/var/lib/snapd/snaps/%s_%s.snap", f[0], f[2])); err == nil {
				size += uint64(st.Size())
			}
		}
	}
	return revs, size
}
