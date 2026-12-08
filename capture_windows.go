package main

import (
	"image"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	captureUser32 = windows.NewLazySystemDLL("user32.dll")
	captureGDI32  = windows.NewLazySystemDLL("gdi32.dll")
	captureDWMAPI = windows.NewLazySystemDLL("dwmapi.dll")

	captureWindowText          = captureUser32.NewProc("GetWindowTextW")
	captureIsIconic            = captureUser32.NewProc("IsIconic")
	captureMonitorFromWindow   = captureUser32.NewProc("MonitorFromWindow")
	captureClientRect          = captureUser32.NewProc("GetClientRect")
	captureClientToScreen      = captureUser32.NewProc("ClientToScreen")
	captureGetDC               = captureUser32.NewProc("GetDC")
	captureGetDCEx             = captureUser32.NewProc("GetDCEx")
	captureReleaseDC           = captureUser32.NewProc("ReleaseDC")
	captureSetThreadDPIContext = captureUser32.NewProc("SetThreadDpiAwarenessContext")

	captureGetClipBox         = captureGDI32.NewProc("GetClipBox")
	captureCreateCompatibleDC = captureGDI32.NewProc("CreateCompatibleDC")
	captureDeleteDC           = captureGDI32.NewProc("DeleteDC")
	captureCreateDIBSection   = captureGDI32.NewProc("CreateDIBSection")
	captureSelectObject       = captureGDI32.NewProc("SelectObject")
	captureDeleteObject       = captureGDI32.NewProc("DeleteObject")
	captureBitBlt             = captureGDI32.NewProc("BitBlt")
	captureGDIFlush           = captureGDI32.NewProc("GdiFlush")
	captureDWMFlush           = captureDWMAPI.NewProc("DwmFlush")
)

func foregroundGameWindow() windows.HWND {
	hwnd := windows.GetForegroundWindow()
	if hwnd == 0 || !windows.IsWindowVisible(hwnd) {
		return 0
	}
	if minimized, _, _ := captureIsIconic.Call(uintptr(hwnd)); minimized != 0 {
		return 0
	}

	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == windows.GetCurrentProcessId() {
		return 0
	}
	var titleBuf [64]uint16
	captureWindowText.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	title := strings.TrimSpace(windows.UTF16ToString(titleBuf[:]))
	if title != "星布谷地" && !strings.EqualFold(title, "Petit Planet") && !strings.EqualFold(title, "PetitPlanet") {
		return 0
	}

	// Verify the executable too: a browser, launcher, or tool can use the same caption.
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(process)
	var path [windows.MAX_PATH]uint16
	size := uint32(len(path))
	if err := windows.QueryFullProcessImageName(process, 0, &path[0], &size); err != nil {
		return 0
	}
	if !strings.EqualFold(filepath.Base(windows.UTF16ToString(path[:size])), "PetitPlanet.exe") || windows.GetForegroundWindow() != hwnd {
		return 0
	}
	return hwnd
}

func gameForeground() bool { return foregroundGameWindow() != 0 }

// gameWorkArea returns the foreground game's monitor work area after MyGo starts.
func gameWorkArea() (x, y, w, h int, ok bool) {
	hwnd := foregroundGameWindow()
	if hwnd == 0 {
		return 0, 0, 0, 0, false
	}
	const monitorDefaultToNull = 0
	monitor, _, _ := captureMonitorFromWindow.Call(uintptr(hwnd), monitorDefaultToNull)
	if monitor == 0 {
		return 0, 0, 0, 0, false
	}
	// MyGo's Windows Display.ID is the HMONITOR. WorkArea is already in
	// MyGo's screen space, including mixed DPI and negative monitor origins.
	for _, display := range mygo.Screen.Displays() {
		if display.ID == int64(monitor) {
			area := display.WorkArea
			if area.Width > 0 && area.Height > 0 && windows.GetForegroundWindow() == hwnd {
				return area.X, area.Y, area.Width, area.Height, true
			}
			break
		}
	}
	return 0, 0, 0, 0, false
}

