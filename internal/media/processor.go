package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gabriel-vasile/mimetype"

	"github.com/SoftwareOnService/Chitra/internal/domain"
)

var ErrInvalidMedia = errors.New("invalid or unsupported media")

type Info struct {
	Width      int
	Height     int
	DurationMS int64
	Format     string
}

type Processor struct {
	ffmpegPath    string
	ffprobePath   string
	watermarkPath string
}

func NewProcessor(ffmpegPath, ffprobePath, watermarkPath string) *Processor {
	return &Processor{
		ffmpegPath:    ffmpegPath,
		ffprobePath:   ffprobePath,
		watermarkPath: watermarkPath,
	}
}

func (p *Processor) Validate(path string, mediaType domain.MediaType, expectedContentType string) error {
	detected, err := mimetype.DetectFile(path)
	if err != nil {
		return fmt.Errorf("detect media type: %w", err)
	}
	mimeType := strings.ToLower(strings.Split(detected.String(), ";")[0])
	expectedContentType = strings.ToLower(strings.TrimSpace(strings.Split(expectedContentType, ";")[0]))
	if mimeType == "application/octet-stream" || mimeType == "" {
		return fmt.Errorf("%w: unrecognized file signature", ErrInvalidMedia)
	}

	switch mediaType {
	case domain.MediaImage:
		if !strings.HasPrefix(mimeType, "image/") {
			return fmt.Errorf("%w: expected image, detected %s", ErrInvalidMedia, mimeType)
		}
	case domain.MediaVideo:
		if !strings.HasPrefix(mimeType, "video/") && mimeType != "application/mxf" {
			return fmt.Errorf("%w: expected video, detected %s", ErrInvalidMedia, mimeType)
		}
	default:
		return fmt.Errorf("%w: unknown media type", ErrInvalidMedia)
	}

	if expectedContentType != "" && !compatibleContentType(expectedContentType, mimeType) {
		return fmt.Errorf("%w: expected %s, detected %s", ErrInvalidMedia, expectedContentType, mimeType)
	}
	return nil
}

func (p *Processor) Probe(ctx context.Context, path string) (Info, error) {
	output, err := p.run(ctx, p.ffprobePath,
		"-v", "error",
		"-show_entries", "format=duration:stream=codec_type,width,height",
		"-of", "json",
		path,
	)
	if err != nil {
		return Info{}, fmt.Errorf("ffprobe: %w", err)
	}
	var payload struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(output, &payload); err != nil {
		return Info{}, fmt.Errorf("decode ffprobe output: %w", err)
	}
	info := Info{}
	for _, stream := range payload.Streams {
		if stream.CodecType == "video" {
			info.Width = stream.Width
			info.Height = stream.Height
			break
		}
	}
	if info.Width == 0 || info.Height == 0 {
		return Info{}, fmt.Errorf("%w: no video stream with dimensions", ErrInvalidMedia)
	}
	if payload.Format.Duration != "" {
		seconds, err := strconv.ParseFloat(payload.Format.Duration, 64)
		if err == nil && seconds > 0 {
			info.DurationMS = int64(seconds * 1000)
		}
	}
	info.Format = strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	return info, nil
}

func (p *Processor) ProcessImage(ctx context.Context, source, output string) error {
	if p.watermarkPath == "" {
		return errors.New("watermark path is not configured")
	}
	if _, err := os.Stat(p.watermarkPath); err != nil {
		return fmt.Errorf("watermark file: %w", err)
	}
	filter := "[0:v]scale=600:-2[base];" +
		"[1:v]format=rgba,colorchannelmixer=aa=0.35[wm];" +
		"[base][wm]overlay=(W-w)/2:(H-h)/2:format=auto,format=yuv420p"
	_, err := p.run(ctx, p.ffmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", source,
		"-i", p.watermarkPath,
		"-filter_complex", filter,
		"-frames:v", "1",
		"-c:v", "libwebp", "-quality", "80", "-preset", "picture",
		output,
	)
	if err != nil {
		return fmt.Errorf("image transcode: %w", err)
	}
	return nil
}

func (p *Processor) ProcessVideo(ctx context.Context, source, previewOutput, posterOutput string) error {
	_, err := p.run(ctx, p.ffmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", source,
		"-map", "0:v:0", "-map", "0:a:0?",
		"-vf", "scale=-2:720",
		"-c:v", "libx264", "-preset", "fast", "-crf", "23",
		"-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart",
		previewOutput,
	)
	if err != nil {
		return fmt.Errorf("video transcode: %w", err)
	}
	_, err = p.run(ctx, p.ffmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", source,
		"-map", "0:v:0",
		"-frames:v", "1",
		"-vf", "scale=600:-2",
		"-c:v", "libwebp", "-quality", "80",
		posterOutput,
	)
	if err != nil {
		return fmt.Errorf("poster extraction: %w", err)
	}
	return nil
}

func (p *Processor) run(ctx context.Context, binary string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, binary, args...)
	var stdout bytes.Buffer
	stderr := &limitedBuffer{limit: 64 * 1024}
	command.Stdout = &stdout
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("%s: %s", binary, message)
	}
	return stdout.Bytes(), nil
}

func compatibleContentType(expected, detected string) bool {
	aliases := map[string][]string{
		"image/jpeg":       {"image/jpeg"},
		"image/png":        {"image/png"},
		"image/webp":       {"image/webp"},
		"image/gif":        {"image/gif"},
		"image/tiff":       {"image/tiff"},
		"image/heic":       {"image/heic", "image/heif"},
		"image/heif":       {"image/heif", "image/heic"},
		"image/avif":       {"image/avif"},
		"video/mp4":        {"video/mp4"},
		"video/quicktime":  {"video/quicktime"},
		"video/webm":       {"video/webm"},
		"video/x-matroska": {"video/x-matroska", "video/webm"},
		"video/x-msvideo":  {"video/x-msvideo", "video/avi"},
		"video/mxf":        {"video/mxf", "application/mxf"},
	}
	allowed, ok := aliases[expected]
	if !ok {
		return expected == detected
	}
	for _, candidate := range allowed {
		if candidate == detected {
			return true
		}
	}
	return false
}

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	originalLength := len(p)
	remaining := b.limit - b.buffer.Len()
	if remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = b.buffer.Write(p)
	}
	return originalLength, nil
}

func (b *limitedBuffer) String() string {
	return b.buffer.String()
}
