package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/robfig/cron/v3"

	"hunispace/app/service"
	"hunispace/cache"
)

type Scheduler struct {
	cron     *cron.Cron
	rdb      *redis.Client
	invoices *service.InvoiceService
	loc      *time.Location
	spec     string
	dueDay   int
}

func New(rdb *redis.Client, invoices *service.InvoiceService, loc *time.Location, spec string, dueDay int) *Scheduler {
	return &Scheduler{
		cron:     cron.New(cron.WithLocation(loc)),
		rdb:      rdb,
		invoices: invoices,
		loc:      loc,
		spec:     spec,
		dueDay:   dueDay,
	}
}

func (s *Scheduler) Start() error {
	if _, err := s.cron.AddFunc(s.spec, s.runDaily); err != nil {
		return err
	}
	s.cron.Start()
	log.Printf("scheduler: aktif (%s, zona %s, jatuh tempo tanggal %d)", s.spec, s.loc, s.dueDay)
	return nil
}

func (s *Scheduler) Stop(timeout time.Duration) {
	select {
	case <-s.cron.Stop().Done():
	case <-time.After(timeout):
		log.Println("scheduler: pekerjaan belum selesai saat batas waktu berhenti")
	}
}

func (s *Scheduler) runDaily() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if !cache.TryLock(ctx, s.rdb, "lock:job:billing-daily", 10*time.Minute) {
		log.Println("scheduler: pekerjaan harian dilewati (instance lain sudah mengerjakan)")
		return
	}

	created, err := s.invoices.GenerateMonthly(ctx, time.Now().In(s.loc), s.dueDay)
	if err != nil {
		log.Printf("scheduler: gagal menerbitkan tagihan: %v", err)
	} else {
		log.Printf("scheduler: %d tagihan baru diterbitkan", created)
	}

	updated, err := s.invoices.RunMarkOverdue(ctx)
	if err != nil {
		log.Printf("scheduler: gagal menandai tagihan overdue: %v", err)
	} else {
		log.Printf("scheduler: %d tagihan ditandai overdue", updated)
	}
}