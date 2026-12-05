package main

import (
	"context"
	"log"
	"os"
	"time"

	tele "gopkg.in/telebot.v3"
)

func main() {
	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		log.Fatal("Ошибка: переменная окружения BOT_TOKEN не задана")
	}

	pref := tele.Settings{
		Token:  token,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}

	b, err := tele.NewBot(pref)
	if err != nil {
		log.Fatal(err)
	}

	downloaders := []MediaDownloader{
		NewTikTokDownloader(),
		NewYtDlpDownloader(),
	}

	b.Handle("/start", func(c tele.Context) error {
		return c.Send("Привет! Отправь ссылку на видео из TikTok, Instagram Reels или YouTube — скачаю и пришлю файл.")
	})

	b.Handle(tele.OnText, func(c tele.Context) error {
		rawURL := extractURL(c.Text())

		var selected MediaDownloader
		for _, d := range downloaders {
			if d.CanHandle(rawURL) {
				selected = d
				break
			}
		}

		if selected == nil {
			return c.Send("Поддерживаются ссылки на TikTok, Instagram Reels и YouTube (включая Shorts).")
		}

		_ = c.Send("Скачиваю видео, подожди немного...")

		res, err := selected.Download(context.Background(), rawURL)
		if err != nil {
			log.Printf("Ошибка обработки %s: %v", rawURL, err)
			return c.Send("Не удалось скачать видео. Проверь, что ссылка открыта и видео доступно.")
		}
		defer func() {
			_ = os.Remove(res.FilePath)
		}()

		video := &tele.Video{
			File:    tele.FromDisk(res.FilePath),
			Caption: res.Title,
		}

		return c.Send(video)
	})

	log.Println("Бот успешно запущен...")
	b.Start()
}
