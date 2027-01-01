package runtime

import (
	"math"
	"strings"
)

func (thread *Thread) Play(name string, wait bool) {
	sounds := thread.Self.Sounds
	if len(sounds) == 0 {
		return
	}
	for _, sound := range sounds {
		if sound.Name == name {
			thread.play(sound, wait)
			return
		}
	}
	if number := Str(name).numeric(); !math.IsNaN(number) && !math.IsInf(number, 0) {
		index := int(Mod(math.Floor(number)-1, float64(len(sounds))))
		thread.play(sounds[index], wait)
	}
}

func (thread *Thread) play(sound Sound, wait bool) {
	world := thread.World
	if world.OnSound == nil {
		if wait && sound.Rate > 0 && sound.SampleCount > 0 {
			end := thread.frame() + thread.framesFor(float64(sound.SampleCount)/(float64(sound.Rate)*math.Exp2(thread.Self.Pitch/120)))
			thread.playing = func() bool { return thread.frame() < end }
			thread.soundGeneration = world.soundGeneration
			thread.suspend()
		}
		return
	}
	generation := world.soundGeneration
	playing := world.OnSound(thread.Self, sound)
	if wait && playing != nil {
		thread.playing, thread.soundGeneration = playing, generation
		thread.suspend()
	}
}

func (thread *Thread) StopSounds() { thread.World.stopSounds() }

func (thread *Thread) SetVolume(volume float64) { thread.Self.Volume = clamp(volume, 0, 100) }

func (thread *Thread) SoundEffect(name string, value float64, relative bool) {
	target := thread.Self
	switch strings.ToLower(name) {
	case "pitch":
		if relative {
			value += target.Pitch
		}
		target.Pitch = clamp(value, -360, 360)
	case "pan left/right", "pan":
		if relative {
			value += target.Pan
		}
		target.Pan = clamp(value, -100, 100)
	}
}

func (thread *Thread) ClearSoundEffects() { thread.Self.Pitch, thread.Self.Pan = 0, 0 }