// captureGame samples only the visible foreground game's client rectangle.
// The window DC can expose an old frame for GPU-rendered games, so use screen
// coordinates for the pixel copy. Keep the app overlay hidden until it returns.
func captureGame() (image.Image, error) {
	hwnd := foregroundGameWindow()
	if hwnd == 0 {
		return nil, problem("switch to Petit Planet (星布谷地) before capturing")
	}

	// ReleaseDC and GdiFlush must run on the same OS thread as the GDI calls.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if captureSetThreadDPIContext.Find() == nil {
		const dpiPerMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
		if old, _, _ := captureSetThreadDPIContext.Call(dpiPerMonitorV2); old != 0 {
			defer captureSetThreadDPIContext.Call(old)
		}
	}

	// The UI thread has already hidden the overlay. Let DWM finish composing
	// queued changes before sampling, without blocking that thread.
	if hr, _, _ := captureDWMFlush.Call(); int32(hr) < 0 {
		return nil, problem("wait for game capture composition: HRESULT 0x%08x", uint32(hr))
	}

	var client windows.Rect
	if r, _, err := captureClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&client))); r == 0 {
		return nil, problem("get the game client rectangle: %w", err)
	}
	if client.Right <= 0 || client.Bottom <= 0 {
		return nil, problem("the game has no visible client area")
	}
	width, height := int(client.Right), int(client.Bottom)
	if uint64(width)*uint64(height)*4 > math.MaxInt {
		return nil, problem("the game client image is too large to capture")
	}

	const (
		dcxCache        = 0x00000002 // use a fresh DC even if the game uses an owned DC
		dcxClipSiblings = 0x00000010
		simpleRegion    = 2
	)
	clientDC, _, _ := captureGetDCEx.Call(uintptr(hwnd), 0, dcxCache|dcxClipSiblings)
	if clientDC == 0 {
		return nil, problem("check the visible game client area")
	}
	// Cleanup results are not actionable; release on every path, in reverse order.
	defer captureReleaseDC.Call(uintptr(hwnd), clientDC)
	var clip windows.Rect
	if r, _, _ := captureGetClipBox.Call(clientDC, uintptr(unsafe.Pointer(&clip))); r != simpleRegion || clip != client {
		return nil, problem("keep the entire game client visible and uncovered before capturing")
	}
	var origin struct{ x, y int32 }
	if r, _, err := captureClientToScreen.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&origin))); r == 0 {
		return nil, problem("locate game client on screen: %w", err)
	}
	src, _, _ := captureGetDC.Call(0)
	if src == 0 {
		return nil, problem("open the screen device context")
	}
	defer captureReleaseDC.Call(0, src)
	dst, _, _ := captureCreateCompatibleDC.Call(src)
	if dst == 0 {
		return nil, problem("create a device context for the game capture")
	}
	defer captureDeleteDC.Call(dst)

	// BI_RGB's 32-bit layout is BGRX; a negative height makes row zero the top.
	const dibRGBColors = 0
	info := captureBitmapInfo{
		header: captureBitmapInfoHeader{
			size:     uint32(unsafe.Sizeof(captureBitmapInfoHeader{})),
			width:    client.Right,
			height:   -client.Bottom,
			planes:   1,
			bitCount: 32,
		},
	}
	var bits *byte
	bitmap, _, err := captureCreateDIBSection.Call(dst, uintptr(unsafe.Pointer(&info)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return nil, problem("allocate the game capture bitmap: %w", err)
	}
	defer captureDeleteObject.Call(bitmap)
	old, _, _ := captureSelectObject.Call(dst, bitmap)
	if old == 0 {
		return nil, problem("select the game capture bitmap")
	}
	defer captureSelectObject.Call(dst, old)

	if windows.GetForegroundWindow() != hwnd {
		return nil, problem("Petit Planet lost focus before capture")
	}
	const srcCopy = 0x00CC0020
	if r, _, err := captureBitBlt.Call(dst, 0, 0, uintptr(width), uintptr(height), src, uintptr(origin.x), uintptr(origin.y), srcCopy); r == 0 {
		return nil, problem("copy the game client pixels: %w", err)
	}
	if r, _, _ := captureGDIFlush.Call(); r == 0 {
		return nil, problem("flush the game pixel copy")
	}
	if windows.GetForegroundWindow() != hwnd {
		return nil, problem("Petit Planet lost focus during capture")
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	pixels := unsafe.Slice(bits, len(img.Pix))
	var rgb byte
	for i := 0; i < len(pixels); i += 4 {
		b, g, r := pixels[i], pixels[i+1], pixels[i+2]
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = r, g, b, 255
		rgb |= r | g | b
	}
	if rgb == 0 {
		return nil, problem("game capture is black; try windowed or borderless mode, or import a screenshot")
	}
	return img, nil
}

// captureBitmapInfo mirrors BITMAPINFO with its unused first color-table entry.
type captureBitmapInfo struct {
	header captureBitmapInfoHeader
	color  uint32
}

type captureBitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}
