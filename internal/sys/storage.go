package sys

import (
	"container/heap"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

// ---------------------------------------------------------------------------
// Drives and partitions
// ---------------------------------------------------------------------------

type Volume struct {
	Device     string
	Label      string // friendly title
	Mount      string
	FSType     string
	Size, Used uint64
	Free       uint64
	Removable  bool
	Mounted    bool
	Model      string
	Parent     string // whole-disk device, for power-off
}

type lsblkDev struct {
	Name        string     `json:"name"`
	Path        string     `json:"path"`
	Label       string     `json:"label"`
	Model       string     `json:"model"`
	FSType      string     `json:"fstype"`
	Size        jsonNum    `json:"size"`
	Mountpoint  string     `json:"mountpoint"`
	Mountpoints []string   `json:"mountpoints"`
	RM          jsonBool   `json:"rm"`
	HotPlug     jsonBool   `json:"hotplug"`
	Type        string     `json:"type"`
	Children    []lsblkDev `json:"children"`
}

// lsblk has emitted both strings and native JSON types across versions.
type jsonNum uint64
type jsonBool bool

func (n *jsonNum) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" || s == "" {
		return nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	*n = jsonNum(v)
	return err
}

func (j *jsonBool) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	*j = jsonBool(s == "true" || s == "1")
	return nil
}

var skipFS = map[string]bool{"swap": true, "squashfs": true, "": true, "crypto_LUKS": true, "LVM2_member": true, "linux_raid_member": true}

// Volumes lists mounted filesystems plus removable/unmounted partitions the
// user may want to mount.
func Volumes() []Volume {
	var vols []Volume
	seen := map[string]bool{}
	if Has("lsblk") {
		out, err := Run("lsblk", "-J", "-b", "-o", "NAME,PATH,LABEL,MODEL,FSTYPE,SIZE,MOUNTPOINT,RM,HOTPLUG,TYPE")
		if err == nil {
			var doc struct {
				Blockdevices []lsblkDev `json:"blockdevices"`
			}
			if json.Unmarshal([]byte(out), &doc) == nil {
				var walk func(d, parent lsblkDev)
				walk = func(d, parent lsblkDev) {
					if d.Type == "loop" {
						return
					}
					if !skipFS[d.FSType] && (d.Type != "disk" || len(d.Children) == 0) {
						if v, ok := makeVolume(d, parent); ok {
							vols = append(vols, v)
							seen[v.Mount] = true
						}
					}
					p := parent
					if d.Type == "disk" {
						p = d
					}
					for _, c := range d.Children {
						walk(c, p)
					}
				}
				for _, d := range doc.Blockdevices {
					walk(d, lsblkDev{})
				}
			}
		}
	}
	// Fall back to the mount table for anything lsblk missed (or if lsblk
	// is missing entirely).
	if !seen["/"] {
		v := Volume{Mount: "/", Mounted: true}
		fillUsage(&v)
		vols = append([]Volume{v}, vols...)
	}
	for i := range vols {
		vols[i].Label = volumeTitle(vols[i])
	}
	sort.SliceStable(vols, func(i, j int) bool {
		rank := func(v Volume) int {
			switch {
			case v.Mount == "/":
				return 0
			case v.Mount == "/home":
				return 1
			case !v.Removable && v.Mounted:
				return 2
			case v.Removable:
				return 4
			}
			return 3
		}
		return rank(vols[i]) < rank(vols[j])
	})
	return vols
}

func makeVolume(d, parent lsblkDev) (Volume, bool) {
	v := Volume{Device: d.Path, FSType: d.FSType, Size: uint64(d.Size), Mount: d.Mountpoint, Label: d.Label,
		Removable: bool(d.RM) || bool(d.HotPlug) || bool(parent.RM) || bool(parent.HotPlug)}
	v.Model = strings.TrimSpace(parent.Model)
	if v.Model == "" {
		v.Model = strings.TrimSpace(d.Model)
	}
	v.Parent = parent.Path
	if v.Parent == "" {
		v.Parent = d.Path
	}
	if v.Mount == "" && len(d.Mountpoints) > 0 {
		v.Mount = d.Mountpoints[0]
	}
	switch {
	case v.Mount == "[SWAP]", v.Mount == "/boot", v.Mount == "/boot/efi", v.Mount == "/efi", strings.HasPrefix(v.Mount, "/snap/"):
		return v, false
	}
	v.Mounted = v.Mount != ""
	// Small unmounted internal partitions are EFI/recovery; not useful here.
	if !v.Mounted && !v.Removable && v.Size < 2<<30 {
		return v, false
	}
	fillUsage(&v)
	return v, true
}

