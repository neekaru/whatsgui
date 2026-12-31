package workspace

import (
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// protocolCommand is the shell command Windows runs for a whatsGUI link.
func protocolCommand(exe string) string {
	return `"` + strings.ReplaceAll(exe, `"`, "") + `" "%1"`
}

// registerProtocol registers the whatsGUI URL scheme under HKCU so links like
// whatsGUI://send?phone=... reach this app. Failure is non-fatal.
func registerProtocol() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\whatsgui`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.SetStringValue("", "URL:whatsGUI Protocol"); err != nil {
		return err
	}
	if err := key.SetStringValue("URL Protocol", ""); err != nil {
		return err
	}
	cmd, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\whatsgui\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer cmd.Close()
	return cmd.SetStringValue("", protocolCommand(exe))
}
