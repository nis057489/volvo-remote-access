package main

import (
	"encoding/binary"
	"math"
)

// The car app sends the unit's blocks of values byte for byte, as their fields have no names. Which is which is found out on the phone's
// page "Values", and written down here: then every report, old ones too, can be read.
type field struct {
	Key   string  `json:"key"`
	Block string  `json:"block"`
	At    int     `json:"at"`
	Type  string  `json:"type"`
	Scale float64 `json:"scale"`
	Plus  float64 `json:"plus"`
}

var blockSize = map[string]int{"live": 40, "more": 14, "settings": 32}
var typeSize = map[string]int{"u8": 1, "i8": 1, "u16": 2, "i16": 2, "u32": 4, "i32": 4, "f32": 4}
var fieldKeys = map[string]bool{"fuel": true, "range": true, "odometer": true, "outside": true, "speed": true, "consumption": true,
	"door_fl": true, "door_fr": true, "door_rl": true, "door_rr": true, "tailgate": true, "tyre_fl": true, "tyre_fr": true, "tyre_rl": true, "tyre_rr": true}

func (f field) valid() bool {
	size, ok := typeSize[f.Type]
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	return ok && fieldKeys[f.Key] && f.At >= 0 && f.At+size <= blockSize[f.Block] && finite(f.Scale) && f.Scale != 0 && finite(f.Plus)
}

// read gives the value of a field, false if the block is not there or holds no number
func (f field) read(b []byte) (float64, bool) {
	if len(b) != blockSize[f.Block] || f.At < 0 || f.At+typeSize[f.Type] > len(b) {
		return 0, false
	}
	b = b[f.At:]
	var v float64
	switch f.Type {
	case "u8":
		v = float64(b[0])
	case "i8":
		v = float64(int8(b[0]))
	case "u16":
		v = float64(binary.LittleEndian.Uint16(b))
	case "i16":
		v = float64(int16(binary.LittleEndian.Uint16(b)))
	case "u32":
		v = float64(binary.LittleEndian.Uint32(b))
	case "i32":
		v = float64(int32(binary.LittleEndian.Uint32(b)))
	case "f32":
		v = float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	default:
		return 0, false
	}
	v = v*f.Scale + f.Plus
	return v, !math.IsNaN(v) && !math.IsInf(v, 0)
}
