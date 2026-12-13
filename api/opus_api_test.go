package api_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/thesyncim/gopus"
	"github.com/thesyncim/gopus/container/ogg"
)

func TestOggOpusDecoderTrimsFinalPage(t *testing.T) {
	const frameSamples = 960
	const preskip = 120
	const endGranule = 2250
	const gainQ8 = -6 * 256

	enc, err := gopus.NewEncoder(gopus.EncoderConfig{
		SampleRate: 48000, Channels: 1, Application: gopus.ApplicationRestrictedCelt,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.SetFrameSize(frameSamples); err != nil {
		t.Fatal(err)
	}
	raw, err := gopus.NewDecoder(gopus.DefaultDecoderConfig(48000, 1))
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.SetGain(gainQ8); err != nil {
		t.Fatal(err)
	}

	var container, expected bytes.Buffer
	writer, err := ogg.NewWriterWithConfig(&container, ogg.WriterConfig{
		SampleRate: 48000, Channels: 1, PreSkip: preskip, OutputGain: gainQ8,
	})
	if err != nil {
		t.Fatal(err)
	}

	pcm := make([]int16, frameSamples)
	packet := make([]byte, 1500)
	decoded := make([]int16, frameSamples)
	final := ogg.Page{HeaderType: ogg.PageFlagEOS, GranulePos: endGranule, SerialNumber: writer.Serial()}
	for frame := range 3 {
		for i := range pcm {
			pcm[i] = int16(10000 * math.Sin(2*math.Pi*997*float64(frame*frameSamples+i)/48000))
		}
		n, err := enc.EncodeInt16(pcm, packet)
		if err != nil {
			t.Fatal(err)
		}
		samples, err := raw.DecodeInt16(packet[:n], decoded)
		if err != nil {
			t.Fatal(err)
		}
		if err := binary.Write(&expected, binary.LittleEndian, decoded[:samples]); err != nil {
			t.Fatal(err)
		}

		if frame == 0 {
			if err := writer.WritePacket(packet[:n], frameSamples); err != nil {
				t.Fatal(err)
			}
		} else {
			final.Segments = append(final.Segments, ogg.BuildSegmentTable(n)...)
			final.Payload = append(final.Payload, packet[:n]...)
		}
	}
	final.PageSequence = writer.PageCount()
	container.Write(final.Encode())

	dec, err := api.NewOggOpusDecoder(&container)
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	var got []byte
	for {
		pcm, err := dec.DecodeChunk()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, pcm...)
	}

	want := expected.Bytes()[preskip*2 : endGranule*2]
	if !bytes.Equal(got, want) {
		t.Fatalf("decoded %d bytes, want %d bytes with the header gain and granule trim applied", len(got), len(want))
	}
}

func TestOpusDecodeToPCM16MatchesOwned(t *testing.T) {
	const channels = 2
	const frameSamples = 960
	enc, err := api.NewPCMToOpusEncoder(api.PCMToOpusConfig{Channels: channels})
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	owned, err := api.NewOpusDecoder(48000, channels)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := api.NewOpusDecoder(48000, channels)
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]byte, 2*frameSamples*channels)
	dst := make([]int16, frameSamples*channels)
	for j := range 4 {
		for i := range pcm {
			pcm[i] = byte(i*75 + j*127)
		}
		packets, err := enc.Encode(pcm)
		if err != nil || len(packets) != 1 {
			t.Fatalf("expected one packet, got %d and %v", len(packets), err)
		}
		packet := packets[0]
		want, err := owned.Decode(packet)
		if err != nil {
			t.Fatal(err)
		}
		if j == 0 {
			pcm, err := api.DecodeOpusPacket(packet, 48000, channels)
			if err != nil || !bytes.Equal(pcm, want) {
				t.Fatalf("single-packet decode differs from a fresh OpusDecoder: %v", err)
			}
		}
		n, err := direct.DecodeToPCM16(packet, dst)
		if err != nil || n != frameSamples || len(want) != n*2*channels {
			t.Fatalf("decoded %d samples: %v", n, err)
		}
		for i, sample := range dst {
			if sample != int16(binary.LittleEndian.Uint16(want[2*i:])) {
				t.Fatalf("PCM mismatch at frame %d, sample %d", j, i)
			}
		}
	}
}
