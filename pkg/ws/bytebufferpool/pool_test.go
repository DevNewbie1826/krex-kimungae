package bytebufferpool

import "testing"

func TestPoolGetEmptyBuffer(t *testing.T) {
	for _, size := range []uint64{0, 512} {
		// Given
		p := Pool{defaultSize: size}
		// When
		b := p.Get()
		// Then
		if len(b.B) != 0 || uint64(cap(b.B)) != size {
			t.Fatalf("Get: len=%d cap=%d; want 0, %d", len(b.B), cap(b.B), size)
		}
	}
}

func TestPoolGetUsesAvailableBuffer(t *testing.T) {
	// Given: New supplies a deterministic pool result without relying on retention.
	p := Pool{defaultSize: 512}
	p.pool.New = func() any { return &ByteBuffer{B: make([]byte, 0, 128)} }
	// When
	b := p.Get()
	// Then
	if len(b.B) != 0 || cap(b.B) != 128 {
		t.Fatalf("Get: len=%d cap=%d; want 0, 128", len(b.B), cap(b.B))
	}
}

func TestPoolPutAdmission(t *testing.T) {
	for _, tt := range []struct {
		name       string
		limit      uint64
		capacity   int
		wantLen    int
		wantBucket int
	}{
		{"initial_below_limit", 0, 65535, 0, 10},
		{"initial_at_limit", 0, 65536, 0, 10},
		{"initial_above_limit", 0, 65537, 1, -1},
		{"calibrated_at_limit", 128, 128, 0, 1},
		{"calibrated_above_limit", 128, 129, 1, -1},
		{"calibrated_above_initial_limit", 131072, 131072, 0, 11},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			p := Pool{maxSize: tt.limit}
			b := &ByteBuffer{B: make([]byte, 1, tt.capacity)}
			b.B[0] = 'x'
			// When
			p.Put(b)
			// Then: no concurrent users or subsequent Get; inspect reset, not pool identity.
			if len(b.B) != tt.wantLen || cap(b.B) != tt.capacity || b.B[:1][0] != 'x' {
				t.Fatalf("Put: len=%d cap=%d byte=%q; want %d, %d, x", len(b.B), cap(b.B), b.B[:1][0], tt.wantLen, tt.capacity)
			}
			for i, calls := range p.calls {
				want := uint64(0)
				if i == tt.wantBucket {
					want = 1
				}
				if calls != want {
					t.Fatalf("bucket %d calls=%d; want %d", i, calls, want)
				}
			}
		})
	}
}

func TestPoolPutCalibrationThreshold(t *testing.T) {
	for _, tt := range []struct {
		name      string
		calls     uint64
		wantCalls uint64
		wantSize  uint64
	}{
		{"at_threshold", 41999, 42000, 0},
		{"above_threshold", 42000, 0, 128},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var p Pool
			p.calls[1] = tt.calls
			b := &ByteBuffer{B: make([]byte, 65)}
			// When
			p.Put(b)
			// Then
			if p.calls[1] != tt.wantCalls || p.defaultSize != tt.wantSize || p.maxSize != tt.wantSize || p.calibrating != 0 {
				t.Fatalf("calls=%d default=%d max=%d calibrating=%d; want %d, %d, %d, 0", p.calls[1], p.defaultSize, p.maxSize, p.calibrating, tt.wantCalls, tt.wantSize, tt.wantSize)
			}
		})
	}
}

func TestPoolCalibrateFrequencyPercentile(t *testing.T) {
	for _, tt := range []struct {
		name        string
		calls       [20]uint64
		wantDefault uint64
		wantMax     uint64
	}{
		{"dominant_bucket_excludes_outlier", [20]uint64{1: 96, 10: 4}, 128, 128},
		{"exact_percentile_includes_next_bucket", [20]uint64{1: 95, 4: 5}, 128, 1024},
		{"frequency_not_size_order", [20]uint64{1: 5, 2: 35, 4: 60}, 1024, 1024},
		{"empty_history", [20]uint64{}, 64, 33554432},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			p := Pool{calls: tt.calls}
			// When
			p.calibrate()
			// Then
			if p.defaultSize != tt.wantDefault || p.maxSize != tt.wantMax || p.calibrating != 0 {
				t.Fatalf("default=%d max=%d calibrating=%d; want %d, %d, 0", p.defaultSize, p.maxSize, p.calibrating, tt.wantDefault, tt.wantMax)
			}
			if p.calls != [20]uint64{} {
				t.Fatalf("calibration did not drain calls: %v", p.calls)
			}
		})
	}
}

func TestPoolCalibrateBusyPreservesState(t *testing.T) {
	// Given
	p := Pool{calibrating: 1, defaultSize: 256, maxSize: 1024}
	p.calls[1] = 42001
	wantCalls := p.calls
	// When
	p.calibrate()
	// Then
	if p.calls != wantCalls || p.defaultSize != 256 || p.maxSize != 1024 || p.calibrating != 1 {
		t.Fatalf("busy calibration changed state: calls=%v default=%d max=%d calibrating=%d", p.calls, p.defaultSize, p.maxSize, p.calibrating)
	}
}

func TestIndexLengthBuckets(t *testing.T) {
	for _, tt := range []struct{ length, want int }{
		{0, 0}, {1, 0}, {63, 0}, {64, 0}, {65, 1}, {128, 1},
		{129, 2}, {65536, 10}, {65537, 11}, {33554432, 19}, {33554433, 19},
	} {
		// When
		got := index(tt.length)
		// Then
		if got != tt.want {
			t.Errorf("index(%d)=%d; want %d", tt.length, got, tt.want)
		}
	}
}
