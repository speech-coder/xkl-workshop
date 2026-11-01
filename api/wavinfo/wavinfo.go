// Package wavinfo reads what an annotation needs to know of a recording's audio: its sample rate and how many samples
// there are. It reads the container's header only, never the samples, and knows RIFF and RF64 WAVE files. The
// native Klatt container is not one of them (ErrNotWAVE): its rate comes from the DSP service's manifest, which the
// caller has.
package wavinfo

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// ErrNotWAVE says the file is not a RIFF or RF64 WAVE container.
var ErrNotWAVE = errors.New("not a RIFF or RF64 WAVE file")

// Info is what the header says.
type Info struct {
	SampleRate int64 // frames per second, per channel
	Frames     int64 // samples per channel
	Channels   int
	Bits       int
	Format     int // the fmt chunk's format tag: 1 is integer PCM, 3 is float
}

// Read reads the header of the file at path.
func Read(path string) (Info, error) {
	f, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Info{}, err
	}
	return Parse(f, st.Size())
}

// Parse reads a header from r, a file of `size` bytes (the data chunk may claim more than the file holds, and a
// file cut short is read as far as it goes, not believed).
func Parse(r io.ReaderAt, size int64) (Info, error) {
	var hdr [12]byte
	if _, err := r.ReadAt(hdr[:], 0); err != nil {
		return Info{}, fmt.Errorf("%w: %v", ErrNotWAVE, err)
	}
	id := string(hdr[0:4])
	if (id != "RIFF" && id != "RF64") || string(hdr[8:12]) != "WAVE" {
		return Info{}, ErrNotWAVE
	}
	var info Info
	var haveFmt bool
	var blockAlign int64
	var ds64Data int64 = -1
	off := int64(12)
	for off+8 <= size {
		var ch [8]byte
		if _, err := r.ReadAt(ch[:], off); err != nil {
			return Info{}, fmt.Errorf("chunk at %d: %w", off, err)
		}
		name, n := string(ch[0:4]), int64(binary.LittleEndian.Uint32(ch[4:8]))
		body := off + 8
		switch name {
		case "fmt ":
			var b [16]byte
			if n < 16 {
				return Info{}, fmt.Errorf("fmt chunk of %d bytes", n)
			}
			if _, err := r.ReadAt(b[:], body); err != nil {
				return Info{}, err
			}
			info.Format = int(binary.LittleEndian.Uint16(b[0:2]))
			info.Channels = int(binary.LittleEndian.Uint16(b[2:4]))
			blockAlign = int64(binary.LittleEndian.Uint16(b[12:14]))
			info.SampleRate = int64(binary.LittleEndian.Uint32(b[4:8]))
			info.Bits = int(binary.LittleEndian.Uint16(b[14:16]))
			haveFmt = true
		case "ds64":
			var b [16]byte
			if _, err := r.ReadAt(b[:], body); err != nil {
				return Info{}, err
			}
			ds64Data = int64(binary.LittleEndian.Uint64(b[8:16]))
		case "data":
			if !haveFmt {
				return Info{}, errors.New("a data chunk before the fmt chunk")
			}
			if info.Channels <= 0 || info.Bits <= 0 || info.SampleRate <= 0 {
				return Info{}, fmt.Errorf("fmt says %d channels, %d bits, %d Hz", info.Channels, info.Bits, info.SampleRate)
			}
			if id == "RF64" && n == 0xFFFFFFFF && ds64Data >= 0 {
				n = ds64Data
			}
			if left := size - body; n > left {
				n = left // cut short, or a streamed file that claims 4 GiB: what is there is what there is
			}
			// Only uncompressed samples have a frame of channels times bytes: ADPCM and the like pack several samples
			// into a block, so their length in bytes says nothing about their length in samples.
			switch info.Format {
			case 1, 3, 0xFFFE: // PCM, IEEE float, extensible (which also says PCM or float, and is by far the common case)
			default:
				return Info{}, fmt.Errorf("format tag %#x is not uncompressed PCM or float: its length in samples cannot be told from its size", info.Format)
			}
			frame := int64(info.Channels) * int64((info.Bits+7)/8)
			if blockAlign > 0 {
				frame = blockAlign
			}
			info.Frames = n / frame
			return info, nil
		}
		off = body + n + n&1 // chunks are padded to an even length
	}
	return Info{}, errors.New("no data chunk")
}
