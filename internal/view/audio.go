package view

import (
	"encoding/binary"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/spocari/tracker"

	"cinderbox/assets"
)

const sampleRate = 48000

const musicVolume = 0.35

// sounds plays the music and the effects, all of them tracker modules. The
// effects are rendered once, when first needed, and played from memory.
type sounds struct {
	ctx    *audio.Context
	song   *tracker.Player
	player *audio.Player
	clips  map[string][]byte
	live   []*audio.Player
	last   map[string]time.Time
	muted  bool
	tempo  float64
}

// stream turns a tracker player into the bytes the audio library reads.
type stream struct {
	p   *tracker.Player
	buf []float32
}

func (s *stream) Read(b []byte) (int, error) {
	n := len(b) / 8 * 2
	if n == 0 {
		return 0, nil
	}
	if cap(s.buf) < n {
		s.buf = make([]float32, n)
	}
	f := s.buf[:n]
	clear(f) // Render adds to what is there
	s.p.Render(f)
	for i, v := range f {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	return 4 * n, nil
}

func loadSounds() (*sounds, error) {
	ctx := audio.CurrentContext() // there can only ever be one
	if ctx == nil {
		ctx = audio.NewContext(sampleRate)
	}
	s := &sounds{ctx: ctx, clips: map[string][]byte{}, last: map[string]time.Time{}}
	b, err := assets.FS.ReadFile("music.it")
	if err != nil {
		return nil, err
	}
	song, err := tracker.Load(b)
	if err != nil {
		return nil, err
	}
	s.song = tracker.NewPlayer(song, sampleRate)
	if s.player, err = s.ctx.NewPlayerF32(&stream{p: s.song}); err != nil {
		return nil, err
	}
	s.player.SetBufferSize(150 * time.Millisecond)
	s.mute(load("muted") == "1")
	s.player.Play() // a browser holds it back until the first click or key
	return s, nil
}

// music brings the tune in while playing; the menu has only the chords.
func (s *sounds) music(playing bool) {
	want := 0.0
	if playing {
		want = 1
	}
	if s.tempo != want {
		s.tempo = want
		s.song.SetChannelVolume(4, 0.3+0.7*want, 3)
		s.song.SetChannelVolume(5, want, 3)
	}
}

func (s *sounds) mute(on bool) {
	s.muted = on
	if on {
		s.player.SetVolume(0)
		save("muted", "1")
	} else {
		s.player.SetVolume(musicVolume)
		save("muted", "0")
	}
}

func render(name string) []byte {
	b, err := assets.FS.ReadFile("sfx_" + name + ".it")
	if err != nil {
		return nil
	}
	song, err := tracker.Load(b)
	if err != nil {
		return nil
	}
	p := tracker.NewPlayer(song, sampleRate)
	p.SetLoop(false)
	var out []byte
	buf := make([]float32, 4096)
	quiet := 0
	for range 80 { // some three seconds at most
		clear(buf)
		more := p.Render(buf)
		loud := false
		for _, v := range buf {
			loud = loud || math.Abs(float64(v)) > 1e-4
			out = binary.LittleEndian.AppendUint32(out, math.Float32bits(v))
		}
		if loud {
			quiet = 0
		} else {
			quiet++
		}
		if !more || quiet > 6 {
			break
		}
	}
	return out
}

func (s *sounds) click() { s.play("click", 1) }

// play plays an effect. Many of one kind at once would only be noise, so
// each waits a moment before it plays again. A name without a file is
// silent.
func (s *sounds) play(name string, volume float64) { s.start(name, volume, 20) }

// speak plays the wizard's voice, which is heard however much else is.
func (s *sounds) speak(name string) { s.start(name, 1, 24) }

// start plays an effect unless more than so many are playing.
func (s *sounds) start(name string, volume float64, most int) {
	if s.muted || !(volume >= 0.03) || time.Since(s.last[name]) < 60*time.Millisecond {
		return
	}
	s.last[name] = time.Now()
	b, ok := s.clips[name]
	if !ok {
		b = render(name)
		s.clips[name] = b
	}
	if len(b) == 0 {
		return
	}
	keep := s.live[:0]
	for _, p := range s.live {
		if p.IsPlaying() {
			keep = append(keep, p)
		} else {
			_ = p.Close()
		}
	}
	s.live = keep
	if len(s.live) > most {
		return
	}
	p := s.ctx.NewPlayerF32FromBytes(b)
	p.SetVolume(min(1, volume))
	p.Play()
	s.live = append(s.live, p)
}
