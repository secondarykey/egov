package mp4cut

import (
	"slices"
	"testing"

	"github.com/Eyevinn/mp4ff/mp4"
)

// 1サンプルずつ GetDur で引いて作った stts と一致すること。
func TestBuildSttsMatchesPerSampleLookup(t *testing.T) {
	tables := map[string]*mp4.SttsBox{
		"固定":         {SampleCount: []uint32{12}, SampleTimeDelta: []uint32{100}},
		"可変":         {SampleCount: []uint32{1, 3, 1, 2, 5}, SampleTimeDelta: []uint32{100, 101, 100, 99, 100}},
		"同じ長さの項目が続く": {SampleCount: []uint32{4, 4, 4}, SampleTimeDelta: []uint32{100, 100, 90}},
		"空の項目を含む":    {SampleCount: []uint32{0, 5, 0, 7}, SampleTimeDelta: []uint32{7, 100, 8, 50}},
		"表が足りない":     {SampleCount: []uint32{2, 3}, SampleTimeDelta: []uint32{100, 50}},
	}
	const n = 12
	for name, in := range tables {
		t.Run(name, func(t *testing.T) {
			for first := uint32(1); first <= n; first++ {
				for last := first; last <= n; last++ {
					var counts, deltas []uint32
					var wantTotal uint64
					for nr := first; nr <= last; nr++ {
						dur := in.GetDur(nr)
						wantTotal += uint64(dur)
						if k := len(deltas); k > 0 && deltas[k-1] == dur {
							counts[k-1]++
							continue
						}
						deltas = append(deltas, dur)
						counts = append(counts, 1)
					}
					got, total := buildStts(in, first, last)
					if !slices.Equal(got.SampleCount, counts) || !slices.Equal(got.SampleTimeDelta, deltas) || total != wantTotal {
						t.Fatalf("[%d,%d] = %v %v 合計 %d, want %v %v 合計 %d", first, last,
							got.SampleCount, got.SampleTimeDelta, total, counts, deltas, wantTotal)
					}
				}
			}
		})
	}
}
