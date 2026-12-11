//go:build windows

package desktop

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

// TrayConfig defines actions exposed in the native Windows system tray.
type TrayConfig struct {
	AppURL      string
	DataDir     string
	BridgeState func() string
	OnOpen      func()
	OnQuit      func()
}

var (
	shell32         = syscall.NewLazyDLL("shell32.dll")
	user32          = syscall.NewLazyDLL("user32.dll")
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procShellNotify = shell32.NewProc("Shell_NotifyIconW")
	procCreateWin   = user32.NewProc("CreateWindowExW")
	procDefWinProc  = user32.NewProc("DefWindowProcW")
	procRegisterCls = user32.NewProc("RegisterClassExW")
	procGetMessage  = user32.NewProc("GetMessageW")
	procTranslate   = user32.NewProc("TranslateMessage")
	procDispatch    = user32.NewProc("DispatchMessageW")
	procPostQuit    = user32.NewProc("PostQuitMessage")
	procLoadIcon    = user32.NewProc("LoadIconW")
	procCreateMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenu  = user32.NewProc("AppendMenuW")
	procTrackMenu   = user32.NewProc("TrackPopupMenu")
	procDestroyMenu = user32.NewProc("DestroyMenu")
	procGetCursor   = user32.NewProc("GetCursorPos")
	procSetForegnd  = user32.NewProc("SetForegroundWindow")
	procGetModule   = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmUser           = 0x0400
	wmTrayCallback   = wmUser + 1
	wmCommand        = 0x0111
	wmDestroy        = 0x0002
	wmRButtonUp      = 0x0205
	wmLButtonDblClk  = 0x0203
	nimAdd           = 0x00000000
	nimDelete        = 0x00000002
	nifMessage       = 0x00000001
	nifIcon          = 0x00000002
	nifTip           = 0x00000004
	idiApplication   = 32512
	mfString         = 0x00000000
	mfSeparator      = 0x00000800
	tpmReturnCmd     = 0x0100
	cmdOpenBrowser   = 1001
	cmdOpenDataDir   = 1002
	cmdToggleAutost  = 1003
	cmdQuit          = 1004
)

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type point struct{ X, Y int32 }
type msg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

func toggleWindowsAutostart() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	// Toggle HKCU Run key via reg.exe (zero CGO, standard Windows utility)
	check := exec.Command("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "MiaASD")
	if check.Run() == nil {
		_ = exec.Command("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "MiaASD", "/f").Run()
	} else {
		_ = exec.Command("reg", "add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "MiaASD", "/t", "REG_SZ", "/d", `"`+exe+`"`, "/f").Run()
	}
}

// RunTray runs a native Win32 system tray icon with zero CGO dependencies.
func RunTray(ctx context.Context, cfg TrayConfig) {
	className, _ := syscall.UTF16PtrFromString("MiaASDTrayClass")
	hInst, _, _ := procGetModule.Call(0)
	hIcon, _, _ := procLoadIcon.Call(0, idiApplication)

	wndProc := syscall.NewCallback(func(hwnd uintptr, umsg uint32, wparam, lparam uintptr) uintptr {
		switch umsg {
		case wmTrayCallback:
			switch lparam {
			case wmLButtonDblClk:
				if cfg.OnOpen != nil {
					cfg.OnOpen()
				}
			case wmRButtonUp:
				hMenu, _, _ := procCreateMenu.Call()
				addItem := func(id uintptr, label string) {
					p, _ := syscall.UTF16PtrFromString(label)
					procAppendMenu.Call(hMenu, mfString, id, uintptr(unsafe.Pointer(p)))
				}
				addItem(cmdOpenBrowser, "Apri MiaASD nel browser")
				if cfg.BridgeState != nil {
					addItem(0, "Bridge: "+cfg.BridgeState())
				}
				addItem(cmdOpenDataDir, "Apri cartella dati")
				addItem(cmdToggleAutost, "Avvia / Disattiva all'accesso Windows")
				procAppendMenu.Call(hMenu, mfSeparator, 0, 0)
				addItem(cmdQuit, "Esci")

				var pt point
				procGetCursor.Call(uintptr(unsafe.Pointer(&pt)))
				procSetForegnd.Call(hwnd)
				cmd, _, _ := procTrackMenu.Call(hMenu, tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
				procDestroyMenu.Call(hMenu)

				switch cmd {
				case cmdOpenBrowser:
					if cfg.OnOpen != nil {
						cfg.OnOpen()
					}
				case cmdOpenDataDir:
					_ = exec.Command("explorer", cfg.DataDir).Start()
				case cmdToggleAutost:
					toggleWindowsAutostart()
				case cmdQuit:
					if cfg.OnQuit != nil {
						cfg.OnQuit()
					}
					procPostQuit.Call(0)
				}
			}
			return 0
		case wmDestroy:
			procPostQuit.Call(0)
			return 0
		}
		ret, _, _ := procDefWinProc.Call(hwnd, uintptr(umsg), wparam, lparam)
		return ret
	})

	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   wndProc,
		HInstance:     hInst,
		HIcon:         hIcon,
		LpszClassName: className,
	}
	procRegisterCls.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWin.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(className)),
		0, 0, 0, 0, 0, 0, 0, hInst, 0)

	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayCallback
	nid.HIcon = hIcon
	tip, _ := syscall.UTF16FromString("MiaASD — Gestionale ASD")
	copy(nid.SzTip[:], tip)
	procShellNotify.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	defer procShellNotify.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))

	go func() {
		<-ctx.Done()
		procPostQuit.Call(0)
	}()

	var m msg
	for {
		ret, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslate.Call(uintptr(unsafe.Pointer(&m)))
		procDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
