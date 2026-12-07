// Package relay is the browser workbench's network relay (workbench-relay design.md): a Wisp v1
// server that carries the TCP connections of the Linux machine in the learner's tab over one
// WebSocket per tab (a tunnel), an egress policy for the internet, and the auth bridge that answers
// katalog.internal with the learner's workbench token.
package relay

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Wisp v1 packet types (design.md Decision 2). Every packet is one binary WebSocket message:
// type:u8 stream:u32 payload, little-endian.
const (
	typeConnect  byte = 0x01
	typeData     byte = 0x02
	typeContinue byte = 0x03
	typeClose    byte = 0x04
)

// Stream types of a CONNECT.
const (
	streamTCP byte = 0x01
	streamUDP byte = 0x02
)

// Close reasons the relay sends.
const (
	reasonVoluntary   byte = 0x02
	reasonNetwork     byte = 0x03
	reasonInvalid     byte = 0x41
	reasonUnreachable byte = 0x42
	reasonTimeout     byte = 0x43
	reasonRefused     byte = 0x44
	reasonBlocked     byte = 0x48
	reasonThrottled   byte = 0x49
)

const headerLen = 5

// packet is one decoded Wisp packet. Payload aliases the message it was decoded from.
type packet struct {
	Type    byte
	Stream  uint32
	Payload []byte
}

var errShortPacket = errors.New("wisp: packet shorter than its header")

func decodePacket(b []byte) (packet, error) {
	if len(b) < headerLen {
		return packet{}, errShortPacket
	}
	return packet{Type: b[0], Stream: binary.LittleEndian.Uint32(b[1:5]), Payload: b[headerLen:]}, nil
}

func encodePacket(typ byte, stream uint32, payload []byte) []byte {
	b := make([]byte, headerLen+len(payload))
	b[0] = typ
	binary.LittleEndian.PutUint32(b[1:5], stream)
	copy(b[headerLen:], payload)
	return b
}

func encodeContinue(stream, buffer uint32) []byte {
	var p [4]byte
	binary.LittleEndian.PutUint32(p[:], buffer)
	return encodePacket(typeContinue, stream, p[:])
}

func encodeClose(stream uint32, reason byte) []byte {
	return encodePacket(typeClose, stream, []byte{reason})
}

// connectInfo is the payload of a CONNECT: streamType:u8 port:u16 hostname:utf8.
type connectInfo struct {
	Type byte
	Port uint16
	Host string
}

func decodeConnect(payload []byte) (connectInfo, error) {
	if len(payload) < 4 {
		return connectInfo{}, fmt.Errorf("wisp: CONNECT payload of %d bytes", len(payload))
	}
	return connectInfo{Type: payload[0], Port: binary.LittleEndian.Uint16(payload[1:3]), Host: string(payload[3:])}, nil
}

func encodeConnect(stream uint32, c connectInfo) []byte {
	p := make([]byte, 3+len(c.Host))
	p[0] = c.Type
	binary.LittleEndian.PutUint16(p[1:3], c.Port)
	copy(p[3:], c.Host)
	return encodePacket(typeConnect, stream, p)
}
