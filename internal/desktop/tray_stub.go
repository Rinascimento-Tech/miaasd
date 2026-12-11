//go:build !windows

package desktop

import "context"

// TrayConfig defines actions exposed in the native OS system tray (active on Windows).
type TrayConfig struct {
	AppURL      string
	DataDir     string
	BridgeState func() string
	OnOpen      func()
	OnQuit      func()
}

// RunTray is a no-op on non-Windows platforms where MiaASD runs as a standard terminal/systemd service.
func RunTray(ctx context.Context, _ TrayConfig) {
	<-ctx.Done()
}
