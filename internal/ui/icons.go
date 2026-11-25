package ui

import (
	"bytes"
	_ "golang.org/x/image/webp"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"strings"
	"sync"

	"gioui.org/op/paint"
	"gioui.org/widget"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/exp/shiny/materialdesign/icons"
	xdraw "golang.org/x/image/draw"
)

func mustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

var (
	IcOverview      = mustIcon(icons.ActionDashboard)
	IcWifi          = mustIcon(icons.DeviceNetworkWiFi)
	IcWifiOff       = mustIcon(icons.DeviceSignalWiFiOff)
	IcWifi1         = mustIcon(icons.DeviceSignalWiFi1Bar)
	IcWifi2         = mustIcon(icons.DeviceSignalWiFi2Bar)
	IcWifi3         = mustIcon(icons.DeviceSignalWiFi3Bar)
	IcWifi4         = mustIcon(icons.DeviceSignalWiFi4Bar)
	IcWifiLock      = mustIcon(icons.DeviceSignalWiFi4BarLock)
	IcEthernet      = mustIcon(icons.ActionSettingsEthernet)
	IcHotspot       = mustIcon(icons.DeviceWiFiTethering)
	IcAirplane      = mustIcon(icons.DeviceAirplaneModeActive)
	IcBluetooth     = mustIcon(icons.DeviceBluetooth)
	IcBTConnected   = mustIcon(icons.DeviceBluetoothConnected)
	IcBTSearch      = mustIcon(icons.DeviceBluetoothSearching)
	IcDisplay       = mustIcon(icons.HardwareDesktopWindows)
	IcPrint         = mustIcon(icons.ActionPrint)
	IcScanner       = mustIcon(icons.HardwareScanner)
	IcPeople        = mustIcon(icons.SocialPeople)
	IcPersonAdd     = mustIcon(icons.SocialPersonAdd)
	IcFingerprint   = mustIcon(icons.ActionFingerprint)
	IcRotation      = mustIcon(icons.DeviceScreenLockRotation)
	IcBuild         = mustIcon(icons.ActionBuild)
	IcBackup        = mustIcon(icons.ActionSettingsBackupRestore)
	IcMonitor       = mustIcon(icons.HardwareDesktopMac)
	IcAspect        = mustIcon(icons.ActionAspectRatio)
	IcArrowUp2      = mustIcon(icons.HardwareKeyboardArrowUp)
	IcMemory        = mustIcon(icons.HardwareMemory)
	IcExtension     = mustIcon(icons.ActionExtension)
	IcDNS           = mustIcon(icons.ActionDNS)
	IcDevices       = mustIcon(icons.DeviceDevices)
	IcBrightness    = mustIcon(icons.DeviceBrightnessMedium)
	IcNight         = mustIcon(icons.ImageBrightness3)
	IcSound         = mustIcon(icons.AVVolumeUp)
	IcVolumeOff     = mustIcon(icons.AVVolumeOff)
	IcMic           = mustIcon(icons.AVMic)
	IcMicOff        = mustIcon(icons.AVMicOff)
	IcSpeaker       = mustIcon(icons.HardwareSpeaker)
	IcHeadset       = mustIcon(icons.HardwareHeadset)
	IcBattery       = mustIcon(icons.DeviceBatteryFull)
	IcBatteryChg    = mustIcon(icons.DeviceBatteryChargingFull)
	IcBattery50     = mustIcon(icons.DeviceBattery50)
	IcBattery20     = mustIcon(icons.DeviceBattery20)
	IcPower         = mustIcon(icons.ActionPowerSettingsNew)
	IcPlug          = mustIcon(icons.NotificationPower)
	IcFan           = mustIcon(icons.HardwareToys)
	IcThermo        = mustIcon(icons.ImageWBSunny)
	IcCPU           = mustIcon(icons.HardwareMemory)
	IcStorage       = mustIcon(icons.DeviceStorage)
	IcSD            = mustIcon(icons.DeviceSDStorage)
	IcUSB           = mustIcon(icons.DeviceUSB)
	IcApps          = mustIcon(icons.NavigationApps)
	IcStartup       = mustIcon(icons.ActionLaunch)
	IcTasks         = mustIcon(icons.ActionAssessment)
	IcServices      = mustIcon(icons.ActionSettingsApplications)
	IcUpdates       = mustIcon(icons.ActionSystemUpdateAlt)
	IcAppearance    = mustIcon(icons.ImagePalette)
	IcMouse         = mustIcon(icons.HardwareMouse)
	IcKeyboard      = mustIcon(icons.HardwareKeyboard)
	IcTouchpad      = mustIcon(icons.ActionTouchApp)
	IcClock         = mustIcon(icons.DeviceAccessTime)
	IcGlobe         = mustIcon(icons.SocialPublic)
	IcInfo          = mustIcon(icons.ActionInfoOutline)
	IcLaptop        = mustIcon(icons.HardwareLaptop)
	IcComputer      = mustIcon(icons.HardwareComputer)
	IcDelete        = mustIcon(icons.ActionDelete)
	IcDeleteSweep   = mustIcon(icons.ContentDeleteSweep)
	IcFolder        = mustIcon(icons.FileFolder)
	IcFolderOpen    = mustIcon(icons.FileFolderOpen)
	IcFile          = mustIcon(icons.EditorInsertDriveFile)
	IcImage         = mustIcon(icons.ImageImage)
	IcMovie         = mustIcon(icons.AVMovie)
	IcMusic         = mustIcon(icons.ImageMusicNote)
	IcDoc           = mustIcon(icons.ActionDescription)
	IcArchive       = mustIcon(icons.ContentArchive)
	IcCode          = mustIcon(icons.ActionCode)
	IcCache         = mustIcon(icons.ActionCached)
	IcSearch        = mustIcon(icons.ActionSearch)
	IcClose         = mustIcon(icons.NavigationClose)
	IcBack          = mustIcon(icons.NavigationArrowBack)
	IcChevronRight  = mustIcon(icons.NavigationChevronRight)
	IcExpandMore    = mustIcon(icons.NavigationExpandMore)
	IcRefresh       = mustIcon(icons.NavigationRefresh)
	IcArrowDown     = mustIcon(icons.NavigationArrowDownward)
	IcArrowUp       = mustIcon(icons.NavigationArrowUpward)
	IcCheck         = mustIcon(icons.NavigationCheck)
	IcCheckCircle   = mustIcon(icons.ActionCheckCircle)
	IcWarning       = mustIcon(icons.AlertWarning)
	IcError         = mustIcon(icons.AlertErrorOutline)
	IcLock          = mustIcon(icons.ActionLock)
	IcLockOpen      = mustIcon(icons.ActionLockOpen)
	IcOpen          = mustIcon(icons.ActionOpenInNew)
	IcAdd           = mustIcon(icons.ContentAdd)
	IcRemove        = mustIcon(icons.ContentRemoveCircleOutline)
	IcPlay          = mustIcon(icons.AVPlayArrow)
	IcStop          = mustIcon(icons.AVStop)
	IcRestart       = mustIcon(icons.ActionAutorenew)
	IcEject         = mustIcon(icons.ActionEject)
	IcCopy          = mustIcon(icons.ContentContentCopy)
	IcEdit          = mustIcon(icons.EditorModeEdit)
	IcNotif         = mustIcon(icons.SocialNotifications)
	IcNotifOff      = mustIcon(icons.SocialNotificationsOff)
	IcWallpaper     = mustIcon(icons.DeviceWallpaper)
	IcDark          = mustIcon(icons.ImageBrightness2)
	IcTune          = mustIcon(icons.ImageTune)
	IcSpeed         = mustIcon(icons.ActionTrendingUp)
	IcShield        = mustIcon(icons.ActionVerifiedUser)
	IcAccessibility = mustIcon(icons.ActionAccessibility)
	IcDefaultApps   = mustIcon(icons.ActionStars)
	IcMinimize      = mustIcon(icons.ContentRemove)
	IcMaximize      = mustIcon(icons.NavigationFullscreen)
	IcRestore       = mustIcon(icons.NavigationFullscreenExit)
	IcSettings      = mustIcon(icons.ActionSettings)
	IcSleep         = mustIcon(icons.ImageBrightness3)
	IcLogout        = mustIcon(icons.ActionExitToApp)
	IcFirmware      = mustIcon(icons.HardwareDeveloperBoard)
	IcCoffee        = mustIcon(icons.PlacesFreeBreakfast)
	IcFirewall      = mustIcon(icons.HardwareSecurity)
	IcGPU           = mustIcon(icons.HardwareVideogameAsset)
	IcBatterySaver  = mustIcon(icons.DeviceBatteryStd)
	IcBolt          = mustIcon(icons.ImageFlashOn)
	IcBalance       = mustIcon(icons.ImageTonality)
	IcSwap          = mustIcon(icons.ActionSwapHoriz)
	IcTimer         = mustIcon(icons.ImageTimer)
	IcPerson        = mustIcon(icons.ActionAccountCircle)
	IcDock          = mustIcon(icons.ActionViewColumn)
	IcText          = mustIcon(icons.EditorFormatSize)
	IcAnimation     = mustIcon(icons.ActionAutorenew)
	IcHistory       = mustIcon(icons.ActionHistory)
	IcSort          = mustIcon(icons.ContentSort)
	IcPin           = mustIcon(icons.MapsPlace)
	IcLink          = mustIcon(icons.ContentLink)
	IcVisibility    = mustIcon(icons.ActionVisibility)
	IcVisibilityOff = mustIcon(icons.ActionVisibilityOff)
)

