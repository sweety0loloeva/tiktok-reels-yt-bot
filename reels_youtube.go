package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type YtDlpDownloader struct {
	binaryPath string
}

func NewYtDlpDownloader() *YtDlpDownloader {
	return &YtDlpDownloader{
		binaryPath: "yt-dlp",
	}
}

func (d *YtDlpDownloader) CanHandle(rawURL string) bool {
	u := strings.ToLower(strings.TrimSpace(rawURL))

	isInstagramReels := strings.Contains(u, "instagram.com/reel/") ||
		strings.Contains(u, "instagram.com/reels/") ||
		strings.Contains(u, "instagr.am/reel/")

	isYouTube := strings.Contains(u, "youtube.com/watch") ||
		strings.Contains(u, "youtube.com/shorts/") ||
		strings.Contains(u, "youtu.be/") ||
		strings.Contains(u, "m.youtube.com/")

	return isInstagramReels || isYouTube
}

func (d *YtDlpDownloader) Download(ctx context.Context, rawURL string) (*MediaResult, error) {
	if _, err := exec.LookPath(d.binaryPath); err != nil {
		return nil, errors.New("yt-dlp не установлен в системе или контейнере")
	}

	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	tmpDir, err := os.MkdirTemp("", "media-dl-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()

	outputTemplate := filepath.Join(tmpDir, "video.%(ext)s")
	formatSelector := "best[ext=mp4][height<=1080]/bestvideo[ext=mp4][height<=1080]+bestaudio[ext=m4a]/best[ext=mp4]/best"

	args := []string{
		"--no-playlist",
		"--no-warnings",
		"-f", formatSelector,
		"--merge-output-format", "mp4",
		"-o", outputTemplate,
		rawURL,
	}

	cmd := exec.CommandContext(reqCtx, d.binaryPath, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ошибка yt-dlp: %w (%s)", err, strings.TrimSpace(string(output)))
	}

	var foundPath string
	var largestSize int64 = -1

	_ = filepath.WalkDir(tmpDir, func(path string, de fs.DirEntry, walkErr error) error {
		if walkErr != nil || de.IsDir() {
			return nil
		}
		info, statErr := de.Info()
		if statErr != nil {
			return nil
		}
		if info.Size() > largestSize {
			largestSize = info.Size()
			foundPath = path
		}
		return nil
	})

	if foundPath == "" || largestSize <= 0 {
		return nil, fmt.Errorf("файл видео не был создан после скачивания: %s", strings.TrimSpace(string(output)))
	}

	finalFile, err := os.CreateTemp("", "media-*.mp4")
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(foundPath)
	if err != nil {
		_ = finalFile.Close()
		_ = os.Remove(finalFile.Name())
		return nil, err
	}

	if _, err := finalFile.Write(data); err != nil {
		_ = finalFile.Close()
		_ = os.Remove(finalFile.Name())
		return nil, err
	}
	if err := finalFile.Close(); err != nil {
		_ = os.Remove(finalFile.Name())
		return nil, err
	}

	return &MediaResult{
		FilePath: finalFile.Name(),
		Title:    "",
	}, nil
}
