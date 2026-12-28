package main

import (
	"encoding/binary"
	"math"
)

// The car app sends the unit's blocks of values byte for byte. known() reads those whose meaning is known. For the others, or if a car differs,
// the phone's page "Values from the car" can say which is which: a field. That goes before what is known here, and old reports are read again.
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
	"door_fl": true, "door_fr": true, "door_rl": true, "door_rr": true, "tailgate": true,
	"window_fl": true, "window_fr": true, "window_rl": true, "window_rr": true, "sunroof": true, "tyre_fl": true, "tyre_fr": true, "tyre_rl": true, "tyre_rr": true}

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

// known reads what a unit of version 3.2 is known to give. The layout comes from its own programs: QtArbiter.exe gets the doors, windows,
// sunroof and trip computer from the car in this order and with these names, and QtVictoriaIF.dll hands them out. Which number means open was
// seen in one car: 2 in all closed doors, 1 in one as it was opened; and 1 in all closed windows. 0 is "not known", and gives no value.
//
//	live      0 a mode; 4 a level; 5-8 tyres in kPa, 255: none; 12, 16, 20 units of consumption, speed, distance;
//	          24 average consumption, 28 average speed, 32 consumption now, 36 distance to empty
//	more      0-4 doors; 5-8 windows; 9 sunroof; 10-11 climate; 12 air cleaning
//
// "Left" is the driver's side: the car tells the driver's and the passenger's side apart, not left and right.
func known(b map[string][]byte) map[string]float64 {
	out := map[string]float64{}
	if m := b["more"]; len(m) == blockSize["more"] {
		for i, k := range []string{"door_fl", "door_fr", "door_rl", "door_rr", "tailgate"} {
			if m[i] == 1 || m[i] == 2 {
				out[k] = float64(2 - m[i])
			}
		}
		for i, k := range []string{"window_fl", "window_fr", "window_rl", "window_rr", "sunroof"} {
			if v := m[5+i]; v == 1 {
				out[k] = 0
			} else if v > 1 {
				out[k] = 1
			}
		}
	}
	if l := b["live"]; len(l) == blockSize["live"] {
		for i, k := range []string{"tyre_fl", "tyre_fr", "tyre_rl", "tyre_rr"} {
			if v := l[5+i]; v > 0 && v < 255 {
				out[k] = float64(v)
			}
		}
		if v, unit := binary.LittleEndian.Uint32(l[36:]), binary.LittleEndian.Uint32(l[20:]); v > 0 && v < 5000 && unit < 2 {
			out["range"] = float64(v) * []float64{1, 1.609344}[unit]
		}
	}
	return out
}

// inMiles tells what the car is set to; nil: it has not said
func inMiles(live []byte) *bool {
	if len(live) != blockSize["live"] {
		return nil
	}
	unit := binary.LittleEndian.Uint32(live[20:])
	if unit > 1 {
		return nil
	}
	miles := unit == 1
	return &miles
}
