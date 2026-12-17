package codec_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/kercylan98/vivid"
	"github.com/kercylan98/vivid-proto/pkg/codec"
	"github.com/kercylan98/vivid/pkg/bootstrap"
	"github.com/kercylan98/vivid/pkg/log"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestCodec_RegistryIsolationAndEmptyMessage(t *testing.T) {
	for _, message := range []proto.Message{wrapperspb.String("你好"), new(emptypb.Empty)} {
		writer := vivid.NewWriter()
		if err := codec.New().Encode(writer, message); err != nil {
			t.Fatal(err)
		}
		decoded, err := codec.New().Decode(vivid.NewReader(writer.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(message, decoded.(proto.Message)) {
			t.Fatalf("unexpected decoded value: %v", decoded)
		}
	}
	registry := new(protoregistry.Types)
	c := codec.NewWithRegistry(registry)
	writer := vivid.NewWriter()
	if err := c.Encode(writer, wrapperspb.String("isolated")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decode(vivid.NewReader(writer.Bytes())); err == nil {
		t.Fatal("unregistered type was accepted")
	}
	if err := registry.RegisterMessage(new(wrapperspb.StringValue).ProtoReflect().Type()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decode(vivid.NewReader(writer.Bytes())); err != nil {
		t.Fatal(err)
	}
}

func TestCodec_InvalidInputAndBudget(t *testing.T) {
	c := codec.New()
	var missing *wrapperspb.StringValue
	for _, input := range []any{nil, missing, "not protobuf"} {
		if err := c.Encode(vivid.NewWriter(), input); err == nil {
			t.Fatalf("accepted invalid message %T", input)
		}
	}
	if err := c.Encode(nil, wrapperspb.String("x")); err == nil {
		t.Fatal("accepted nil writer")
	}
	if _, err := c.Decode(nil); err == nil {
		t.Fatal("accepted nil reader")
	}
	writer := vivid.NewWriter()
	if err := c.Encode(writer, wrapperspb.String("payload")); err != nil {
		t.Fatal(err)
	}
	for i := range len(writer.Bytes()) {
		if _, err := c.Decode(vivid.NewReader(writer.Bytes()[:i])); err == nil {
			t.Fatalf("accepted truncated input at %d", i)
		}
	}
	if _, err := c.Decode(vivid.NewReader(writer.Bytes(), vivid.DecodeLimits{MaxAllocationBytes: 1})); !errors.Is(err, vivid.ErrDecodeLimit) {
		t.Fatalf("Reader budget was ignored: %v", err)
	}
	for _, name := range []string{"", "bad type", "missing.Message"} {
		invalid := vivid.NewWriter().WriteString(name).WriteBytes(nil)
		if _, err := c.Decode(vivid.NewReader(invalid.Bytes())); err == nil {
			t.Fatalf("accepted type %q", name)
		}
	}
	invalid := vivid.NewWriter().WriteString("google.protobuf.StringValue").WriteBytes([]byte{0xff})
	if _, err := c.Decode(vivid.NewReader(invalid.Bytes())); err == nil {
		t.Fatal("accepted invalid protobuf payload")
	}
}

func TestCodec_ConcurrentUse(t *testing.T) {
	c := codec.New()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				w := vivid.NewWriter()
				if err := c.Encode(w, wrapperspb.String("shared")); err != nil {
					t.Error(err)
					return
				}
				result, err := c.Decode(vivid.NewReader(w.Bytes()))
				if err != nil {
					t.Error(err)
					return
				}
				if result.(*wrapperspb.StringValue).Value != "shared" {
					t.Error("message was overwritten")
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestCodec_RecursionLimit(t *testing.T) {
	for _, depth := range []int{8, 40} {
		value := structpb.NewStringValue("leaf")
		for range depth {
			value = structpb.NewListValue(&structpb.ListValue{Values: []*structpb.Value{value}})
		}
		writer := vivid.NewWriter()
		if err := codec.New().Encode(writer, value); err != nil {
			t.Fatal(err)
		}
		_, err := codec.New().Decode(vivid.NewReader(writer.Bytes()))
		if (err != nil) != (depth == 40) {
			t.Fatalf("depth %d: unexpected decode result: %v", depth, err)
		}
	}
}

func remoteSystem(t *testing.T, c *codec.Codec) vivid.ActorSystem {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	system := bootstrap.NewActorSystem(
		vivid.WithActorSystemRemoting(address),
		vivid.WithActorSystemCodec(c),
		vivid.WithActorSystemLogger(log.NewSilentLogger()),
	)
	if err := system.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := system.Stop(3 * time.Second); err != nil {
			t.Error(err)
		}
	})
	return system
}

func TestCodec_RemoteAsyncAndDeferredReply(t *testing.T) {
	c := codec.New()
	server, client := remoteSystem(t, c), remoteSystem(t, c)
	target, err := server.ActorOf(vivid.ActorFN(func(ctx vivid.ActorContext) {
		message, ok := ctx.Message().(*wrapperspb.StringValue)
		if !ok {
			return
		}
		reply, err := ctx.Async().DeferReply(time.Second)
		if err != nil {
			ctx.Failed(err)
			return
		}
		value := message.Value
		go func() { _ = reply.Reply(wrapperspb.String(value + " reply")) }()
	}))
	if err != nil {
		t.Fatal(err)
	}
	relay, err := client.ActorOf(vivid.ActorFN(func(ctx vivid.ActorContext) {
		message, ok := ctx.Message().(*wrapperspb.StringValue)
		if !ok {
			return
		}
		_, err := ctx.Async().Request(target, message, func(ctx vivid.ActorContext, result vivid.AsyncResult) {
			if result.Error != nil {
				ctx.Reply(result.Error)
				return
			}
			ctx.Reply(result.Message)
		}, time.Second)
		if err != nil {
			ctx.Failed(err)
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Ask(relay, wrapperspb.String("TCP"), 3*time.Second).Result()
	if err != nil {
		t.Fatal(err)
	}
	if message, ok := result.(*wrapperspb.StringValue); !ok || message.Value != "TCP reply" {
		t.Fatalf("unexpected reply: %v", result)
	}
	// 任务结果也在 Actor 邮箱续接，任务不访问 ActorContext。
	worker, err := client.ActorOf(vivid.ActorFN(func(ctx vivid.ActorContext) {
		if _, ok := ctx.Message().(*emptypb.Empty); !ok {
			return
		}
		_, err := ctx.Async().Task(time.Second, func(context.Context) (vivid.Message, error) {
			return wrapperspb.String("task"), nil
		}, func(ctx vivid.ActorContext, result vivid.AsyncResult) { ctx.Reply(result.Message) })
		if err != nil {
			ctx.Failed(err)
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	result, err = server.Ask(worker, new(emptypb.Empty), 3*time.Second).Result()
	if err != nil {
		t.Fatal(err)
	}
	if message, ok := result.(*wrapperspb.StringValue); !ok || message.Value != "task" {
		t.Fatalf("unexpected task reply: %v", result)
	}
}
