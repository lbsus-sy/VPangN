//go:build windows

package service

import (
	"context"
	"log"
	"time"

	"golang.org/x/sys/windows/svc"
)

const (
	// ServiceName is the registered Windows SCM service identifier.
	ServiceName = "VPangNCoreService"
	// DisplayName is shown in Windows Services (services.msc).
	DisplayName = "VPangN（唯鵬鵬）Core & WinTUN Service"
)

// Callbacks connects the Windows Service Control Manager lifecycle to vpangn-core.
type Callbacks struct {
	OnStart       func(ctx context.Context) error
	OnStop        func(ctx context.Context) error
	OnPowerResume func()
}

// IsWindowsService reports whether the current process is executing under Windows SCM.
func IsWindowsService() (bool, error) {
	return svc.IsWindowsService()
}

// RunWindowsService blocks until Windows SCM sends Stop or Shutdown.
func RunWindowsService(cb Callbacks) error {
	return svc.Run(ServiceName, &windowsServiceHandler{cb: cb})
}

type windowsServiceHandler struct {
	cb Callbacks
}

const (
	pbtApmResumeSuspend   = 0x0007
	pbtApmResumeAutomatic = 0x0012
)

func (h *windowsServiceHandler) Execute(args []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPowerEvent
	s <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if h.cb.OnStart != nil {
		if err := h.cb.OnStart(ctx); err != nil {
			log.Printf("[%s] start failed: %v", ServiceName, err)
			return false, 1
		}
	}

	s <- svc.Status{State: svc.Running, Accepts: accepted}

	for req := range r {
		switch req.Cmd {
		case svc.Interrogate:
			s <- req.CurrentStatus
		case svc.PowerEvent:
			if req.EventType == pbtApmResumeSuspend || req.EventType == pbtApmResumeAutomatic {
				log.Printf("[%s] power resume event (%d) detected; triggering network recovery", ServiceName, req.EventType)
				if h.cb.OnPowerResume != nil {
					go h.cb.OnPowerResume()
				}
			}
		case svc.Stop, svc.Shutdown:
			s <- svc.Status{State: svc.StopPending}
			cancel()
			if h.cb.OnStop != nil {
				stopCtx, stopCancel := context.WithTimeout(context.Background(), 8*time.Second)
				_ = h.cb.OnStop(stopCtx)
				stopCancel()
			}
			return false, 0
		}
	}

	return false, 0
}
