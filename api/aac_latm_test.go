package api

import (
	"bytes"
	"fmt"
	"testing"
)

func TestLATMImplicitSBRAcrossConfigChanges(t *testing.T) {
	for _, disable := range []bool{false, true} {
		d, err := NewAACStreamDecoder(AACDecoderConfig{Transport: AACTransportLATM, DisableImplicitSBR: disable})
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		for _, cfg := range []struct {
			asc  []byte
			rate uint32
		}{
			{[]byte{0x15, 0x88}, 8000},
			{[]byte{0x14, 0x08}, 16000},
		} {
			if err := d.ensureDecoder(cfg.asc, nil); err != nil {
				t.Fatal(err)
			}
			want := cfg.rate
			if !disable {
				want *= 2
			}
			if d.sampleRate != want || d.decoder.SampleRate() != want {
				t.Fatalf("DisableImplicitSBR=%v: rate=%d, core output=%d, want %d Hz", disable, d.sampleRate, d.decoder.SampleRate(), want)
			}
		}
	}
}

func TestLATMAncillaryDataAndPartialConfig(t *testing.T) {
	for version := range 2 {
		t.Run(fmt.Sprintf("audioMuxVersion=%d", version), func(t *testing.T) {
			payload := []byte{0x12, 0xa5, 0xf8}
			element := makeLATMTestElement(version, false, payload)
			next := makeLATMTestElement(version, true, payload)
			dec := &AACStreamDecoder{}

			for n := 1; n < len(element); n++ {
				_, _, _, err := dec.parseLATMRawAccessUnit(element[:n])
				if err != errNeedMoreData || dec.latmState.haveConfig {
					t.Fatalf("first %d bytes: need more data without committing config, got %v", n, err)
				}
			}
			combined := append(element, next...)
			got, consumed, asc, err := dec.parseLATMRawAccessUnit(combined)
			if err != nil || consumed != len(element) || !bytes.Equal(got, payload) ||
				!bytes.Equal(asc, []byte{0x12, 0x10}) {
				t.Fatalf("configured element: payload %x, ASC %x, consumed %d, error %v", got, asc, consumed, err)
			}
			got, consumed, _, err = dec.parseLATMRawAccessUnit(combined[consumed:])
			if err != nil || consumed != len(next) || !bytes.Equal(got, payload) {
				t.Fatalf("element reusing config: payload %x, consumed %d, error %v", got, consumed, err)
			}
		})
	}
}

func makeLATMTestElement(version int, sameConfig bool, payload []byte) []byte {
	var data []byte
	position := 0
	write := func(value, bits int) {
		for bit := bits - 1; bit >= 0; bit-- {
			if position%8 == 0 {
				data = append(data, 0)
			}
			data[position/8] |= byte((value>>bit)&1) << (7 - position%8)
			position++
		}
	}
	if sameConfig {
		write(1, 1) // useSameStreamMux
	} else {
		write(0, 1)
		write(version, 1)
		if version == 1 {
			write(0, 1)  // audioMuxVersionA
			write(0, 10) // taraBufferFullness as an 8-bit LATM value
		}
		write(1, 1)  // allStreamsSameTimeFraming
		write(0, 13) // one subframe, program, and layer
		if version == 1 {
			write(16, 10) // explicit ASC length
		}
		write(0x1210, 16) // AAC-LC, 44.1 kHz, stereo
		write(0, 3)       // frameLengthType
		write(255, 8)     // latmBufferFullness
		write(1, 1)       // otherDataPresent
		if version == 0 {
			write(12, 9) // otherDataLenBits without an escape
		} else {
			write(12, 10) // otherDataLenBits as an 8-bit LATM value
		}
		write(0, 1) // crcCheckPresent
	}
	write(len(payload), 8)
	for _, v := range payload {
		write(int(v), 8)
	}
	write(0xabc, 12) // ancillary bits after the AAC payload
	return data
}

func TestLATMConfigLengthDoesNotConsumeInput(t *testing.T) {
	// Each version-zero ASC is followed immediately by other mux fields.
	for _, tc := range []struct {
		data []byte
		bits uint
	}{
		{[]byte{0x12, 0x10}, 16},                   // LC
		{[]byte{0x2b, 0x92, 0x08, 0}, 25},          // explicit SBR
		{[]byte{0xeb, 0x8a, 0x08, 0}, 25},          // parametric stereo
		{[]byte{0x17, 0x80, 0x5d, 0xc0, 0x10}, 40}, // explicit frequency
		{[]byte{0x12, 0x12, 0, 0}, 30},             // core coder delay
		{[]byte{0x12, 0x11, 0}, 17},                // extensionFlag3
	} {
		for size := 0; size <= len(tc.data); size++ {
			br := newBitReader(tc.data[:size])
			n, err := measureAudioSpecificConfigBits(br)
			if br.bitPos != 0 {
				t.Fatal("measurement consumed the caller's input")
			}
			if size < len(tc.data) {
				if err != errBitReaderUnderflow {
					t.Fatalf("truncated ASC %x got %v", br.buf, err)
				}
			} else if err != nil || n != tc.bits {
				t.Fatalf("ASC %x measured %d bits, want %d, error %v", br.buf, n, tc.bits, err)
			}
		}
	}
}
