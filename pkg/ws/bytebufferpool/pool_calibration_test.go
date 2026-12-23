package bytebufferpool

import (
	"bytes"
	"testing"
)

func TestPoolPutOversizedBufferDoesNotCalibrate(t *testing.T) {
	// Given: a 16MiB message-sized buffer is returned while the admission limit is 64KiB.
	var raw bytes.Buffer
	if _, err := raw.Write(make([]byte, 16<<20)); err != nil {
		t.Fatal(err)
	}
	data := raw.Bytes()[: 16<<20 : 16<<20]
	p := Pool{}
	big := &ByteBuffer{B: data}
	// When
	for i := 0; i <= calibrateCallsThreshold; i++ {
		p.Put(big)
	}
	// Then
	got := p.Get()
	if p.defaultSize > defaultMaxSize || p.maxSize > defaultMaxSize || uint64(cap(got.B)) > defaultMaxSize {
		t.Fatalf("defaultSize/maxSize/Get.cap=%d/%d/%d (limit %d)", p.defaultSize, p.maxSize, cap(got.B), defaultMaxSize)
	}
	if p.calls != ([steps]uint64{}) {
		t.Fatalf("rejected oversized puts recorded histogram: %v", p.calls)
	}
}

func TestPoolPutRejectsOversizedBeforeHistogram(t *testing.T) {
	// Given
	p := Pool{}
	capacity := defaultMaxSize + 1
	b := &ByteBuffer{B: make([]byte, 1, capacity)}
	b.B[0] = 'x'
	// When
	p.Put(b)
	// Then
	if p.calls != ([steps]uint64{}) {
		t.Fatalf("rejected buffer recorded histogram: %v", p.calls)
	}
	if len(b.B) != 1 || cap(b.B) != capacity || b.B[:1][0] != 'x' {
		t.Fatalf("rejected buffer mutated: len=%d cap=%d byte=%q", len(b.B), cap(b.B), b.B[:1][0])
	}
	if got := p.Get(); cap(got.B) != 0 {
		t.Fatalf("rejected buffer was retained: Get cap=%d; want 0", cap(got.B))
	}
}

func TestPoolPutCalibrationBoundaries(t *testing.T) {
	for _, tt := range []struct {
		name     string
		limit    uint64
		length   int
		capacity int
		wantSize uint64
	}{
		{"small_in_range", 0, 64, 64, 64},
		{"large_in_range", 0, defaultMaxSize, defaultMaxSize, defaultMaxSize},
		{"at_calibrated_limit", 128, 128, 128, 128},
		{"len_below_cap_uses_capacity", 128, 1, 128, 128},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			p := Pool{maxSize: tt.limit}
			p.calls[index(tt.capacity)] = calibrateCallsThreshold
			b := &ByteBuffer{B: make([]byte, tt.length, tt.capacity)}
			// When
			p.Put(b)
			// Then
			if p.defaultSize != tt.wantSize || p.maxSize != tt.wantSize {
				t.Fatalf("calibration default=%d max=%d; want %d", p.defaultSize, p.maxSize, tt.wantSize)
			}
			if p.calls != ([steps]uint64{}) {
				t.Fatalf("calibration did not drain calls: %v", p.calls)
			}
			if b.Len() != 0 || cap(b.B) != tt.capacity {
				t.Fatalf("admitted buffer len=%d cap=%d; want 0, %d", b.Len(), cap(b.B), tt.capacity)
			}
			got := p.Get()
			if got.Len() != 0 || cap(got.B) != int(tt.wantSize) {
				t.Fatalf("Get len=%d cap=%d; want 0, %d", got.Len(), cap(got.B), tt.wantSize)
			}
		})
	}
}

func TestPoolPutRejectsOverLimitCapacity(t *testing.T) {
	for _, tt := range []struct {
		name     string
		limit    uint64
		capacity int
	}{
		{"over_default_limit", 0, defaultMaxSize + 1},
		{"over_calibrated_limit", 128, 129},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			p := Pool{maxSize: tt.limit}
			p.calls[index(tt.capacity)] = calibrateCallsThreshold
			b := &ByteBuffer{B: make([]byte, tt.capacity)}
			b.B[0] = 'x'
			// When
			p.Put(b)
			// Then
			wantCalls := [steps]uint64{}
			wantCalls[index(tt.capacity)] = calibrateCallsThreshold
			if p.calls != wantCalls {
				t.Fatalf("rejected capacity changed histogram: calls=%v; want %v", p.calls, wantCalls)
			}
			if p.defaultSize != 0 || p.maxSize != tt.limit {
				t.Fatalf("rejected capacity changed calibration: default=%d max=%d; want 0, %d", p.defaultSize, p.maxSize, tt.limit)
			}
			if b.Len() != tt.capacity || cap(b.B) != tt.capacity || b.B[0] != 'x' {
				t.Fatalf("rejected capacity mutated buffer: len=%d cap=%d byte=%q", b.Len(), cap(b.B), b.B[:1][0])
			}
			if got := p.Get(); cap(got.B) != 0 {
				t.Fatalf("rejected capacity was retained: Get cap=%d; want 0", cap(got.B))
			}
		})
	}
}
