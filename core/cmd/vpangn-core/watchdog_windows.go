//go:build windows

package main

import (
	"context"
	"log"
	"os"
	"syscall"
	"time"
	"unsafe"

	"github.com/vpangn/vpangn/core/api"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// startParentProcessWatchdog monitors the launching UI process (VPangN.App.exe).
// If the UI exits or crashes unexpectedly while DisconnectOnExit is enabled, vpangn-core
// immediately shuts down sing-box (releasing WinTUN & cache.db) and clears Windows HKCU
// System Proxy so the user is NEVER left with a stuck VPN or broken internet!
func startParentProcessWatchdog(parentPID int, srv *api.Server) {
	if parentPID <= 0 || srv == nil {
		return
	}
	go func() {
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(parentPID))
		if err != nil {
			return
		}
		defer windows.CloseHandle(h)

		_, _ = windows.WaitForSingleObject(h, windows.INFINITE)

		if !srv.ShouldDisconnectOnExit() {
			log.Printf("parent PID %d exited; disconnect_on_exit=false so vpangn-core remains active in background", parentPID)
			return
		}

		log.Printf("parent PID %d exited/crashed; disconnect_on_exit=true -> shutting down core and restoring Windows proxy", parentPID)
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		clearWindowsSystemProxyEmergency()
		os.Exit(0)
	}()
}

// clearWindowsSystemProxyEmergency resets HKCU ProxyEnable=0 and notifies WinINet immediately.
func clearWindowsSystemProxyEmergency() {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.SET_VALUE,
	)
	if err != nil {
		return
	}
	_ = k.SetDWordValue("ProxyEnable", 0)
	_ = k.Close()

	const (
		internetOptionSettingsChanged      = 39
		internetOptionRefresh              = 37
		internetOptionProxySettingsChanged = 95
	)
	wininet := syscall.NewLazyDLL("wininet.dll")
	proc := wininet.NewProc("InternetSetOptionW")
	if proc.Find() == nil {
		_, _, _ = proc.Call(0, internetOptionSettingsChanged, uintptr(unsafe.Pointer(nil)), 0)
		_, _, _ = proc.Call(0, internetOptionProxySettingsChanged, uintptr(unsafe.Pointer(nil)), 0)
		_, _, _ = proc.Call(0, internetOptionRefresh, uintptr(unsafe.Pointer(nil)), 0)
	}
}
