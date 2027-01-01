package player

import (
	"encoding/binary"
	"errors"
	"math"
)

var imaIndexDelta = [...]int{-1, -1, -1, -1, 2, 4, 6, 8}

var imaSteps = [...]int{
	7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31,
	34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143,
	157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658,
	724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024,
	3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899,
	15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767,
}

func decodeIMAWave(data []byte) (*soundClip, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, nil
	}
	var format, samples []byte
	var frames uint32
	for chunks := data[12:]; len(chunks) >= 8; {
		length := binary.LittleEndian.Uint32(chunks[4:])
		if uint64(length) > uint64(len(chunks)-8) {
			return nil, errors.New("truncated WAV chunk")
		}
		body := chunks[8 : 8+length]
		switch string(chunks[:4]) {
		case "fmt ":
			if len(body) < 2 || binary.LittleEndian.Uint16(body) != 0x11 {
				return nil, nil
			}
			format = body
		case "fact":
			if len(body) >= 4 {
				frames = binary.LittleEndian.Uint32(body)
			}
		case "data":
			samples = body
		}
		chunks = chunks[min(len(chunks), 8+int(length)+int(length%2)):]
	}
	if format == nil {
		return nil, nil
	}
	if len(format) < 16 || binary.LittleEndian.Uint16(format[2:]) != 1 || binary.LittleEndian.Uint16(format[14:]) != 4 {
		return nil, errors.New("expected mono 4-bit IMA ADPCM")
	}
	rate := int(binary.LittleEndian.Uint32(format[4:]))
	blockSize := int(binary.LittleEndian.Uint16(format[12:]))
	if rate <= 0 || blockSize < 4 || len(samples) < 4 {
		return nil, errors.New("invalid IMA ADPCM header")
	}
	count := len(samples) / blockSize * (1 + (blockSize-4)*2)
	if last := len(samples) % blockSize; last >= 4 {
		count += 1 + (last-4)*2
	}
	if frames > 0 && uint64(frames) < uint64(count) {
		count = int(frames)
	}
	if count > (128<<20)/audioFrameSize {
		return nil, errors.New("decoded IMA ADPCM exceeds 128 MiB")
	}
	pcm := make([]byte, 0, count*audioFrameSize)
	for len(samples) >= 4 && len(pcm) < cap(pcm) {
		block := samples[:min(blockSize, len(samples))]
		samples = samples[len(block):]
		predictor := int(int16(binary.LittleEndian.Uint16(block)))
		stepIndex := int(block[2])
		if stepIndex >= len(imaSteps) {
			return nil, errors.New("invalid IMA ADPCM step index")
		}
		pcm = appendMono(pcm, predictor)
		for _, pair := range block[4:] {
			for _, nibble := range [2]byte{pair & 15, pair >> 4} {
				if len(pcm) == cap(pcm) {
					break
				}
				magnitude := int(nibble & 7)
				delta := ((2*magnitude + 1) * imaSteps[stepIndex]) >> 3
				if nibble&8 != 0 {
					delta = -delta
				}
				predictor = min(32767, max(-32768, predictor+delta))
				stepIndex = min(len(imaSteps)-1, max(0, stepIndex+imaIndexDelta[magnitude]))
				pcm = appendMono(pcm, predictor)
			}
		}
	}
	return &soundClip{pcm: pcm, sampleRate: rate}, nil
}

func appendMono(pcm []byte, sample int) []byte {
	bits := math.Float32bits(float32(sample) / 32768)
	return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(pcm, bits), bits)
}