// ---------------------------------------------------------------------------
// Bitmap icons (app icons, wallpaper thumbnails)
// ---------------------------------------------------------------------------

// ImageCache decodes images off the UI goroutine. Get returns false until
// the image is ready; invalidate is called when one finishes loading.
type ImageCache struct {
	mu         sync.Mutex
	items      map[string]*imgItem
	invalidate func()
	sem        chan struct{}
}

type imgItem struct {
	op    paint.ImageOp
	ready bool
	ok    bool
}

func NewImageCache(invalidate func()) *ImageCache {
	return &ImageCache{items: map[string]*imgItem{}, invalidate: invalidate, sem: make(chan struct{}, 4)}
}

// Get returns an image scaled to fit px×px (keeping aspect ratio).
func (c *ImageCache) Get(path string, px int) (paint.ImageOp, bool) {
	if path == "" {
		return paint.ImageOp{}, false
	}
	key := path
	c.mu.Lock()
	it, ok := c.items[key]
	if !ok {
		it = &imgItem{}
		c.items[key] = it
		go func() {
			c.sem <- struct{}{}
			img := loadImage(path, px)
			<-c.sem
			c.mu.Lock()
			it.ready = true
			if img != nil {
				it.op = paint.NewImageOp(img)
				it.ok = true
			}
			c.mu.Unlock()
			c.invalidate()
		}()
	}
	defer c.mu.Unlock()
	return it.op, it.ready && it.ok
}

func loadImage(path string, px int) image.Image {
	if strings.HasSuffix(strings.ToLower(path), ".svg") {
		return rasterSVG(path, px)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return fit(src, px)
}

func fit(src image.Image, px int) image.Image {
	b := src.Bounds()
	if b.Dx() <= px && b.Dy() <= px {
		return src
	}
	w, h := px, px
	if b.Dx() > b.Dy() {
		h = px * b.Dy() / b.Dx()
	} else {
		w = px * b.Dx() / b.Dy()
	}
	dst := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func rasterSVG(path string, px int) (img image.Image) {
	defer func() {
		if recover() != nil { // oksvg panics on some exotic files
			img = nil
		}
	}()
	icon, err := oksvg.ReadIcon(path, oksvg.IgnoreErrorMode)
	if err != nil {
		return nil
	}
	icon.SetTarget(0, 0, float64(px), float64(px))
	rgba := image.NewRGBA(image.Rect(0, 0, px, px))
	icon.Draw(rasterx.NewDasher(px, px, rasterx.NewScannerGV(px, px, rgba, rgba.Bounds())), 1)
	return rgba
}

// DecodePNG is used for the embedded app icon.
func DecodePNG(b []byte) image.Image {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return img
}