func fillUsage(v *Volume) {
	if !v.Mounted {
		return
	}
	var st syscall.Statfs_t
	if syscall.Statfs(v.Mount, &st) == nil {
		bs := uint64(st.Bsize)
		v.Size = st.Blocks * bs
		v.Free = st.Bavail * bs
		v.Used = (st.Blocks - st.Bfree) * bs
	}
}

func volumeTitle(v Volume) string {
	switch {
	case v.Mount == "/":
		return "System drive"
	case v.Mount == "/home":
		return "Home"
	case v.Label != "" && v.Label != v.Device:
		return v.Label
	case v.Model != "" && v.Removable:
		return v.Model
	case v.Mount != "":
		return filepath.Base(v.Mount)
	}
	return HumanBytes(v.Size) + " volume"
}

func MountVolume(dev string) (string, error) {
	return Run("udisksctl", "mount", "-b", dev)
}

func UnmountVolume(dev string) error {
	_, err := Run("udisksctl", "unmount", "-b", dev)
	return err
}

// EjectVolume unmounts and powers off a removable drive.
func EjectVolume(dev, parent string) error {
	if err := UnmountVolume(dev); err != nil && !strings.Contains(err.Error(), "not mounted") {
		return err
	}
	if parent != "" {
		Run("udisksctl", "power-off", "-b", parent)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Disk usage analyser
// ---------------------------------------------------------------------------

type Category int

const (
	CatApps Category = iota
	CatImages
	CatVideos
	CatAudio
	CatDocuments
	CatArchives
	CatCode
	CatCache
	CatTrash
	CatOther
	NumCategories
)

var CategoryNames = [NumCategories]string{"Apps & games", "Images", "Videos", "Music & audio", "Documents", "Archives & installers", "Code & dev files", "Cache", "Trash", "Other files"}

var extCategory = map[string]Category{}

func init() {
	add := func(c Category, exts string) {
		for _, e := range strings.Fields(exts) {
			extCategory["."+e] = c
		}
	}
	add(CatImages, "jpg jpeg png gif webp bmp tif tiff heic heif raw cr2 nef arw dng svg psd xcf kra ico avif")
	add(CatVideos, "mp4 mkv webm avi mov wmv flv m4v mpg mpeg 3gp ts vob")
	add(CatAudio, "mp3 flac wav ogg opus m4a aac wma aiff alac mid midi")
	add(CatDocuments, "pdf doc docx odt rtf txt md xls xlsx ods csv ppt pptx odp epub mobi djvu tex")
	add(CatArchives, "zip tar gz tgz bz2 xz zst 7z rar iso img deb rpm appimage flatpakref dmg exe msi run bin")
	add(CatCode, "go rs c h cpp hpp py js ts jsx tsx java kt rb php swift o a so class jar pyc whl")
}

type DirNode struct {
	Name     string
	Size     uint64
	Files    int
	Parent   *DirNode
	Children []*DirNode
}

func (n *DirNode) Path() string {
	if n.Parent == nil {
		return n.Name
	}
	return filepath.Join(n.Parent.Path(), n.Name)
}

type FileEntry struct {
	Path string
	Size uint64
}

type ScanResult struct {
	Root       *DirNode
	ByCategory [NumCategories]uint64
	Largest    []FileEntry
}

// Scanner walks a directory tree concurrently. Progress counters are safe
// to read while it runs.
type Scanner struct {
	FilesSeen atomic.Int64
	BytesSeen atomic.Uint64
	cancel    atomic.Bool
}

func (s *Scanner) Cancel() { s.cancel.Store(true) }

type largestHeap []FileEntry

func (h largestHeap) Len() int           { return len(h) }
func (h largestHeap) Less(i, j int) bool { return h[i].Size < h[j].Size }
func (h largestHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *largestHeap) Push(x any)        { *h = append(*h, x.(FileEntry)) }
func (h *largestHeap) Pop() any          { o := *h; x := o[len(o)-1]; *h = o[:len(o)-1]; return x }

func (s *Scanner) Scan(root string) (*ScanResult, error) {
	st, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	dev := devOf(st)
	home, _ := os.UserHomeDir()
	special := map[string]Category{
		filepath.Join(home, ".cache"):               CatCache,
		filepath.Join(home, ".local/share/Trash"):   CatTrash,
		filepath.Join(home, ".local/share/flatpak"): CatApps,
		filepath.Join(home, ".var/app"):             CatApps,
		filepath.Join(home, "snap"):                 CatApps,
		filepath.Join(home, ".local/share/Steam"):   CatApps,
		filepath.Join(home, ".steam"):               CatApps,
		filepath.Join(home, ".local/share/lutris"):  CatApps,
		filepath.Join(home, ".wine"):                CatApps,
		filepath.Join(home, "go/pkg"):               CatCode,
		filepath.Join(home, ".npm"):                 CatCode,
		filepath.Join(home, ".cargo"):               CatCode,
		filepath.Join(home, ".rustup"):              CatCode,
		filepath.Join(home, ".gradle"):              CatCode,
		filepath.Join(home, ".m2"):                  CatCode,
		filepath.Join(home, ".nvm"):                 CatCode,
		filepath.Join(home, ".vscode"):              CatCode,
		filepath.Join(home, ".local/lib"):           CatCode,
	}

	res := &ScanResult{Root: &DirNode{Name: root}}
	var mu sync.Mutex
	var cats [NumCategories]uint64
	largest := &largestHeap{}
	const keepLargest = 60
	const largeThreshold = 20 << 20

	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	var walk func(node *DirNode, path string, cat Category)
	walk = func(node *DirNode, path string, cat Category) {
		defer wg.Done()
		if s.cancel.Load() {
			return
		}
		sem <- struct{}{}
		f, err := os.Open(path)
		if err != nil {
			<-sem
			return
		}
		names, _ := f.Readdirnames(-1)
		f.Close()
		var local [NumCategories]uint64
		var files int
		var sizeHere uint64
		var bigs []FileEntry
		type sub struct {
			n   *DirNode
			p   string
			cat Category
		}
		var subs []sub
		for _, name := range names {
			p := path + "/" + name
			var st syscall.Stat_t
			if syscall.Lstat(p, &st) != nil {
				continue
			}
			mode := st.Mode & syscall.S_IFMT
			switch mode {
			case syscall.S_IFDIR:
				if uint64(st.Dev) != dev {
					continue // don't cross into other filesystems
				}
				if p == "/proc" || p == "/sys" || p == "/dev" || p == "/run" {
					continue
				}
				c := cat
				if sc, ok := special[p]; ok {
					c = sc
				}
				child := &DirNode{Name: name, Parent: node, Size: uint64(st.Blocks) * 512}
				node.Children = append(node.Children, child)
				subs = append(subs, sub{child, p, c})
			case syscall.S_IFREG:
				size := uint64(st.Blocks) * 512
				if size == 0 {
					size = uint64(st.Size)
				}
				if st.Nlink > 1 {
					size /= uint64(st.Nlink)
				}
				sizeHere += size
				files++
				c := cat
				if c == CatOther {
					if ec, ok := extCategory[strings.ToLower(filepath.Ext(name))]; ok {
						c = ec
					}
				}
				local[c] += size
				if size >= largeThreshold {
					bigs = append(bigs, FileEntry{Path: p, Size: size})
				}
			}
		}
		<-sem
		node.Size += sizeHere
		node.Files = files
		s.FilesSeen.Add(int64(files))
		s.BytesSeen.Add(sizeHere)
		mu.Lock()
		for i := range local {
			cats[i] += local[i]
		}
		for _, b := range bigs {
			if largest.Len() < keepLargest {
				heap.Push(largest, b)
			} else if b.Size > (*largest)[0].Size {
				(*largest)[0] = b
				heap.Fix(largest, 0)
			}
		}
		mu.Unlock()
		for _, sb := range subs {
			wg.Add(1)
			// Recurse inline once the semaphore is saturated to avoid an
			// explosion of goroutines on huge trees.
			if len(sem) < cap(sem) {
				go walk(sb.n, sb.p, sb.cat)
			} else {
				walk(sb.n, sb.p, sb.cat)
			}
		}
	}
	rootCat := CatOther
	if c, ok := special[root]; ok {
		rootCat = c
	}
	wg.Add(1)
	walk(res.Root, root, rootCat)
	wg.Wait()
	if s.cancel.Load() {
		return nil, errors.New("cancelled")
	}
	finalize(res.Root)
	res.ByCategory = cats
	res.Largest = append([]FileEntry(nil), (*largest)...)
	sort.Slice(res.Largest, func(i, j int) bool { return res.Largest[i].Size > res.Largest[j].Size })
	return res, nil
}

// finalize propagates sizes upwards and sorts children largest-first.
func finalize(n *DirNode) uint64 {
	for _, c := range n.Children {
		n.Size += finalize(c)
		n.Files += c.Files
	}
	sort.Slice(n.Children, func(i, j int) bool { return n.Children[i].Size > n.Children[j].Size })
	return n.Size
}

// Remove deletes a node from the tree after the files were removed on disk.
func (n *DirNode) Remove() {
	p := n.Parent
	if p == nil {
		return
	}
	for i, c := range p.Children {
		if c == n {
			p.Children = append(p.Children[:i], p.Children[i+1:]...)
			break
		}
	}
	for a := p; a != nil; a = a.Parent {
		a.Size -= n.Size
		a.Files -= n.Files
	}
}

func devOf(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev)
	}
	return 0
}

