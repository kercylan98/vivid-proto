package codec

import (
	"errors"
	"testing"

	"github.com/kercylan98/vivid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestCodec_RoundTrip(t *testing.T) {
	codec := New()
	want := &wrapperspb.StringValue{Value: "hello, 世界"}
	writer := vivid.NewWriter()
	if err := codec.Encode(writer, want); err != nil {
		t.Fatal(err)
	}
	got, err := codec.Decode(vivid.NewReader(writer.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, got.(*wrapperspb.StringValue)) {
		t.Fatalf("round trip mismatch: got %v, want %v", got, want)
	}
}

func TestCodec_RejectsNonProtoAndNil(t *testing.T) {
	codec := New()
	for _, tc := range []struct {
		name string
		msg  any
		want error
	}{
		{name: "ordinary value", msg: struct{}{}, want: ErrNotProtoMessage},
		{name: "nil interface", msg: nil, want: ErrNilMessage},
		{name: "typed nil", msg: (*wrapperspb.StringValue)(nil), want: ErrNilMessage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := codec.Encode(vivid.NewWriter(), tc.msg); !errors.Is(err, tc.want) {
				t.Fatalf("Encode error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCodec_DecodeMalformedOrUnknown(t *testing.T) {
	unknown := vivid.NewWriter().WriteString("missing.Type").WriteBytes(nil).Bytes()
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{name: "truncated type", data: []byte{0, 0}},
		{name: "empty type", data: []byte{0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "unknown type", data: unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New().Decode(vivid.NewReader(tc.data)); err == nil {
				t.Fatal("Decode succeeded for malformed input")
			}
		})
	}
}

func TestCodec_UsesProvidedRegistry(t *testing.T) {
	registry := new(protoregistry.Types)
	if err := registry.RegisterMessage((&wrapperspb.StringValue{}).ProtoReflect().Type()); err != nil {
		t.Fatal(err)
	}
	codec := NewWithRegistry(registry)
	want := &wrapperspb.StringValue{Value: "isolated"}
	writer := vivid.NewWriter()
	if err := codec.Encode(writer, want); err != nil {
		t.Fatal(err)
	}
	got, err := codec.Decode(vivid.NewReader(writer.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, got.(*wrapperspb.StringValue)) {
		t.Fatalf("round trip mismatch: got %v, want %v", got, want)
	}
}
