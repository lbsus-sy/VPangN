//go:build !windows

package service

import (
	"context"
	"errors"
)

const (
	ServiceName = "VPangNCoreService"
	DisplayName = "VPangN（唯鵬鵬）Core & WinTUN Service"
)

type Callbacks struct {
	OnStart       func(ctx context.Context) error
	OnStop        func(ctx context.Context) error
	OnPowerResume func()
}

func IsWindowsService() (bool, error) {
	return false, nil
}

func RunWindowsService(cb Callbacks) error {
	return errors.New("Windows SCM service mode is only supported on Windows")
}
