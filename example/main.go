package main

import (
	"fmt"

	"github.com/kercylan98/vivid"
	"github.com/kercylan98/vivid-proto/example/internal/protobufs"
	"github.com/kercylan98/vivid-proto/pkg/codec"
	"github.com/kercylan98/vivid/pkg/bootstrap"
)

func main() {
	remoteCodec := codec.New()
	remoteSystem1 := createAndStartRemoteActorSystem("127.0.0.1:3580", remoteCodec)
	remoteSystem2 := createAndStartRemoteActorSystem("127.0.0.1:3581", remoteCodec)
	defer func() {
		if err := remoteSystem1.Stop(); err != nil {
			panic(err)
		}
		if err := remoteSystem2.Stop(); err != nil {
			panic(err)
		}
	}()

	remoteSystem1ActorRef, err := remoteSystem1.ActorOf(vivid.ActorFN(func(ctx vivid.ActorContext) {
		switch msg := ctx.Message().(type) {
		case *protobufs.Echo:
			ctx.Reply(msg)
		}
	}))

	if err != nil {
		panic(err)
	}

	// 使用克隆解除本地的缓存
	result, err := remoteSystem2.Ask(remoteSystem1ActorRef.Clone(), &protobufs.Echo{Message: "hello"}).Result()
	if err != nil {
		panic(err)
	}
	fmt.Println(result.(*protobufs.Echo).Message)
}

func createAndStartRemoteActorSystem(bindAddress string, codec *codec.Codec) vivid.ActorSystem {
	system := bootstrap.NewActorSystem(
		vivid.WithActorSystemRemoting(bindAddress),
		vivid.WithActorSystemCodec(codec))
	if err := system.Start(); err != nil {
		panic(err)
	}
	return system
}
