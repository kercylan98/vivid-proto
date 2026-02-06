package codec

import (
	"fmt"
	"sync"

	"github.com/kercylan98/vivid"
	"github.com/kercylan98/vivid-proto/pkg/internal/protobufs"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

var (
	wrapperPool = sync.Pool{
		New: func() interface{} {
			return &protobufs.CodecMessageWrapper{}
		},
	}
)

func New() *Codec {
	return &Codec{}
}

type Codec struct{}

func (c *Codec) Decode(message []byte) (vivid.Message, error) {
	wrapper := wrapperPool.Get().(*protobufs.CodecMessageWrapper)
	defer wrapperPool.Put(wrapper)

	err := proto.Unmarshal(message, wrapper)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal wrapper: %w", err)
	}

	messageType, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName(wrapper.MessageType))
	if err != nil {
		return nil, fmt.Errorf("failed to find message type %s: %w", wrapper.MessageType, err)
	}

	protoMessage := messageType.New().Interface()
	err = proto.Unmarshal(wrapper.MessageData, protoMessage)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal message: %w", err)
	}

	return protoMessage, nil
}

func (c *Codec) Encode(message vivid.Message) ([]byte, error) {
	protoMessage, ok := message.(proto.Message)
	if !ok {
		return nil, fmt.Errorf("message is not a proto.Message")
	}

	messageType := proto.MessageName(protoMessage)
	if messageType == "" {
		return nil, fmt.Errorf("message type is empty")
	}

	messageData, err := proto.Marshal(protoMessage)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal message: %w", err)
	}

	wrapper := wrapperPool.Get().(*protobufs.CodecMessageWrapper)
	defer wrapperPool.Put(wrapper)

	wrapper.MessageType = string(messageType)
	wrapper.MessageData = messageData

	messageData, err = proto.Marshal(wrapper)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal wrapper: %w", err)
	}

	return messageData, nil
}
