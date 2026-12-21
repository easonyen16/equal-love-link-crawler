package message

import (
	"errors"
	"fmt"
)

// 官方 API（Connect，content-type application/proto）沒有公開 .proto，
// 欄位編號是從 App 的流量（HAR 2026-12）對出來的。這裡只實作用得到的兩種
// wire type：varint 與 length-delimited，不引入 protobuf 套件。

const (
	wireVarint = 0
	wireI64    = 1
	wireBytes  = 2
	wireI32    = 5
)

// pbWriter 依序寫出欄位；零值欄位由呼叫端決定要不要寫。
type pbWriter struct{ buf []byte }

func (w *pbWriter) varint(v uint64) {
	for v >= 0x80 {
		w.buf = append(w.buf, byte(v)|0x80)
		v >>= 7
	}
	w.buf = append(w.buf, byte(v))
}

func (w *pbWriter) tag(field, wire int) { w.varint(uint64(field)<<3 | uint64(wire)) }

func (w *pbWriter) Uint(field int, v uint64) {
	w.tag(field, wireVarint)
	w.varint(v)
}

func (w *pbWriter) Bytes(field int, b []byte) {
	w.tag(field, wireBytes)
	w.varint(uint64(len(b)))
	w.buf = append(w.buf, b...)
}

func (w *pbWriter) String(field int, s string) { w.Bytes(field, []byte(s)) }

func (w *pbWriter) Message(field int, m *pbWriter) { w.Bytes(field, m.buf) }

// pbField 是解出來的一個欄位：varint 放 Num，length-delimited 放 Raw。
type pbField struct {
	Num uint64
	Raw []byte
}

// pbMessage 把同一個欄位編號的值依出現順序收在一起（repeated 欄位會有多個）。
type pbMessage map[int][]pbField

var errTruncated = errors.New("protobuf: 資料不完整")

func readVarint(b []byte, i int) (uint64, int, error) {
	var v uint64
	for shift := uint(0); shift < 64; shift += 7 {
		if i >= len(b) {
			return 0, 0, errTruncated
		}
		c := b[i]
		i++
		v |= uint64(c&0x7f) << shift
		if c < 0x80 {
			return v, i, nil
		}
	}
	return 0, 0, errors.New("protobuf: varint 過長")
}

func parseMessage(b []byte) (pbMessage, error) {
	m := pbMessage{}
	for i := 0; i < len(b); {
		key, next, err := readVarint(b, i)
		if err != nil {
			return nil, err
		}
		i = next
		field, wire := int(key>>3), int(key&7)
		switch wire {
		case wireVarint:
			v, next, err := readVarint(b, i)
			if err != nil {
				return nil, err
			}
			i = next
			m[field] = append(m[field], pbField{Num: v})
		case wireBytes:
			n, next, err := readVarint(b, i)
			if err != nil {
				return nil, err
			}
			if n > uint64(len(b)-next) {
				return nil, errTruncated
			}
			end := next + int(n)
			m[field] = append(m[field], pbField{Raw: b[next:end]})
			i = end
		case wireI64:
			if i+8 > len(b) {
				return nil, errTruncated
			}
			i += 8
		case wireI32:
			if i+4 > len(b) {
				return nil, errTruncated
			}
			i += 4
		default:
			return nil, fmt.Errorf("protobuf: 不支援的 wire type %d", wire)
		}
	}
	return m, nil
}

func (m pbMessage) Str(field int) string {
	if v := m[field]; len(v) > 0 {
		return string(v[0].Raw)
	}
	return ""
}

func (m pbMessage) Uint(field int) uint64 {
	if v := m[field]; len(v) > 0 {
		return v[0].Num
	}
	return 0
}

// Msg 解出第一個同編號的子訊息；沒有這個欄位時回空的 pbMessage。
func (m pbMessage) Msg(field int) (pbMessage, error) {
	if v := m[field]; len(v) > 0 {
		return parseMessage(v[0].Raw)
	}
	return pbMessage{}, nil
}

// Msgs 解出 repeated 子訊息。
func (m pbMessage) Msgs(field int) ([]pbMessage, error) {
	out := make([]pbMessage, 0, len(m[field]))
	for _, v := range m[field] {
		sub, err := parseMessage(v.Raw)
		if err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, nil
}

// Timestamp 讀 google.protobuf.Timestamp 的秒數（欄位 1）。
func (m pbMessage) Timestamp(field int) (int64, error) {
	ts, err := m.Msg(field)
	if err != nil {
		return 0, err
	}
	return int64(ts.Uint(1)), nil
}
