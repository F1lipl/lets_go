package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"interestserver/relay/internal/config"
	"interestserver/relay/internal/outbox"
	"interestserver/relay/internal/svc"

	"github.com/cenkalti/backoff/v5"
)

func main() {
	path := flag.String("f", "relay/etc/relay.yaml", "relay configuration")
	flag.Parse()
	cfg, err := config.Load(*path)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	supervise(ctx, "relay", func() error { return run(ctx, cfg) })
}

func supervise(ctx context.Context, name string, run func() error) {
	delay := backoff.NewExponentialBackOff()
	delay.MaxInterval = 15 * time.Second
	for ctx.Err() == nil {
		start := time.Now()
		err := run()
		if ctx.Err() != nil {
			if err != nil {
				log.Printf("%s stopped: %v", name, err)
			}
			return
		}
		if time.Since(start) > time.Minute {
			delay.Reset()
		}
		wait := delay.NextBackOff()
		log.Printf("%s exited (%v), restarting in %s", name, err, wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func run(ctx context.Context, cfg config.Config) (err error) {
	sc, err := svc.NewServiceContext(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, sc.Close()) }()
	h := outbox.NewOutboxHandler(sc)
	watchCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		supervise(watchCtx, "canal", func() error { return watch(watchCtx, cfg.Canal, h) })
	}()
	err = h.Run(ctx)
	cancel()
	<-done
	return err
}

// Canal 只负责降低延迟。断开后定时扫描继续，重新连接从当时的位点监听。
func watch(ctx context.Context, cfg config.CanalConfig, h *outbox.OutboxHandler) error {
	c, err := svc.NewCanal(cfg)
	if err != nil {
		return err
	}
	pos, err := c.GetMasterPos()
	if err != nil {
		c.Close()
		return err
	}
	c.SetEventHandler(h)
	done := make(chan error, 1)
	go func() { done <- c.RunFrom(pos) }()
	select {
	case <-ctx.Done():
		c.Close()
		return <-done
	case err := <-done:
		c.Close()
		return err
	}
}
