package media

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

type VideoMeta struct {
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	DurationSec float64 `json:"duration_sec"`
	VideoCodec  string  `json:"video_codec"`
	AudioCodec  string  `json:"audio_codec"`
}

type Processor struct{}

func NewProcessor() *Processor {
	return &Processor{}
}

func (p *Processor) IsAvailable() bool {
	_, err1 := exec.LookPath("ffmpeg")
	_, err2 := exec.LookPath("ffprobe")
	return err1 == nil && err2 == nil
}

// NeedsNormalization mengecek apakah video sudah 9:16 (toleransi 2%) dengan codec H.264 + AAC.
func (p *Processor) NeedsNormalization(m VideoMeta) bool {
	if m.Width <= 0 || m.Height <= 0 {
		return true
	}
	if m.Width > 1080 || m.Height > 1920 {
		return true
	}
	ratio := float64(m.Width) / float64(m.Height)
	target := 9.0 / 16.0
	if math.Abs(ratio-target) > 0.02 {
		return true
	}
	if strings.ToLower(m.VideoCodec) != "h264" {
		return true
	}
	if m.AudioCodec != "" && strings.ToLower(m.AudioCodec) != "aac" {
		return true
	}
	return false
}

func (p *Processor) Probe(ctx context.Context, inputPath string) (VideoMeta, error) {
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		inputPath,
	)
	out, err := cmd.Output()
	if err != nil {
		return VideoMeta{}, fmt.Errorf("ffprobe gagal: %w", err)
	}

	var parsed struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return VideoMeta{}, err
	}

	dur, _ := strconv.ParseFloat(parsed.Format.Duration, 64)
	meta := VideoMeta{DurationSec: dur}
	for _, s := range parsed.Streams {
		switch s.CodecType {
		case "video":
			meta.Width = s.Width
			meta.Height = s.Height
			meta.VideoCodec = s.CodecName
		case "audio":
			meta.AudioCodec = s.CodecName
		}
	}
	return meta, nil
}

// Normalize9x16 mengonversi video ke 1080x1920 H.264 + AAC dengan beban CPU aman untuk VPS 1-2 GB RAM.
func (p *Processor) Normalize9x16(ctx context.Context, inputPath, outputPath string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-y",
		"-i", inputPath,
		"-vf", "scale=1080:1920:force_original_aspect_ratio=decrease,pad=1080:1920:(ow-iw)/2:(oh-ih)/2:black",
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "23",
		"-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-b:a", "128k",
		"-ar", "44100",
		"-movflags", "+faststart",
		"-threads", "1",
		outputPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg re-encode gagal: %w (%s)", err, string(out))
	}
	return nil
}
