package message

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 假的官方伺服器：依方法名稱回傳預先編好的 protobuf，並記下收到的請求。
type fakeServer struct {
	t        *testing.T
	handlers map[string]func(req pbMessage, h http.Header) (status int, body []byte)
	got      map[string]pbMessage
	headers  map[string]http.Header
}

func newFake(t *testing.T) (*fakeServer, *Client) {
	f := &fakeServer{t: t, handlers: map[string]func(pbMessage, http.Header) (int, []byte){}, got: map[string]pbMessage{}, headers: map[string]http.Header{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := strings.TrimPrefix(r.URL.Path, "/")
		body, _ := io.ReadAll(r.Body)
		req, err := parseMessage(body)
		if err != nil {
			t.Errorf("%s: 請求不是合法的 protobuf: %v", method, err)
		}
		f.got[method], f.headers[method] = req, r.Header.Clone()
		h, ok := f.handlers[method]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"この操作には対応していません。"}`))
			return
		}
		status, out := h(req, r.Header)
		w.Header().Set("Content-Type", "application/proto")
		w.WriteHeader(status)
		_, _ = w.Write(out)
	}))
	t.Cleanup(srv.Close)
	c := NewClient(PlatformNotEqualMe)
	c.base = srv.URL + "/"
	return f, c
}

func sessionResponse(access, refresh string) []byte {
	tokens := &pbWriter{}
	tokens.String(1, access)
	tokens.String(3, refresh)
	session := &pbWriter{}
	session.Message(1, tokens)
	session.String(2, "account-uuid")
	resp := &pbWriter{}
	resp.Message(1, session)
	return resp.buf
}

func TestLoginEncodesRequestAndParsesTokens(t *testing.T) {
	f, c := newFake(t)
	f.handlers[methodLogin] = func(pbMessage, http.Header) (int, []byte) {
		return http.StatusOK, sessionResponse("access.jwt.token", "refresh-token")
	}
	resp, err := c.Login("fan@example.com", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if resp.AccessToken != "access.jwt.token" || resp.RefreshToken != "refresh-token" || resp.AccountUUID != "account-uuid" {
		t.Fatalf("tokens = %+v", resp)
	}

	req := f.got[methodLogin]
	if req.Str(1) != "fan@example.com" || req.Str(2) != "secret" || req.Str(3) != "aed48b34-b17b-4082-a42e-2bdc0d3022ff" {
		t.Errorf("帳密或 tenant 不對: %q %q %q", req.Str(1), req.Str(2), req.Str(3))
	}
	device, _ := req.Msg(4)
	if device.Uint(1) != 1 || device.Str(2) != deviceIDFor("fan@example.com") || device.Str(3) != "iPhone" || device.Str(4) != "2.0.1" || device.Str(6) != "27.3" {
		t.Errorf("裝置資訊不對: %v", device)
	}
	h := f.headers[methodLogin]
	if h.Get("X-Device-Uuid") != device.Str(2) {
		t.Errorf("header 的裝置 ID %q 和 body 的 %q 不同", h.Get("X-Device-Uuid"), device.Str(2))
	}
	if h.Get("Authorization") != "" {
		t.Errorf("登入不該帶 Authorization")
	}
	for _, name := range []string{"Content-Type", "Connect-Protocol-Version", "X-Link-Client", "X-Request-Verification-Key", "X-Link-Review-Gate"} {
		if h.Get(name) == "" {
			t.Errorf("少了 header %s", name)
		}
	}
}

func TestDeviceIDIsStablePerAccount(t *testing.T) {
	a, b := deviceIDFor("Fan@Example.com "), deviceIDFor("fan@example.com")
	if a != b {
		t.Errorf("同一個帳號（大小寫、空白不同）應該是同一個裝置 ID: %s %s", a, b)
	}
	if a == deviceIDFor("other@example.com") {
		t.Error("不同帳號不該是同一個裝置 ID")
	}
	if len(a) != 36 || a[14] != '4' || strings.ToUpper(a) != a {
		t.Errorf("裝置 ID 不是大寫的 UUID v4: %s", a)
	}
}

func TestRefreshSendsRefreshToken(t *testing.T) {
	f, c := newFake(t)
	f.handlers[methodRefresh] = func(req pbMessage, _ http.Header) (int, []byte) {
		return http.StatusOK, sessionResponse("new-access", "new-refresh")
	}
	resp, err := c.RefreshToken("old-access", "old-refresh")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.got[methodRefresh].Str(1); got != "old-refresh" {
		t.Errorf("refresh token = %q", got)
	}
	if resp.AccessToken != "new-access" || resp.RefreshToken != "new-refresh" {
		t.Errorf("tokens = %+v", resp)
	}
}

func TestErrorsKeepServerMessage(t *testing.T) {
	f, c := newFake(t)
	f.handlers[methodRefresh] = func(pbMessage, http.Header) (int, []byte) {
		return http.StatusUnauthorized, []byte(`{"code":"unauthenticated","message":"再度ログインしてください。"}`)
	}
	f.handlers[methodLogin] = func(pbMessage, http.Header) (int, []byte) {
		return http.StatusForbidden, []byte("<!doctype html><title>403</title>")
	}
	if _, err := c.RefreshToken("", "x"); err == nil || !strings.Contains(err.Error(), "unauthenticated") {
		t.Errorf("refresh err = %v", err)
	}
	if _, err := c.Login("a", "b"); err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Errorf("login err = %v", err)
	}
}

func talkRoomEntry(uuid, name string, roomID, artistID, status uint64) *pbWriter {
	artist := &pbWriter{}
	artist.String(1, "artist-uuid")
	artist.String(3, name)
	artist.String(4, "Romaji "+name)
	artist.Uint(9, artistID)
	room := &pbWriter{}
	room.String(1, uuid)
	room.Message(2, artist)
	room.Uint(3, roomID)
	e := &pbWriter{}
	e.Message(1, room)
	e.Uint(9, status)
	return e
}

func TestGetTalkRooms(t *testing.T) {
	f, c := newFake(t)
	f.handlers[methodListTalkRooms] = func(_ pbMessage, h http.Header) (int, []byte) {
		if h.Get("Authorization") != "Bearer tok" {
			t.Errorf("Authorization = %q", h.Get("Authorization"))
		}
		resp := &pbWriter{}
		resp.Message(1, talkRoomEntry("room-a", "野口 衣織", 8, 8, 1))
		resp.Message(1, talkRoomEntry("room-b", "大谷 映美里", 1, 1, 2))
		return http.StatusOK, resp.buf
	}
	rooms, err := c.GetTalkRooms("tok")
	if err != nil {
		t.Fatal(err)
	}
	want := []TalkRoom{
		{ID: 8, UUID: "room-a", Name: "野口 衣織", RomajiName: "Romaji 野口 衣織", ArtistID: 8, IsAccessible: true},
		{ID: 1, UUID: "room-b", Name: "大谷 映美里", RomajiName: "Romaji 大谷 映美里", ArtistID: 1, IsAccessible: false},
	}
	if len(rooms) != len(want) {
		t.Fatalf("rooms = %+v", rooms)
	}
	for i := range want {
		if rooms[i] != want[i] {
			t.Errorf("room %d = %+v, want %+v", i, rooms[i], want[i])
		}
	}
}

func variant(kind uint64, url, mime string) *pbWriter {
	file := &pbWriter{}
	file.String(1, url)
	v := &pbWriter{}
	v.Uint(1, kind)
	v.Message(2, file)
	v.String(3, mime)
	return v
}

func media(kind uint64, w, h uint64, variants ...*pbWriter) *pbWriter {
	m := &pbWriter{}
	m.String(1, "media-uuid")
	m.Uint(2, kind)
	for _, v := range variants {
		m.Message(4, v)
	}
	m.Uint(6, w)
	m.Uint(7, h)
	return m
}

func chatEntry(uuid, text string, posted uint64, medias ...*pbWriter) *pbWriter {
	ts := &pbWriter{}
	ts.Uint(1, posted)
	msg := &pbWriter{}
	msg.String(1, uuid)
	msg.String(2, "room-a")
	if text != "" {
		msg.String(3, text)
	}
	for _, m := range medias {
		msg.Message(4, m)
	}
	msg.Message(5, ts)
	e := &pbWriter{}
	e.Message(1, msg)
	e.Message(3, ts)
	return e
}

func TestGetChat(t *testing.T) {
	f, c := newFake(t)
	f.handlers[methodListMessages] = func(req pbMessage, _ http.Header) (int, []byte) {
		resp := &pbWriter{}
		resp.Message(1, chatEntry("m-text", "こんにちは", 1797768035))
		resp.Message(1, chatEntry("m-image", "", 1797695895,
			media(1, 1685, 2247,
				variant(2, "https://cdn/display.jpg", "image/jpeg"),
				variant(1, "https://cdn/original.jpg", "image/jpeg"),
				variant(4, "https://cdn/thumb.jpg", "image/jpeg"))))
		resp.Message(1, chatEntry("m-video", "動画", 1797695000,
			media(2, 1080, 1920,
				variant(3, "https://cdn/video.mp4", "video/mp4"),
				variant(4, "https://cdn/poster.jpg", "image/jpeg"))))
		resp.Message(1, chatEntry("m-audio", "", 1790600673,
			media(3, 0, 0,
				variant(2, "https://cdn/voice-display.m4a", "audio/mp4"),
				variant(1, "https://cdn/voice.m4a", "audio/x-m4a"))))
		next := &pbWriter{}
		next.String(1, "cursor-2")
		resp.Message(2, next)
		return http.StatusOK, resp.buf
	}
	room := TalkRoom{UUID: "room-a", ArtistID: 8}
	page, err := c.GetChat("tok", room, 30, "cursor-1")
	if err != nil {
		t.Fatal(err)
	}

	req := f.got[methodListMessages]
	pg, _ := req.Msg(5)
	if req.Str(1) != "room-a" || req.Uint(4) != 1 || pg.Uint(1) != 30 || pg.Str(2) != "cursor-1" {
		t.Errorf("請求不對: room %q order %d size %d cursor %q", req.Str(1), req.Uint(4), pg.Uint(1), pg.Str(2))
	}
	if _, filtered := req[2]; filtered {
		t.Error("不該帶「只看媒體」的篩選")
	}
	if page.NextCursor != "cursor-2" || len(page.Messages) != 4 {
		t.Fatalf("page = %+v", page)
	}

	text := page.Messages[0]
	if text.UUID != "m-text" || text.TextContent != "こんにちは" || text.PostedDate != 1797768035 || text.PostedArtistID != 8 || len(text.ChatMedia) != 0 {
		t.Errorf("文字訊息 = %+v", text)
	}
	cases := []struct {
		i                int
		contentType, ext string
		url              string
	}{
		{1, "image", "jpeg", "https://cdn/original.jpg"},
		{2, "video", "mp4", "https://cdn/video.mp4"},
		{3, "audio", "m4a", "https://cdn/voice.m4a"},
	}
	for _, tc := range cases {
		m := page.Messages[tc.i]
		if len(m.ChatMedia) != 1 {
			t.Errorf("%s: media = %+v", m.UUID, m.ChatMedia)
			continue
		}
		got := m.ChatMedia[0]
		if got.ContentType != tc.contentType || got.FileExtension != tc.ext || got.URL != tc.url {
			t.Errorf("%s: media = %+v", m.UUID, got)
		}
	}
	if img := page.Messages[1].ChatMedia[0]; img.Width != 1685 || img.Height != 2247 {
		t.Errorf("圖片尺寸 = %dx%d", img.Width, img.Height)
	}
}

func TestGetChatLastPage(t *testing.T) {
	f, c := newFake(t)
	f.handlers[methodListMessages] = func(pbMessage, http.Header) (int, []byte) {
		resp := &pbWriter{}
		resp.Message(1, chatEntry("m", "最後", 1))
		resp.Message(2, &pbWriter{})
		return http.StatusOK, resp.buf
	}
	page, err := c.GetChat("tok", TalkRoom{UUID: "r"}, 30, "")
	if err != nil {
		t.Fatal(err)
	}
	if page.NextCursor != "" {
		t.Errorf("最後一頁不該有 cursor: %q", page.NextCursor)
	}
	if _, hasCursor := f.got[methodListMessages]; !hasCursor {
		t.Fatal("沒有收到請求")
	}
	pg, _ := f.got[methodListMessages].Msg(5)
	if _, ok := pg[2]; ok {
		t.Error("第一頁不該帶 cursor")
	}
}

func TestParseMessageRejectsTruncated(t *testing.T) {
	w := &pbWriter{}
	w.String(1, "hello")
	if _, err := parseMessage(w.buf[:len(w.buf)-2]); err == nil {
		t.Error("截斷的資料應該要報錯")
	}
}

func TestLoginAcceptingTermsSendsConsents(t *testing.T) {
	f, c := newFake(t)
	f.handlers[methodTerms] = func(pbMessage, http.Header) (int, []byte) {
		resp := &pbWriter{}
		for i, id := range []string{"terms-v2", "privacy-v3"} {
			version := &pbWriter{}
			version.String(1, id)
			item := &pbWriter{}
			item.Uint(1, uint64(i+2))
			item.Message(2, version)
			resp.Message(1, item)
		}
		return http.StatusOK, resp.buf
	}
	f.handlers[methodLogin] = func(pbMessage, http.Header) (int, []byte) {
		return http.StatusOK, sessionResponse("a", "r")
	}
	if _, err := c.Login("fan@example.com", "secret"); err != nil {
		t.Fatal(err)
	}
	if consents, _ := f.got[methodLogin].Msgs(5); len(consents) != 0 {
		t.Errorf("一般登入不該帶同意: %v", consents)
	}
	if _, err := c.LoginAcceptingTerms("fan@example.com", "secret"); err != nil {
		t.Fatal(err)
	}
	if string(f.got[methodTerms][1][0].Raw) != "\x02\x03" || f.got[methodTerms].Str(2) == "" {
		t.Errorf("條款查詢的種類或 tenant 不對")
	}
	consents, err := f.got[methodLogin].Msgs(5)
	if err != nil || len(consents) != 2 || consents[0].Str(4) != "terms-v2" || consents[1].Str(4) != "privacy-v3" {
		t.Fatalf("同意沒帶上: %v %v", consents, err)
	}
}

func TestIsTermsRequired(t *testing.T) {
	if !IsTermsRequired(&APIError{Status: 400, Code: "failed_precondition"}) || IsTermsRequired(&APIError{Status: 401, Code: "unauthenticated"}) {
		t.Error("IsTermsRequired 判斷錯誤")
	}
}
