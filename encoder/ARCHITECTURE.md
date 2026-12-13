# Audio conversion architecture

The file API and packet API share interleaved PCM and codec implementations. They differ in how callers supply input and finalize the output.

```text
demo, examples, TranscodeFile
  └─ audiofile.Convert
       └─ openFilePCM → PCMDecoder.Read → writeFilePCM → encoder or container

PCM, G.711, G.726 or a raw Opus packet
  └─ PCMProvider.DecodeToPCM → AACTranscoder.Encode → Flush → Close

s16le → pcm.Converter → G711Encoder or PCMToOpusEncoder
                                          └─ optional OggOpusWriter
```

## File ownership and error handling

[TranscodeFileWithInfo](../api/transcode_file.go) returns the decoded rate, channel count, depth and input frames consumed per channel. Output resampling, AAC padding and container trimming can change the playback sample count. [Convert](../internal/audiofile/file.go) rejects identical files including hard links. It stages the output in the destination directory and renames it on success. Read errors, partial sample frames, empty input and output close errors leave an existing destination in place.

The caller owns any reader or writer supplied to an API. Close each decoder to release codec state. [PCMDecoder](../api/pcm_stream.go) handles sequential reads. Vorbis and ALAC need random access and a byte length. WAV and ALAC use a seekable destination. MP3 pulls decoded PCM from a reader, including during AAC encoder priming.

Use [NewAACPCMDecoder](../api/aac_decoder.go) or [NewOggOpusPCMDecoder](../api/opus_api.go) for an `io.Reader` source. Read the returned decoder through EOF to collect the full PCM stream. The AAC adapter reads through the first decoded frame to determine the layout and rejects a change of sample rate or channel count. For pushed AAC chunks, reuse one `AACStreamDecoder` and call `Flush` at the end.

## Sample layout and streaming

- Signed interleaved little-endian PCM is the common boundary. FLAC, WAV and ALAC can preserve 24-bit input. AAC, Opus and G.711 file encoders use its high 16 bits. Raw encoders accept s16le.
- For AAC, the PCM channel order is L, R, C, optional LFE, then rear speakers. AAC element order is center first for 3–6 channels. The codec maps between the two orders. A four-channel stream has a back center speaker. Only 5.1 uses the LFE filter. Mono LC decodes to dual mono. HE-AAC v2 reconstructs stereo from a mono core.
- The [PCM converter](../internal/pcm/convert.go) retains incomplete frames, mixes channels, and applies one resampling clock across all channels. The final sample count is rounded once. [G.726](../decoder/g7xx.go) retains predictor state and incomplete codewords. Its packed AAL2 stream must end on a byte boundary.
- [G711Encoder](../api/g711_api.go) converts s16le to A-law or µ-law. Call `Flush` to collect pending samples and detect incomplete input. The [companding tests](../g711/g711_test.go) cover every int16 value and all 256 codewords for both laws.
- [AACTranscoder](pcm_to_aac.go) processes complete frames directly and buffers the remaining bytes. A raw Opus packet is indivisible. Each successful `Encode` returns caller-owned data. Write the bytes returned by `Flush` before `Close`. A successful flush ends the stream. Give each concurrent stream its own encoder.
- `PCMToOpusEncoder.EncodeTo` and `AACStreamDecoder.DecodeChunkFunc` lend data for the duration of the callback. Copy retained data. A failed callback has already consumed its packet or frame. `OggOpusWriter.Close` drains lookahead, writes the final page and signals how many samples to keep.

[ALAC encoding](../internal/alac/packet.go) uses first differences, adaptive Rice coding and a verbatim fallback. For equal left and right high words, its stereo matrix produces a zero difference channel and retains the low bytes. [Vorbis encoding](../internal/vorbis/encode.go) uses a fixed MDCT window, floor 1 and residue 1. It skips empty partitions and selects magnitude/angle coupling for identical overlapped spectra. The ALAC and Vorbis file readers use the Go modules listed in the [notices](../THIRD_PARTY_NOTICES.md).

## AAC codec and transport