// DirFiles lists regular files directly inside dir, largest first.
func DirFiles(dir string, limit int) []FileEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []FileEntry
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		var st syscall.Stat_t
		if syscall.Lstat(filepath.Join(dir, e.Name()), &st) != nil {
			continue
		}
		out = append(out, FileEntry{Path: filepath.Join(dir, e.Name()), Size: uint64(st.Blocks) * 512})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// DirSize computes the disk usage of a path (used for cleanup estimates).
func DirSize(path string) uint64 {
	var total uint64
	filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			var st syscall.Stat_t
			if syscall.Lstat(p, &st) == nil {
				total += uint64(st.Blocks) * 512
			}
		}
		return nil
	})
	return total
}

// MoveToTrash prefers the desktop trash so mistakes can be undone.
func MoveToTrash(path string) error {
	if Has("gio") {
		if _, err := Run("gio", "trash", path); err == nil {
			return nil
		}
	}
	if Has("trash-put") {
		_, err := Run("trash-put", path)
		return err
	}
	return errors.New("no trash available; use Delete permanently instead")
}

// systemTrees hold the operating system itself. Files in there belong to
// the package manager and are never deleted with administrator rights from
// the file browser: a wrong click could leave the computer unbootable.
var systemTrees = []string{"/bin", "/boot", "/dev", "/efi", "/etc", "/lib", "/lib32", "/lib64", "/libx32",
	"/proc", "/root", "/run", "/sbin", "/snap", "/sys", "/usr", "/var/lib", "/var/cache/apt", "/nix", "/gnu"}

