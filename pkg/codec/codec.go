package codec

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/kercylan98/vivid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

var (
	ErrNotProtoMessage = errors.New("vivid-proto: message does not implement proto.Message")
	ErrNilMessage      = errors.New("vivid-proto: message is nil")
	ErrEmptyTypeName   = errors.New("vivid-proto: protobuf message has no full name")
)

// Codec 使用 protobuf 编码业务消息体，并在消息体中携带 Proto 完整类型名；Vivid 负责外层注册路由。
// 类型名与消息载荷在 Codec 内按 Vivid Writer 的长度前缀格式依次写入。
type Codec struct {
	registry *protoregistry.Types
}

var _ vivid.Codec = (*Codec)(nil)

// New 创建使用 protobuf 全局类型注册表的 Codec。
func New() *Codec { return &Codec{registry: protoregistry.GlobalTypes} }

// NewWithRegistry 创建使用独立类型注册表的 Codec。
// 生成代码需在应用启动时注册到该 registry，且通信两端需使用相同的类型名。
func NewWithRegistry(registry *protoregistry.Types) *Codec {
	if registry == nil {
		panic("vivid-proto: registry must not be nil")
	}
	return &Codec{registry: registry}
}

// Encode 将 Proto 消息的完整类型名与二进制载荷写入 Vivid 消息体。
func (c *Codec) Encode(writer *vivid.Writer, message any) error {
	if writer == nil {
		return errors.New("vivid-proto: writer must not be nil")
	}
	if message == nil {
		return ErrNilMessage
	}
	value := reflect.ValueOf(message)
	if value.Kind() == reflect.Ptr && value.IsNil() {
		return ErrNilMessage
	}

	protoMessage, ok := message.(proto.Message)
	if !ok {
		return ErrNotProtoMessage
	}
	fullName := protoMessage.ProtoReflect().Descriptor().FullName()
	if fullName == "" {
		return ErrEmptyTypeName
	}

	payload, err := proto.Marshal(protoMessage)
	if err != nil {
		return fmt.Errorf("vivid-proto: marshal %s: %w", fullName, err)
	}
	writer.WriteString(string(fullName)).WriteBytes(payload)
	return writer.Err()
}

// Decode 从 Vivid 消息体读取类型名和 Proto 载荷，并通过 Codec 的注册表构造消息。
func (c *Codec) Decode(reader *vivid.Reader) (any, error) {
	if reader == nil {
		return nil, errors.New("vivid-proto: reader must not be nil")
	}

	var name string
	if err := reader.ReadString(&name); err != nil {
		return nil, fmt.Errorf("vivid-proto: read message type: %w", err)
	}
	if name == "" {
		return nil, ErrEmptyTypeName
	}

	var payload []byte
	if err := reader.ReadBytes(&payload); err != nil {
		return nil, fmt.Errorf("vivid-proto: read %s payload: %w", name, err)
	}

	messageType, err := c.registry.FindMessageByName(protoreflect.FullName(name))
	if err != nil {
		return nil, fmt.Errorf("vivid-proto: resolve message type %q: %w", name, err)
	}
	message := messageType.New().Interface()
	// protobuf 内部嵌套分配不由 Reader 完整计量，单独限制递归解析深度。
	if err := (proto.UnmarshalOptions{Resolver: c.registry, RecursionLimit: 64}).Unmarshal(payload, message); err != nil {
		return nil, fmt.Errorf("vivid-proto: unmarshal %s: %w", name, err)
	}
	return message, nil
}
