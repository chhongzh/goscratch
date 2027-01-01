package player

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"strings"
	"sync/atomic"
	"time"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

const (
	defaultSampleRate = 48000
	audioFrameSize    = 8
)

type soundBank struct {
	assets  fs.FS
	warn    warningHandler
	context *audio.Context
	cache   map[string]*soundClip
	voices  []*voice
	paused  bool
}

type soundClip struct {
	pcm        []byte
	sampleRate int
}

type voice struct {
	target *rt.Target
	player *audio.Player
	stream *voiceStream
	active bool
}

type voiceStream struct {
	clip     *soundClip
	baseRate float64
	position float64
	effects  atomic.Pointer[voiceEffects]
}

type voiceEffects struct {
	rate            float64
	pan             float64
	panMix, panKeep float32
}

func (bank *soundBank) play(target *rt.Target, sound rt.Sound) func() bool {
	if bank.cache == nil {
		bank.cache = make(map[string]*soundClip)
	}
	clip, found := bank.cache[sound.File]
	if !found {
		var err error
		clip, err = readSound(bank.assets, sound.File)
		bank.cache[sound.File] = clip
		if err != nil {
			bank.warn("load sound", sound.File, err)
		}
	}
	if clip == nil {
		return nil
	}
	if bank.context == nil {
		bank.context = audio.CurrentContext()
		if bank.context == nil {
			bank.context = audio.NewContext(defaultSampleRate)
		}
	}
	stream := &voiceStream{clip: clip, baseRate: float64(clip.sampleRate) / float64(bank.context.SampleRate())}
	player, err := bank.context.NewPlayerF32(stream)
	if err != nil {
		bank.warn("play sound", sound.File, err)
		return nil
	}
	player.SetBufferSize(80 * time.Millisecond)
	playing := &voice{target: target, player: player, stream: stream, active: true}
	playing.updateEffects()
	bank.voices = append(bank.voices, playing)
	if !bank.paused {
		player.Play()
	}
	return func() bool { return playing.active }
}

func (bank *soundBank) update() {
	active := bank.voices[:0]
	for _, playing := range bank.voices {
		if !bank.paused && !playing.player.IsPlaying() {
			bank.closeVoice(playing)
			continue
		}
		playing.updateEffects()
		active = append(active, playing)
	}
	clear(bank.voices[len(active):])
	bank.voices = active
}

func (bank *soundBank) pause(paused bool) {
	if bank.paused == paused {
		return
	}
	if paused {
		bank.update()
	}
	bank.paused = paused
	for _, playing := range bank.voices {
		if paused {
			playing.player.PauseAndStopReading()
		} else {
			playing.player.Play()
		}
	}
}

func (bank *soundBank) stop() {
	for _, playing := range bank.voices {
		bank.closeVoice(playing)
	}
	clear(bank.voices)
	bank.voices = bank.voices[:0]
}

func (bank *soundBank) closeVoice(playing *voice) {
	playing.active = false
	if err := playing.player.Close(); err != nil {
		bank.warn("close sound player", "", err)
	}
}

func (playing *voice) updateEffects() {
	rate := playing.stream.baseRate * math.Exp2(clamp(playing.target.Pitch, -360, 360)/120)
	pan := clamp(playing.target.Pan, -100, 100) / 100
	if current := playing.stream.effects.Load(); current == nil || current.rate != rate || current.pan != pan {
		angle := pan * math.Pi / 2
		playing.stream.effects.Store(&voiceEffects{rate: rate, pan: pan, panMix: float32(math.Sin(math.Abs(angle))), panKeep: float32(math.Cos(angle))})
	}
	volume := clamp(playing.target.Volume, 0, 100) / 100
	if playing.player.Volume() != volume {
		playing.player.SetVolume(volume)
	}
}

func (stream *voiceStream) Read(dst []byte) (int, error) {
	effects := stream.effects.Load()
	pcm := stream.clip.pcm
	frames := len(pcm) / audioFrameSize
	var written int
	for written+audioFrameSize <= len(dst) && stream.position < float64(frames) {
		frame := int(stream.position)
		next := min(frame+1, frames-1)
		fraction := float32(stream.position - float64(frame))
		left := sampleBetween(pcm, frame*audioFrameSize, next*audioFrameSize, fraction)
		right := sampleBetween(pcm, frame*audioFrameSize+4, next*audioFrameSize+4, fraction)
		if effects.pan < 0 {
			left, right = left+right*effects.panMix, right*effects.panKeep
		} else if effects.pan > 0 {
			left, right = left*effects.panKeep, right+left*effects.panMix
		}
		binary.LittleEndian.PutUint32(dst[written:], math.Float32bits(left))
		binary.LittleEndian.PutUint32(dst[written+4:], math.Float32bits(right))
		written += audioFrameSize
		stream.position += effects.rate
	}
	if stream.position >= float64(frames) {
		return written, io.EOF
	}
	if written == 0 && len(dst) != 0 {
		return 0, io.ErrShortBuffer
	}
	return written, nil
}

func sampleBetween(pcm []byte, start, end int, fraction float32) float32 {
	first := math.Float32frombits(binary.LittleEndian.Uint32(pcm[start:]))
	second := math.Float32frombits(binary.LittleEndian.Uint32(pcm[end:]))
	return first + (second-first)*fraction
}

type decodedSound interface {
	io.Reader
	SampleRate() int
}

func readSound(assets fs.FS, name string) (*soundClip, error) {
	if assets == nil {
		return nil, fmt.Errorf("asset filesystem is unavailable")
	}
	data, err := fs.ReadFile(assets, name)
	if err != nil {
		return nil, err
	}
	var decoded decodedSound
	switch strings.ToLower(path.Ext(name)) {
	case ".wav":
		if clip, err := decodeIMAWave(data); clip != nil || err != nil {
			return clip, err
		}
		decoded, err = wav.DecodeF32(bytes.NewReader(data))
	case ".mp3":
		decoded, err = mp3.DecodeF32(bytes.NewReader(data))
	default:
		return nil, fmt.Errorf("unsupported sound format %q", path.Ext(name))
	}
	if err != nil {
		return nil, err
	}
	pcm, err := io.ReadAll(decoded)
	if err != nil {
		return nil, err
	}
	if len(pcm) == 0 || len(pcm)%audioFrameSize != 0 || decoded.SampleRate() <= 0 {
		return nil, fmt.Errorf("invalid or empty PCM stream")
	}
	return &soundClip{pcm: pcm, sampleRate: decoded.SampleRate()}, nil
}
