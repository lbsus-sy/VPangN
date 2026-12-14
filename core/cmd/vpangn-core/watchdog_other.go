//go:build !windows

package main

import "github.com/vpangn/vpangn/core/api"

func startParentProcessWatchdog(parentPID int, srv *api.Server) {
	_ = parentPID
	_ = srv
}
