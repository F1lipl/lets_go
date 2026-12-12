package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"countserver/rpc/internal/config"
	"countserver/rpc/internal/consumer"
	"countserver/rpc/internal/server"
	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/count.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	c.ApplyEnvironment()
	svcCtx := svc.NewServiceContext(c)
	runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	proc.AddWrapUpListener(stop)

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterCountServiceServer(grpcServer, server.NewCountServiceServer(svcCtx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
		// go-zero's shutdown listeners are inactive on Windows.
		if runtime.GOOS == "windows" {
			context.AfterFunc(runCtx, grpcServer.GracefulStop)
		}
	})
	defer s.Stop()

	countConsumer := consumer.NewKafkaConsumer(svcCtx)
	logx.Must(countConsumer.Start(runCtx))
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := countConsumer.Stop(shutdownCtx); err != nil {
			logx.Errorf("stop Kafka consumer: %v", err)
		}
	}()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
