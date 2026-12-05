package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type MediaResult struct {
	FilePath string
	Title    string
}

type MediaDownloader interface {
	CanHandle(rawURL string) bool
	Download(ctx context.Context, rawURL string) (*MediaResult, error)
}

func extractURL(text string) string {
	for _, part := range strings.Fields(text) {
		clean := strings.Trim(part, "<>\"'()[]")
		if idx := strings.Index(strings.ToLower(clean), "]("); idx != -1 {
			clean = strings.TrimSuffix(clean[idx+2:], ")")
		}
		if strings.HasPrefix(strings.ToLower(clean), "http://") || strings.HasPrefix(strings.ToLower(clean), "https://") {
			return clean
		}
	}
	return strings.TrimSpace(text)
}

func doRequestWithRetry(ctx context.Context, client *http.Client, method, targetURL string, body []byte, headers map[string]string, attempts int) ([]byte, int, error) {
	var lastErr error

	for i := 0; i < attempts; i++ {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}

		var bodyReader io.Reader
		if body != nil {
			bodyReader = bytes.NewReader(body)
		}

		req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
		if err != nil {
			return nil, 0, err
		}

		for k, v := range headers {
			req.Header.Set(k, v)
		}
		if req.Header.Get("User-Agent") == "" {
			req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
		}

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			sleepWithContext(ctx, time.Duration(i+1)*500*time.Millisecond)
			continue
		}

		respBytes, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		if readErr != nil {
			lastErr = readErr
			sleepWithContext(ctx, time.Duration(i+1)*500*time.Millisecond)
			continue
		}

		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
			lastErr = fmt.Errorf("временная ошибка сервиса: статус %d", resp.StatusCode)
			sleepWithContext(ctx, time.Duration(i+1)*700*time.Millisecond)
			continue
		}

		return respBytes, resp.StatusCode, nil
	}

	if lastErr == nil {
		lastErr = errors.New("не удалось выполнить запрос")
	}
	return nil, 0, lastErr
}

func sleepWithContext(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
