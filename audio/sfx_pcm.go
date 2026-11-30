package audio

const minPCM16 = -32768
const maxPCM16 = 32767

func writePCM16(pcm []byte, frame, channel int, value int16) {
	offset := frame*4 + channel*2
	u := uint16(value)
	pcm[offset] = byte(u)
	pcm[offset+1] = byte(u >> 8)
}

func readPCM16(pcm []byte, frame, channel int) int16 {
	offset := frame*4 + channel*2
	return int16(uint16(pcm[offset]) | uint16(pcm[offset+1])<<8)
}

func scalePCM16(sample int16, gain float64) int16 {
	value := float64(sample) * gain
	if value > float64(maxPCM16) {
		return maxPCM16
	}
	if value < float64(minPCM16) {
		return minPCM16
	}
	return int16(value)
}
