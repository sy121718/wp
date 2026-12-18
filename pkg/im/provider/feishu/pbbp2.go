package feishu

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	frameMethodControl = 0
	frameMethodData    = 1
)

// pbbp2Header 对应飞书长连接协议中的 Header 键值对。
type pbbp2Header struct {
	Key   string
	Value string
}

// pbbp2Frame 对应飞书开放平台 PBBP2 Protobuf Frame 线协议。
type pbbp2Frame struct {
	SeqID           uint64
	LogID           uint64
	Service         int32
	Method          int32
	Headers         []pbbp2Header
	PayloadEncoding string
	PayloadType     string
	Payload         []byte
	LogIDNew        string
}

func (f *pbbp2Frame) headerValue(key string) string {
	for _, h := range f.Headers {
		if h.Key == key {
			return h.Value
		}
	}
	return ""
}

func (f *pbbp2Frame) marshal() []byte {
	var buf []byte
	buf = appendVarintField(buf, 1, f.SeqID)
	buf = appendVarintField(buf, 2, f.LogID)
	buf = appendVarintField(buf, 3, uint64(uint32(f.Service)))
	buf = appendVarintField(buf, 4, uint64(uint32(f.Method)))
	for _, h := range f.Headers {
		var hb []byte
		hb = appendBytesField(hb, 1, []byte(h.Key))
		hb = appendBytesField(hb, 2, []byte(h.Value))
		buf = appendBytesField(buf, 5, hb)
	}
	if f.PayloadEncoding != "" {
		buf = appendBytesField(buf, 6, []byte(f.PayloadEncoding))
	}
	if f.PayloadType != "" {
		buf = appendBytesField(buf, 7, []byte(f.PayloadType))
	}
	if len(f.Payload) > 0 {
		buf = appendBytesField(buf, 8, f.Payload)
	}
	if f.LogIDNew != "" {
		buf = appendBytesField(buf, 9, []byte(f.LogIDNew))
	}
	return buf
}

func unmarshalPBBP2Frame(data []byte) (pbbp2Frame, error) {
	var f pbbp2Frame
	for len(data) > 0 {
		tag, n := binary.Uvarint(data)
		if n <= 0 {
			return f, errors.New("pbbp2: invalid field tag")
		}
		data = data[n:]
		fieldNum := tag >> 3
		wireType := tag & 0x7

		switch wireType {
		case 0: // varint
			v, vn := binary.Uvarint(data)
			if vn <= 0 {
				return f, errors.New("pbbp2: invalid varint")
			}
			data = data[vn:]
			switch fieldNum {
			case 1:
				f.SeqID = v
			case 2:
				f.LogID = v
			case 3:
				f.Service = int32(v)
			case 4:
				f.Method = int32(v)
			}
		case 2: // length-delimited
			l, ln := binary.Uvarint(data)
			if ln <= 0 || int(l) > len(data[ln:]) {
				return f, fmt.Errorf("pbbp2: invalid length for field %d", fieldNum)
			}
			val := data[ln : ln+int(l)]
			data = data[ln+int(l):]
			switch fieldNum {
			case 5:
				h, err := unmarshalHeader(val)
				if err != nil {
					return f, err
				}
				f.Headers = append(f.Headers, h)
			case 6:
				f.PayloadEncoding = string(val)
			case 7:
				f.PayloadType = string(val)
			case 8:
				f.Payload = append([]byte(nil), val...)
			case 9:
				f.LogIDNew = string(val)
			}
		default:
			skipped, err := skipWireValue(data, wireType)
			if err != nil {
				return f, err
			}
			data = skipped
		}
	}
	return f, nil
}

func unmarshalHeader(data []byte) (pbbp2Header, error) {
	var h pbbp2Header
	for len(data) > 0 {
		tag, n := binary.Uvarint(data)
		if n <= 0 {
			return h, errors.New("pbbp2: invalid header tag")
		}
		data = data[n:]
		fieldNum := tag >> 3
		wireType := tag & 0x7
		if wireType != 2 {
			skipped, err := skipWireValue(data, wireType)
			if err != nil {
				return h, err
			}
			data = skipped
			continue
		}
		l, ln := binary.Uvarint(data)
		if ln <= 0 || int(l) > len(data[ln:]) {
			return h, errors.New("pbbp2: invalid header value length")
		}
		val := string(data[ln : ln+int(l)])
		data = data[ln+int(l):]
		switch fieldNum {
		case 1:
			h.Key = val
		case 2:
			h.Value = val
		}
	}
	return h, nil
}

func appendVarintField(dst []byte, fieldNum uint64, v uint64) []byte {
	dst = binary.AppendUvarint(dst, fieldNum<<3)
	return binary.AppendUvarint(dst, v)
}

func appendBytesField(dst []byte, fieldNum uint64, b []byte) []byte {
	dst = binary.AppendUvarint(dst, (fieldNum<<3)|2)
	dst = binary.AppendUvarint(dst, uint64(len(b)))
	return append(dst, b...)
}

func skipWireValue(data []byte, wireType uint64) ([]byte, error) {
	switch wireType {
	case 0:
		_, n := binary.Uvarint(data)
		if n <= 0 {
			return nil, errors.New("pbbp2: bad varint skip")
		}
		return data[n:], nil
	case 1:
		if len(data) < 8 {
			return nil, errors.New("pbbp2: bad fixed64 skip")
		}
		return data[8:], nil
	case 5:
		if len(data) < 4 {
			return nil, errors.New("pbbp2: bad fixed32 skip")
		}
		return data[4:], nil
	default:
		return nil, fmt.Errorf("pbbp2: unsupported wire type %d", wireType)
	}
}
