package audio

import (
	"io"
	"math"
	"sync"
)

// sfxPanner applies a live stereo pan to PCM16 stereo audio. oto reads from a
// separate thread, so pan updates are mutex-protected.
type sfxPanner struct {
	mu      sync.Mutex
	src     io.Reader
	pan     float64
	pending []byte
}

func newSFXPanner(src io.Reader, pan float64) *sfxPanner {
	return &sfxPanner{src: src, pan: clampPan(pan)}
}

func (p *sfxPanner) SetPan(pan float64) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.pan = clampPan(pan)
	p.mu.Unlock()
}

func (p *sfxPanner) Pan() float64 {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pan
}

func (p *sfxPanner) Read(buf []byte) (int, error) {
	if p == nil {
		return 0, io.EOF
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	if len(p.pending) > 0 {
		n = copy(buf, p.pending)
		p.pending = p.pending[n:]
	}
	if n < len(buf) {
		got, err := p.src.Read(buf[n:])
		n += got
		if err != nil {
			if n > 0 {
				n = p.apply(buf[:n])
			}
			return n, err
		}
	}
	return p.apply(buf[:n]), nil
}

func (p *sfxPanner) apply(buf []byte) int {
	complete := len(buf) - len(buf)%4
	if leftover := len(buf) - complete; leftover > 0 {
		p.pending = append(p.pending, buf[complete:]...)
	}
	applyStereoPan(buf[:complete], p.pan)
	return complete
}

func applyStereoPan(pcm []byte, pan float64) {
	pan = clampPan(pan)
	// Equal-power pan: -1 is left, 0 is center, 1 is right.
	angle := (pan + 1) * math.Pi / 4
	leftGain := math.Cos(angle)
	rightGain := math.Sin(angle)
	for i := 0; i+3 < len(pcm); i += 4 {
		left := int16(uint16(pcm[i]) | uint16(pcm[i+1])<<8)
		right := int16(uint16(pcm[i+2]) | uint16(pcm[i+3])<<8)
		writePCM16(pcm, i/4, 0, scalePCM16(left, leftGain))
		writePCM16(pcm, i/4, 1, scalePCM16(right, rightGain))
	}
}

func clampPan(pan float64) float64 {
	if pan < -1 {
		return -1
	}
	if pan > 1 {
		return 1
	}
	return pan
}