// protectedDirs may contain deletable things but must never be deleted
// themselves.
var protectedDirs = []string{"/", "/home", "/media", "/mnt", "/opt", "/srv", "/tmp", "/var", "/var/log", "/var/tmp", "/var/cache"}

func isWithin(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+"/")
}

// deletionBlocked explains why a path must not be deleted, or returns "".
func deletionBlocked(clean, home string) string {
	if !filepath.IsAbs(clean) {
		return "only full paths can be deleted"
	}
	for _, d := range protectedDirs {
		if clean == d {
			return clean + " is a system folder and can't be deleted"
		}
	}
	if home != "" && (clean == home || clean == filepath.Dir(home)) {
		return "your home folder can't be deleted"
	}
	return ""
}

func DeletePermanently(path string) error {
	home, _ := os.UserHomeDir()
	clean := filepath.Clean(path)
	if why := deletionBlocked(clean, home); why != "" {
		return errors.New(why)
	}
	for _, t := range systemTrees {
		if isWithin(clean, t) {
			return errors.New("this belongs to the operating system; remove the app that owns it instead")
		}
	}
	err := os.RemoveAll(clean)
	if err != nil && errors.Is(err, os.ErrPermission) {
		// Resolve symlinks in the parent so the check above can't be
		// side-stepped with a link that points into a system folder.
		parent, perr := filepath.EvalSymlinks(filepath.Dir(clean))
		if perr != nil {
			return err
		}
		real := filepath.Join(parent, filepath.Base(clean))
		if why := deletionBlocked(real, home); why != "" {
			return errors.New(why)
		}
		for _, t := range systemTrees {
			if isWithin(real, t) {
				return errors.New("this belongs to the operating system; remove the app that owns it instead")
			}
		}
		_, err = RunRoot("rm -rf --one-file-system -- " + Quote(real))
	}
	return err
}

func OpenPath(path string) error { return Start("xdg-open", path) }

// RevealPath opens the file manager with the file selected where supported.
func RevealPath(path string) error {
	if Has("nautilus") {
		return Start("nautilus", "--select", path)
	}
	if Has("dolphin") {
		return Start("dolphin", "--select", path)
	}
	if Has("nemo") {
		return Start("nemo", path)
	}
	return Start("xdg-open", filepath.Dir(path))
}
