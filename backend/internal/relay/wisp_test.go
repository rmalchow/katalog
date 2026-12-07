package relay

import (
	"bytes"
	"testing"
)

func TestPacketCodec(t *testing.T) {
	// The worked example of design.md Decision 2.
	if got := encodeContinue(0, 128); !bytes.Equal(got, []byte{0x03, 0, 0, 0, 0, 0x80, 0, 0, 0}) {
		t.Fatalf("CONTINUE % x", got)
	}
	c := encodeConnect(7, connectInfo{Type: streamTCP, Port: 443, Host: "api.anthropic.com"})
	if !bytes.Equal(c[:8], []byte{0x01, 0x07, 0, 0, 0, 0x01, 0xbb, 0x01}) || string(c[8:]) != "api.anthropic.com" {
		t.Fatalf("CONNECT % x", c)
	}
	p, err := decodePacket(c)
	if err != nil || p.Type != typeConnect || p.Stream != 7 {
		t.Fatal(p, err)
	}
	ci, err := decodeConnect(p.Payload)
	if err != nil || ci != (connectInfo{Type: streamTCP, Port: 443, Host: "api.anthropic.com"}) {
		t.Fatal(ci, err)
	}
	if got := encodeClose(7, reasonVoluntary); !bytes.Equal(got, []byte{0x04, 0x07, 0, 0, 0, 0x02}) {
		t.Fatalf("CLOSE % x", got)
	}
	d := encodePacket(typeData, 0x01020304, []byte("hi"))
	if p, _ := decodePacket(d); p.Stream != 0x01020304 || string(p.Payload) != "hi" {
		t.Fatal(p)
	}
	if _, err := decodePacket([]byte{1, 2, 3}); err == nil {
		t.Fatal("short packet decoded")
	}
	if _, err := decodeConnect([]byte{1, 0xbb, 1}); err == nil {
		t.Fatal("CONNECT without a host decoded")
	}
}
