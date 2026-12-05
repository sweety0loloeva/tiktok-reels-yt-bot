package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type TikTokDownloader struct {
	httpClient *http.Client
}

func NewTikTokDownloader() *TikTokDownloader {
	return &TikTokDownloader{
		httpClient: &http.Client{Timeout: 45 * time.Second},
	}
}

type tikwmResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Play  string `json:"play"`
		Title string `json:"title"`
	} `json:"data"`
}

func (d *TikTokDownloader) CanHandle(rawURL string) bool {
	u := strings.ToLower(strings.TrimSpace(rawURL))
	return strings.Contains(u, "tiktok.com/") ||
		strings.Contains(u, "vm.tiktok.com/") ||
		strings.Contains(u, "vt.tiktok.com/")
}

func (d *TikTokDownloader) Download(ctx context.Context, rawURL string) (*MediaResult, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 70*time.Second)
	defer cancel()

	form := url.Values{}
	form.Set("url", rawURL)
	form.Set("hd", "1")

	body, status, err := doRequestWithRetry(
		reqCtx,
		d.httpClient,
		http.MethodPost,
		"https://www.tikwm.com/api/",
		[]byte(form.Encode()),
		map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"Accept":       "application/json",
		},
		3,
	)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("TikWM вернул статус %d", status)
	}

	var parsed tikwmResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("ошибка чтения ответа TikWM: %w", err)
	}
	if parsed.Code != 0 || parsed.Data.Play == "" {
		return nil, errors.New("не удалось получить видео без водяного знака")
	}

	videoBytes, dlStatus, err := doRequestWithRetry(reqCtx, d.httpClient, http.MethodGet, parsed.Data.Play, nil, nil, 3)
	if err != nil {
		return nil, err
	}
	if dlStatus != http.StatusOK {
		return nil, fmt.Errorf("ошибка скачивания видео: статус %d", dlStatus)
	}

	tmpFile, err := os.CreateTemp("", "tiktok-*.mp4")
	if err != nil {
		return nil, err
	}

	if _, err := tmpFile.Write(videoBytes); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpFile.Name())
		return nil, err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpFile.Name())
		return nil, err
	}

	title := strings.TrimSpace(parsed.Data.Title)
	if len([]rune(title)) > 200 {
		title = string([]rune(title)[:200]) + "..."
	}

	return &MediaResult{
		FilePath: tmpFile.Name(),
		Title:    title,
	}, nil
}
