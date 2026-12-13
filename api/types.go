/*
 * Copyright (c) 2025 kevinzang
 * SPDX-License-Identifier: MIT
 */

// Package api provides Go AudioKit's file conversion, streaming and frame-level audio APIs.
package api

import "github.com/lalmax-pro/go-audiokit/internal/pcm"

// =============================================================================
// 音频格式常量
// =============================================================================

// AudioFormat 音频格式类型
type AudioFormat uint8

const (
	FormatUnknown   AudioFormat = iota
	FormatAAC                   // AAC 音频
	FormatPCMA                  // G.711 A-law
	FormatPCMU                  // G.711 u-law
	FormatOpus                  // Raw Opus packets
	FormatG726                  // G.726 ADPCM
	FormatPCM                   // 原始 PCM
	FormatOggOpus               // Ogg Opus 封装
	FormatFLAC                  // 原生 FLAC
	FormatWAV                   // WAV integer PCM
	FormatMP3                   // MPEG Layer III input
	FormatOggVorbis             // Vorbis in Ogg
	FormatALAC                  // Apple Lossless in MP4/M4A
)

// String 返回格式名称
func (f AudioFormat) String() string {
	switch f {
	case FormatAAC:
		return "AAC"
	case FormatPCMA:
		return "PCMA"
	case FormatPCMU:
		return "PCMU"
	case FormatOpus:
		return "Opus"
	case FormatG726:
		return "G.726"
	case FormatPCM:
		return "PCM"
	case FormatOggOpus:
		return "OggOpus"
	case FormatFLAC:
		return "FLAC"
	case FormatWAV:
		return "WAV"
	case FormatMP3:
		return "MP3"
	case FormatOggVorbis:
		return "Ogg Vorbis"
	case FormatALAC:
		return "ALAC"
	default:
		return "Unknown"
	}
}

// PCMConfig describes raw signed, interleaved little-endian PCM. A zero
// BitDepth selects 16-bit samples.
type PCMConfig = pcm.Format

// PCMInfo describes signed, interleaved little-endian samples.
type PCMInfo struct {
	SampleRate   uint32
	Channels     uint8
	BitDepth     uint32
	TotalSamples uint64 // Sample frames per channel. Zero means unknown.
}
