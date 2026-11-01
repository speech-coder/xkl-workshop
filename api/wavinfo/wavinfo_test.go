package wavinfo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func chunk(id string, body []byte) []byte {
	b := append([]byte(id), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(body)))
	b = append(b, body...)
	if len(body)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func fmtChunk(rate, ch, bits int) []byte {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint16(b[0:], 1)
	binary.LittleEndian.PutUint16(b[2:], uint16(ch))
	binary.LittleEndian.PutUint32(b[4:], uint32(rate))
	binary.LittleEndian.PutUint32(b[8:], uint32(rate*ch*bits/8))
	binary.LittleEndian.PutUint16(b[12:], uint16(ch*bits/8))
	binary.LittleEndian.PutUint16(b[14:], uint16(bits))
	return chunk("fmt ", b)
}

func wave(id string, chunks ...[]byte) []byte {
	body := []byte("WAVE")
	for _, c := range chunks {
		body = append(body, c...)
	}
	h := append([]byte(id), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(h[4:], uint32(len(body)))
	return append(h, body...)
}

func parse(t *testing.T, b []byte) (Info, error) {
	t.Helper()
	return Parse(bytes.NewReader(b), int64(len(b)))
}

func TestRate44100Mono16(t *testing.T) {
	b := wave("RIFF", fmtChunk(44100, 1, 16), chunk("data", make([]byte, 2*44100)))
	i, err := parse(t, b)
	if err != nil || i.SampleRate != 44100 || i.Frames != 44100 || i.Channels != 1 || i.Bits != 16 {
		t.Fatalf("%+v, %v", i, err)
	}
}

func TestFramesAreCountedPerChannel(t *testing.T) {
	b := wave("RIFF", fmtChunk(16000, 2, 24), chunk("data", make([]byte, 6*1000)))
	i, err := parse(t, b)
	if err != nil || i.Frames != 1000 {
		t.Fatalf("%+v, %v", i, err)
	}
}

func TestAnOddSizedChunkBeforeDataIsPadded(t *testing.T) {
	// the LIST chunk's 5 bytes are followed by a pad byte; reading as if there were none puts "data" in the wrong place
	b := wave("RIFF", fmtChunk(16000, 1, 16), chunk("LIST", []byte("abcde")), chunk("data", make([]byte, 2*800)))
	i, err := parse(t, b)
	if err != nil || i.Frames != 800 {
		t.Fatalf("%+v, %v", i, err)
	}
}

func TestRF64TakesTheDataSizeFromDS64(t *testing.T) {
	ds := make([]byte, 28)
	binary.LittleEndian.PutUint64(ds[8:], 2*500)
	data := append([]byte("data"), 0xff, 0xff, 0xff, 0xff)
	data = append(data, make([]byte, 2*500)...)
	b := wave("RF64", chunk("ds64", ds), fmtChunk(8000, 1, 16), data)
	i, err := parse(t, b)
	if err != nil || i.Frames != 500 || i.SampleRate != 8000 {
		t.Fatalf("%+v, %v", i, err)
	}
}

func TestACutShortFileIsReadAsFarAsItGoes(t *testing.T) {
	b := wave("RIFF", fmtChunk(16000, 1, 16), chunk("data", make([]byte, 2*1000)))
	b = b[:len(b)-400] // 200 samples lost
	i, err := parse(t, b)
	if err != nil || i.Frames != 800 {
		t.Fatalf("%+v, %v", i, err)
	}
}

func TestNotWAVE(t *testing.T) {
	for name, b := range map[string][]byte{
		"empty":  {},
		"klatt":  append([]byte("KLTT"), make([]byte, 40)...),
		"an AVI": append([]byte("RIFF\x00\x00\x00\x00AVI "), make([]byte, 40)...),
	} {
		if _, err := parse(t, b); !errors.Is(err, ErrNotWAVE) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := parse(t, wave("RIFF", fmtChunk(16000, 1, 16))); err == nil {
		t.Error("a file with no data chunk")
	}
}

func TestOnlyUncompressedSamplesCanBeCounted(t *testing.T) {
	adpcm := fmtChunk(16000, 1, 4)
	binary.LittleEndian.PutUint16(adpcm[8:], 0x11) // IMA ADPCM
	if _, err := parse(t, wave("RIFF", adpcm, chunk("data", make([]byte, 4096)))); err == nil {
		t.Fatal("an ADPCM file's length in samples was guessed from its size")
	}
	ext := fmtChunk(16000, 1, 16)
	binary.LittleEndian.PutUint16(ext[8:], 0xFFFE)
	if i, err := parse(t, wave("RIFF", ext, chunk("data", make([]byte, 2*300)))); err != nil || i.Frames != 300 {
		t.Fatalf("an extensible file: %+v, %v", i, err)
	}
	flt := fmtChunk(48000, 1, 32)
	binary.LittleEndian.PutUint16(flt[8:], 3)
	if i, err := parse(t, wave("RIFF", flt, chunk("data", make([]byte, 4*100)))); err != nil || i.Frames != 100 {
		t.Fatalf("a float file: %+v, %v", i, err)
	}
}

func TestBlockAlignIsTheFrameSizeWhenItIsThere(t *testing.T) {
	// 20-bit samples in 3-byte containers, written with a block align of 6 for two channels
	f := fmtChunk(16000, 2, 24)
	b := wave("RIFF", f, chunk("data", make([]byte, 6*50)))
	if i, err := parse(t, b); err != nil || i.Frames != 50 {
		t.Fatalf("%+v, %v", i, err)
	}
}
