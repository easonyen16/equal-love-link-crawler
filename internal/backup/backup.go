package backup

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/easonyen16/equal-love-link-crawler/api/message"
)

// pageSize 和 App 一樣（App 一頁 25～30 則）。
const pageSize = 30

var jstLoc *time.Location

func init() {
	var err error
	jstLoc, err = time.LoadLocation("Asia/Tokyo")
	if err != nil {
		jstLoc = time.FixedZone("JST", 9*60*60)
	}
}

func toJSTFilename(unixSec int64) string {
	return time.Unix(unixSec, 0).In(jstLoc).Format("20060102150405")
}

func setFileTimes(path string, unixSec int64) error {
	t := time.Unix(unixSec, 0)
	return os.Chtimes(path, t, t)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func downloadFile(url, destPath string, unixSec int64) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }() // 只讀，關閉失敗不影響結果

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, resp.Body)
	// Close 的錯誤也要檢查：寫入可能到關閉時才失敗
	if closeErr := f.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		// 不留下不完整的檔案，下次執行才會重新下載
		_ = os.Remove(destPath)
		return copyErr
	}

	return setFileTimes(destPath, unixSec)
}

func saveMessage(dir string, msg message.ChatMessage) (alreadyExists bool, err error) {
	baseName := toJSTFilename(msg.PostedDate)
	txtPath := filepath.Join(dir, baseName+".txt")

	if fileExists(txtPath) {
		return true, nil
	}

	if err := os.WriteFile(txtPath, []byte(msg.TextContent), 0644); err != nil {
		return false, err
	}
	if err := setFileTimes(txtPath, msg.PostedDate); err != nil {
		return false, err
	}

	if len(msg.ChatMedia) == 1 {
		m := msg.ChatMedia[0]
		mediaPath := filepath.Join(dir, baseName+"."+m.FileExtension)
		if err := downloadFile(m.URL, mediaPath, msg.PostedDate); err != nil {
			return false, fmt.Errorf("download media: %w", err)
		}
	} else if len(msg.ChatMedia) > 1 {
		for i, m := range msg.ChatMedia {
			mediaPath := filepath.Join(dir, fmt.Sprintf("%s-%d.%s", baseName, i+1, m.FileExtension))
			if err := downloadFile(m.URL, mediaPath, msg.PostedDate); err != nil {
				return false, fmt.Errorf("download media %d: %w", i+1, err)
			}
		}
	}

	return false, nil
}

func Room(client *message.Client, accessToken, downloadDir string, room message.TalkRoom) error {
	dir := filepath.Join(downloadDir, room.Name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	page := 1
	cursor := ""

	for {
		chatPage, err := client.GetChat(accessToken, room, pageSize, cursor)
		if err != nil {
			return err
		}

		for _, msg := range chatPage.Messages {
			if msg.PostedArtistID == 0 {
				continue
			}

			alreadyExists, err := saveMessage(dir, msg)
			if err != nil {
				return fmt.Errorf("save message %s: %w", msg.UUID, err)
			}
			if alreadyExists {
				fmt.Printf("  [完了] 既存ファイルを検出、%s のバックアップを終了\n", room.Name)
				return nil
			}
		}

		fmt.Printf("  %s: %d 件保存 (page %d)\n", room.Name, len(chatPage.Messages), page)

		if len(chatPage.Messages) == 0 || chatPage.NextCursor == "" {
			break
		}

		page++
		cursor = chatPage.NextCursor
	}

	return nil
}

func All(client *message.Client, accessToken, downloadDir string, rooms []message.TalkRoom) {
	groupDir := filepath.Join(downloadDir, client.DirName())
	for _, room := range rooms {
		if !room.IsAccessible {
			continue
		}
		fmt.Printf("\n%s のバックアップ開始...\n", room.Name)
		if err := Room(client, accessToken, groupDir, room); err != nil {
			fmt.Printf("  エラー: %v\n", err)
		}
	}
}
