package dnsroute

import (
	"context"
	"time"

	"github.com/hoaxisr/awg-manager/internal/logger"
	"github.com/hoaxisr/awg-manager/internal/storage"
)

const (
	schedulerInitialDelay  = 2 * time.Minute
	schedulerSettingsCheck = 1 * time.Minute // fallback tick when disabled
)

// Scheduler periodically refreshes DNS route subscriptions.
type Scheduler struct {
	svc      Service
	settings *storage.SettingsStore
	log      *logger.Logger
	stop     chan struct{}
	done     chan struct{}
	kick     chan struct{}
}

// NewScheduler creates a new subscription refresh scheduler.
func NewScheduler(svc Service, settings *storage.SettingsStore, log *logger.Logger) *Scheduler {
	return &Scheduler{
		svc:      svc,
		settings: settings,
		log:      log,
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
		kick:     make(chan struct{}, 1),
	}
}

// Start begins the scheduler goroutine.
func (s *Scheduler) Start() {
	go s.run()
}

// Stop signals the scheduler to stop and waits for it to finish.
func (s *Scheduler) Stop() {
	close(s.stop)
	<-s.done
}

// Kick forces the scheduler to re-evaluate settings immediately.
// Non-blocking: if a kick is already pending, the extra one is dropped.
func (s *Scheduler) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

func (s *Scheduler) run() {
	defer close(s.done)

	// Initial delay — let the system settle after boot.
	select {
	case <-time.After(schedulerInitialDelay):
	case <-s.stop:
		return
	}

	for {
		interval := s.getInterval()
		if interval == 0 {
			// Disabled — wait for kick or periodic re-check.
			select {
			case <-time.After(schedulerSettingsCheck):
				continue
			case <-s.kick:
				continue
			case <-s.stop:
				return
			}
		}

		// Do refresh.
		s.doRefresh()

		// Sleep for the configured interval, interruptible by kick or stop.
		select {
		case <-time.After(interval):
		case <-s.kick:
		case <-s.stop:
			return
		}
	}
}

// getInterval returns the configured refresh interval, or 0 if disabled.
func (s *Scheduler) getInterval() time.Duration {
	st, err := s.settings.Get()
	if err != nil {
		return 0
	}
	if !st.DNSRoute.AutoRefreshEnabled {
		return 0
	}
	hours := st.DNSRoute.RefreshIntervalHours
	if hours < 1 {
		return 0
	}
	return time.Duration(hours) * time.Hour
}

func (s *Scheduler) doRefresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := s.svc.RefreshAllSubscriptions(ctx); err != nil {
		s.log.Warn("dns-route auto-refresh failed", map[string]interface{}{"error": err.Error()})
	} else {
		s.log.Info("dns-route auto-refresh completed", nil)
	}
}
