package message

import (
	"fmt"
	"strings"
)

type ChatMedia struct {
	// ContentType 沿用舊 API 的分類："image"、"video"、"audio"。
	ContentType   string
	FileExtension string
	// URL 是原檔（有簽章、會過期，要在抓到後盡快下載）。
	URL    string
	Width  int
	Height int
}

type ChatMessage struct {
	UUID           string
	PostedArtistID int
	TextContent    string
	PostedDate     int64
	ChatMedia      []ChatMedia
}

type ChatPage struct {
	Messages []ChatMessage
	// NextCursor 空白表示沒有更舊的訊息了。
	NextCursor string
}

const (
	methodListMessages = "link.api.fan.v3.TalkService/ListMessages"
	// 排序：1 由新到舊。
	orderNewestFirst = 1
)

// 媒體種類與檔案版本（variant）的代碼。
const (
	mediaKindImage = 1
	mediaKindVideo = 2
	mediaKindAudio = 3

	// 4 是縮圖，不下載
	variantOriginal = 1
	variantDisplay  = 2
	variantVideo    = 3
)

// GetChat 由新到舊取一頁訊息；cursor 空白是第一頁。
//
//	request:  1 聊天室 UUID、4 排序、5 分頁 {1 筆數、2 cursor}
//	          （欄位 2、3 是「只看媒體」「媒體種類」的篩選，不帶）
//	response: repeated 1 {1 訊息}、2 {1 下一頁 cursor}
func (c *Client) GetChat(accessToken string, room TalkRoom, pageSize int, cursor string) (*ChatPage, error) {
	page := &pbWriter{}
	page.Uint(1, uint64(pageSize))
	if cursor != "" {
		page.String(2, cursor)
	}
	req := &pbWriter{}
	req.String(1, room.UUID)
	req.Uint(4, orderNewestFirst)
	req.Message(5, page)

	resp, err := c.call(methodListMessages, accessToken, req)
	if err != nil {
		return nil, fmt.Errorf("get chat failed: %w", err)
	}
	entries, err := resp.Msgs(1)
	if err != nil {
		return nil, err
	}
	out := &ChatPage{Messages: make([]ChatMessage, 0, len(entries))}
	for _, e := range entries {
		raw, err := e.Msg(1)
		if err != nil {
			return nil, err
		}
		msg, err := parseChatMessage(raw)
		if err != nil {
			return nil, err
		}
		msg.PostedArtistID = room.ArtistID
		out.Messages = append(out.Messages, msg)
	}
	next, err := resp.Msg(2)
	if err != nil {
		return nil, err
	}
	out.NextCursor = next.Str(1)
	return out, nil
}

// parseChatMessage 解析一則訊息：
//
//	1 UUID、2 聊天室 UUID、3 文字、4 repeated 媒體、5 發文時間
//	媒體：2 種類、4 repeated 版本 {1 版本、2 {1 URL、3 寬、4 高}、3 MIME}、6 寬、7 高
func parseChatMessage(m pbMessage) (ChatMessage, error) {
	posted, err := m.Timestamp(5)
	if err != nil {
		return ChatMessage{}, err
	}
	msg := ChatMessage{UUID: m.Str(1), TextContent: m.Str(3), PostedDate: posted}
	medias, err := m.Msgs(4)
	if err != nil {
		return ChatMessage{}, err
	}
	for _, md := range medias {
		media, ok, err := pickMedia(md)
		if err != nil {
			return ChatMessage{}, err
		}
		if ok {
			msg.ChatMedia = append(msg.ChatMedia, media)
		}
	}
	return msg, nil
}

func pickMedia(md pbMessage) (ChatMedia, bool, error) {
	variants, err := md.Msgs(4)
	if err != nil {
		return ChatMedia{}, false, err
	}
	byKind := map[uint64]pbMessage{}
	for _, v := range variants {
		if _, seen := byKind[v.Uint(1)]; !seen {
			byKind[v.Uint(1)] = v
		}
	}
	var chosen pbMessage
	for _, k := range []uint64{variantOriginal, variantVideo, variantDisplay} {
		if v, ok := byKind[k]; ok {
			chosen = v
			break
		}
	}
	if chosen == nil {
		return ChatMedia{}, false, nil
	}
	file, err := chosen.Msg(2)
	if err != nil {
		return ChatMedia{}, false, err
	}
	if file.Str(1) == "" {
		return ChatMedia{}, false, nil
	}
	mime := chosen.Str(3)
	return ChatMedia{
		ContentType:   mediaContentType(md.Uint(2), mime),
		FileExtension: extensionFor(mime),
		URL:           file.Str(1),
		Width:         int(md.Uint(6)),
		Height:        int(md.Uint(7)),
	}, true, nil
}

func mediaContentType(kind uint64, mime string) string {
	switch kind {
	case mediaKindImage:
		return "image"
	case mediaKindVideo:
		return "video"
	case mediaKindAudio:
		return "audio"
	}
	// 沒看過的種類退回用 MIME 判斷
	return strings.SplitN(mime, "/", 2)[0]
}

// extensionFor 換算副檔名，沿用舊 API 的寫法（圖片是 jpeg 不是 jpg，語音是 m4a）。
func extensionFor(mime string) string {
	switch strings.ToLower(strings.TrimSpace(strings.SplitN(mime, ";", 2)[0])) {
	case "image/jpeg":
		return "jpeg"
	case "image/png":
		return "png"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	case "image/heic":
		return "heic"
	case "video/mp4":
		return "mp4"
	case "video/quicktime":
		return "mov"
	case "audio/mp4", "audio/x-m4a", "audio/m4a", "audio/aac":
		return "m4a"
	case "audio/mpeg":
		return "mp3"
	}
	if _, sub, ok := strings.Cut(mime, "/"); ok && sub != "" {
		return sub
	}
	return "bin"
}
