package audio

import (
	"bytes"
	"io"
	"math"
	"testing"
)

func TestApplyStereoPanCenterKeepsBalance(t *testing.T) {
	pcm := make([]byte, 4)
	writePCM16(pcm, 0, 0, 10000)
	writePCM16(pcm, 0, 1, 8000)
	applyStereoPan(pcm, 0)
	const center = math.Sqrt2 / 2
	if got := readPCM16(pcm, 0, 0); math.Abs(float64(got)-10000*center) > 1 {
		t.Fatalf("center left = %d, want about %.0f", got, 10000*center)
	}
	if got := readPCM16(pcm, 0, 1); math.Abs(float64(got)-8000*center) > 1 {
		t.Fatalf("center right = %d, want about %.0f", got, 8000*center)
	}
}

func TestApplyStereoPanHardLeftSilencesRight(t *testing.T) {
	pcm := make([]byte, 4)
	writePCM16(pcm, 0, 0, 10000)
	writePCM16(pcm, 0, 1, 8000)
	applyStereoPan(pcm, -1)
	if got := readPCM16(pcm, 0, 0); got != 10000 {
		t.Fatalf("hard left left channel = %d, want 10000", got)
	}
	if got := readPCM16(pcm, 0, 1); got != 0 {
		t.Fatalf("hard left right channel = %d, want 0", got)
	}
}

func TestSFXPannerLivePanUpdate(t *testing.T) {
	src := make([]byte, 8)
	writePCM16(src, 0, 0, 10000)
	writePCM16(src, 0, 1, 10000)
	writePCM16(src, 1, 0, 10000)
	writePCM16(src, 1, 1, 10000)
	panner := newSFXPanner(bytes.NewReader(src), -1)
	frame := make([]byte, 4)
	if _, err := io.ReadFull(panner, frame); err != nil {
		t.Fatal(err)
	}
	if readPCM16(frame, 0, 0) != 10000 || readPCM16(frame, 0, 1) != 0 {
		t.Fatalf("frame 0 = %d,%d, want 10000,0", readPCM16(frame, 0, 0), readPCM16(frame, 0, 1))
	}
	panner.SetPan(1)
	if _, err := io.ReadFull(panner, frame); err != nil {
		t.Fatal(err)
	}
	if readPCM16(frame, 0, 0) != 0 || readPCM16(frame, 0, 1) != 10000 {
		t.Fatalf("frame 1 after pan right = %d,%d, want 0,10000", readPCM16(frame, 0, 0), readPCM16(frame, 0, 1))
	}
}

func TestSFXPannerPartialReadsHoldRemainder(t *testing.T) {
	src := make([]byte, 4)
	writePCM16(src, 0, 0, 10000)
	writePCM16(src, 0, 1, 10000)
	panner := newSFXPanner(bytes.NewReader(src), -1)
	first := make([]byte, 2)
	n, err := panner.Read(first)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("incomplete frame should be held back, got %d bytes", n)
	}
	rest, err := io.ReadAll(panner)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 4 {
		t.Fatalf("read %d bytes after remainder, want 4", len(rest))
	}
	if readPCM16(rest, 0, 0) != 10000 || readPCM16(rest, 0, 1) != 0 {
		t.Fatalf("reassembled frame = %d,%d, want 10000,0", readPCM16(rest, 0, 0), readPCM16(rest, 0, 1))
	}
}

func TestSFXFileKeyNormalizesAliases(t *testing.T) {
	if sfxFileKey(`data\wav\Water.WAV`) != sfxFileKey("wav/water.wav") {
		t.Fatalf("aliases were not normalized: %q vs %q", sfxFileKey(`data\wav\Water.WAV`), sfxFileKey("wav/water.wav"))
	}
}
