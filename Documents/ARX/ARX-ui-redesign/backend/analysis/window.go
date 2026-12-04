package analysis

import (
	"math"
	"strconv"
)

// Window is a stretch of some channels, thinned to what a plot can show.
//
// Thinning keeps, per time bucket, each channel's lowest and highest reading
// in the order they happened: a plot of it is the plot of every frame at that
// width, and a one-frame pressure spike still reaches its height. An average
// would flatten exactly the moments analysis is for. Two rows per bucket, at
// the bucket's first and last frame, so every channel shares one time axis
// (what uPlot draws); a channel's extreme sits up to a bucket from its frame,
// which at a pixel a bucket cannot be seen.
type Window struct {
	From     int64             `json:"from"`
	To       int64             `json:"to"`
	Raw      bool              `json:"raw"`      // every frame in [From, To], unthinned
	BucketMs float64           `json:"bucketMs"` // 0 when raw
	T        []int64           `json:"t"`
	Channels map[string]column `json:"channels"`
}

// column is a channel's values as JSON: three decimals, well under any
// sensor's resolution, and null for a gap. Written in one go rather than a
// MarshalJSON per number; an overview is a hundred thousand of them.
type column []float32

func (c column) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, len(c)*7+2)
	b = append(b, '[')
	for i, v := range c {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendNum(b, float64(v))
	}
	return append(b, ']'), nil
}

func appendNum(b []byte, v float64) []byte {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return append(b, "null"...)
	}
	r := math.Round(v*1000) / 1000
	if r == 0 {
		r = 0 // no -0
	}
	return strconv.AppendFloat(b, r, 'f', -1, 64)
}

// Num is one number as JSON, null when it is not one.
type Num float64

func (n Num) MarshalJSON() ([]byte, error) { return appendNum(nil, float64(n)), nil }

// window is [from, to] of the channels named, at most about 2·points rows:
// every frame when that many fit, else thinned into points buckets.
func window(s *Series, from, to int64, points int, ids []string) *Window {
	var chans []*Channel
	for _, id := range ids {
		if c := s.Channel(id); c != nil {
			chans = append(chans, c)
		}
	}
	a, b := lowerBound(s.T, float64(from)), upperBound(s.T, float64(to))
	w := &Window{From: from, To: to, Channels: make(map[string]column, len(chans))}

	if b-a <= 2*points || to <= from {
		w.Raw = true
		w.T = append([]int64(nil), s.T[a:b]...)
		for _, c := range chans {
			w.Channels[c.ID] = append(column(nil), c.Values[a:b]...)
		}
		return w
	}

	w.BucketMs = float64(to-from) / float64(points)
	cols := make([]column, len(chans))
	for j := range cols {
		cols[j] = make(column, 0, 2*points)
	}
	w.T = make([]int64, 0, 2*points)

	for i := a; i < b; {
		// The frames of this bucket: [i, k).
		// The last bucket takes the frame at to as well.
		n := min(math.Floor((float64(s.T[i])-float64(from))/w.BucketMs), float64(points-1))
		edge := float64(from) + w.BucketMs*(n+1)
		if n == float64(points-1) {
			edge = math.Inf(1)
		}
		k := i + 1
		for k < b && float64(s.T[k]) < edge {
			k++
		}
		if k-i == 1 {
			w.T = append(w.T, s.T[i])
			for j, c := range chans {
				cols[j] = append(cols[j], c.Values[i])
			}
			i = k
			continue
		}
		w.T = append(w.T, s.T[i], s.T[k-1])
		for j, c := range chans {
			lo, hi := -1, -1
			for f := i; f < k; f++ {
				v := c.Values[f]
				if isGap(v) {
					continue
				}
				if lo < 0 || v < c.Values[lo] {
					lo = f
				}
				if hi < 0 || v > c.Values[hi] {
					hi = f
				}
			}
			switch {
			case lo < 0:
				cols[j] = append(cols[j], gap, gap)
			case lo <= hi:
				cols[j] = append(cols[j], c.Values[lo], c.Values[hi])
			default:
				cols[j] = append(cols[j], c.Values[hi], c.Values[lo])
			}
		}
		i = k
	}
	for j, c := range chans {
		w.Channels[c.ID] = cols[j]
	}
	return w
}
