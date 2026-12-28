package main

import "math"

// Trips are worked out from the positions each time they are looked at: what the car noted while it was offline comes hours later.
const (
	leaveM   = 150.0 // so far from where it stood counts as having left
	moveM    = 50.0  // so far from the last place counts as still moving
	stillSec = 300   // so long without that ends a trip
	gapSec   = 600   // so does a silence this long: the unit was off
	tripM    = 300.0 // shorter ones are the parking lot, or the receiver's mistakes
	fastest  = 90.0  // metres a second; a position that needs more is a mistake
)

type trip struct {
	From   point   `json:"from"`
	To     point   `json:"to"`
	Metres float64 `json:"metres"`
	Open   bool    `json:"open"` // still under way
	points []point
}

func metres(a, b point) float64 {
	dy := float64(b.Lat-a.Lat) * 0.11132
	dl := b.Lon - a.Lon
	if dl > 180e6 {
		dl -= 360e6
	} else if dl < -180e6 {
		dl += 360e6
	}
	return math.Hypot(float64(dl)*0.11132*math.Cos(float64(a.Lat)/1e6*math.Pi/180), dy)
}

func findTrips(ps []point, now int64) []trip {
	var out []trip
	if len(ps) == 0 {
		return out
	}
	stood, near := ps[0], ps[0] // where it is parked, and the last sign of it there
	var cur []point
	moved, prev := 0, ps[0] // the last point in cur that was a move
	end := func(open bool) {
		if !open {
			cur = cur[:moved+1]
		}
		t := trip{From: cur[0], To: cur[len(cur)-1], Open: open, points: cur}
		from := cur[0]
		for _, p := range cur[1:] {
			if d := metres(from, p); d >= 20 { // standing at a light is not a way
				t.Metres += d
				from = p
			}
		}
		if t.Metres >= tripM {
			out = append(out, t)
		}
		stood = cur[moved]
		cur = nil
	}
	for i, p := range ps {
		if i > 0 && metres(prev, p) > 200+fastest*float64(p.T-prev.T) {
			continue
		}
		if cur != nil && p.T-prev.T >= gapSec {
			end(false)
			near = prev
		}
		if cur == nil {
			if metres(stood, p) < leaveM {
				near = p
			} else {
				start := near
				start.Lat, start.Lon = stood.Lat, stood.Lon
				if p.T-start.T > stillSec { // the app was opened on the way: when it left is not known
					start.T = p.T
				}
				cur, moved = []point{start, p}, 1
			}
		} else {
			cur = append(cur, p)
			if metres(cur[moved], p) >= moveM {
				moved = len(cur) - 1
			} else if p.T-cur[moved].T >= stillSec {
				end(false)
				near = p
			}
		}
		prev = p
	}
	if cur != nil {
		end(now-cur[moved].T < stillSec)
	}
	return out
}