The [AAC encoder](../aac/encoder.go) uses a separate analysis buffer for each mono or stereo element. It reads 1,024 s16le samples per channel, converts to planar float and filters the 5.1 effects channel at 120 Hz. With three to six channels, [the packet writer](../aac/transport.go) assigns element IDs and tags in AAC order and adds one end marker and byte alignment per access unit. One block of lookahead delays the first output. A nonempty stream produces one priming frame plus one frame per input block, including the zero-padded final block.

Each channel rotates through three PCM slots for the previous, current and incoming block. The encoder combines windowing and folding into one pass over paired samples. Rate control uses the maximum magnitude to skip silent bands and looks up exact bit costs for signed coefficient tuples. Escape book 11 still counts the actual escape payload.

The [cosine transform](../internal/mdct/mdct.go) combines the initial rotation, bit reversal and first FFT stage. Remaining stages use contiguous twiddles shared by all streams. ARM64 uses NEON. AMD64 uses SSE2 for the window and selects the FFT kernel using the AVX2 feature reported by `x/sys/cpu`, falling back to SSE2. Other architectures and the `purego` build use the scalar kernels. Each caller owns its scratch buffer. The decoder writes long-window overlap directly into the output and saved tail. HE-AAC synthesis rotates ten delay slots for its QMF filter bank.

Use `encoder.DefaultAACEncoderConfig()` for ADTS AAC-LC. The encoder uses long sine windows, an FFT-based MDCT, scalefactor-band quantization and entropy coding. Temporal noise shaping is supported on decode. The Main profile setting uses the LC-compatible tool subset. Prediction in Main streams is unsupported. For packet boundaries, use ADTS and call `aac.SplitADTS` once per frame. A raw byte stream can contain several concatenated access units when flushed.

The [stream decoder](../api/aac_stream_decoder.go) extracts the AudioSpecificConfig and raw access unit from ADTS, LOAS or raw LATM. It accepts one raw block per ADTS frame and one program, layer and subframe for LATM. Channel configurations 1 through 6 are supported. Changes to the configuration start a new decoder. Use `DecodeChunkFunc` to handle each frame with its own output format. For known low-rate LC inputs set `DisableImplicitSBR` to preserve the core sample rate.

The [decoder](../aac/decoder.go) parses the whole access unit before advancing overlap, prediction and stereo state. Dual-rate HE-AAC v1 uses a 32-band analysis bank and 64-band synthesis bank. SBR reconstructs high frequencies with the signaled envelopes and noise floors. HE-AAC v2 adds hybrid bands, decorrelation, level, coherence and phase parameters. A signaled SBR payload overrides the low-rate LC setting. Low-rate LC without an extension uses linear interpolation by default. Single-rate SBR, 960-sample frames and program configuration elements are unsupported.

The encoder uses a single joint stereo element by default. To partition work by channel, set `api.AACEncodeOptions{IndependentStereo: true}`. Two mono encoders each use half the target bitrate and quantize their spectra separately. The packet writer combines the individual channel streams in one CPE with `common_window=0`. Independent coding gives up mid/side coding and cross-channel bit allocation. On one core it can take more time than joint stereo. For 3–6 channels the existing channel elements can run concurrently without changing the bitstream.

When several cores are available at construction, an encoder runs independent elements in parallel and waits for all of them before assembling a frame. Input order, lookahead, priming and flush behavior stay fixed. File conversion reuses an output slice after each synchronous write. In a live stream use `enc.AppendEncode(dst[:0], input)` only after consuming the previous contents of `dst`. Keep input and output storage separate.

## Verification

See the [conversion matrix](../README.en.md#supported-file-conversions) and [playback guide](../demo/README.en.md). Run `bash scripts/verify-audio-examples.sh --player` to check speech waveforms, speaker placement, sample counts and headless playback.

The [benchmark results](../README.en.md#benchmarks) separate steady-state frame processing, AAC encoder creation and file conversion. The G.711 conversion cases include 48 kHz stereo to 8 kHz mono. Compare cumulative allocations separately from elapsed time and keep the sample rate, channel count and benchmark duration fixed.
