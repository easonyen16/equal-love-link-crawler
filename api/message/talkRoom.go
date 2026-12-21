package message

import "fmt"

type TalkRoom struct {
	// ID 是舊 API 的聊天室 ID（新 API 仍附帶），--rooms 用它篩選。
	ID         int
	UUID       string
	Name       string
	RomajiName string
	// ArtistID 是舊 API 的成員 ID，對應 member.official_member_id。
	ArtistID int
	// IsAccessible 表示已訂閱、讀得到訊息。
	IsAccessible bool
}

const (
	methodListTalkRooms = "link.api.fan.v3.TalkService/ListTalkRooms"
	// 聊天室的訂閱狀態：1 訂閱中，2 未訂閱。
	subscriptionActive = 1
)

// GetTalkRooms 列出這個 tenant 的所有聊天室（含未訂閱的）。
//
//	response: repeated 1 {1 聊天室 {1 UUID、2 成員 {3 名字、4 羅馬拼音、9 舊成員 ID}、3 舊聊天室 ID}、9 訂閱狀態}
func (c *Client) GetTalkRooms(accessToken string) ([]TalkRoom, error) {
	resp, err := c.call(methodListTalkRooms, accessToken, &pbWriter{})
	if err != nil {
		return nil, fmt.Errorf("get talk rooms failed: %w", err)
	}
	entries, err := resp.Msgs(1)
	if err != nil {
		return nil, err
	}
	rooms := make([]TalkRoom, 0, len(entries))
	for _, e := range entries {
		room, err := e.Msg(1)
		if err != nil {
			return nil, err
		}
		artist, err := room.Msg(2)
		if err != nil {
			return nil, err
		}
		rooms = append(rooms, TalkRoom{
			ID:           int(room.Uint(3)),
			UUID:         room.Str(1),
			Name:         artist.Str(3),
			RomajiName:   artist.Str(4),
			ArtistID:     int(artist.Uint(9)),
			IsAccessible: e.Uint(9) == subscriptionActive,
		})
	}
	return rooms, nil
}
