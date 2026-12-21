package message

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Platform int

const (
	PlatformEqualLove Platform = iota
	PlatformNotEqualMe
	PlatformNearlyEqualJoy
)

// 2026-12 官方把三個 App 合成同一套 API（api.link.cosm.jp，Connect + protobuf），
// 平台之間只差 tenant（舊的 X-Artist-Group-UUID）。舊的 auth／app 網域已經停用。
const (
	apiBase = "https://api.link.cosm.jp/"
	// App 的固定值（來源：iOS App 2.0.1 的流量）。
	clientHeader       = "app=fan; ver=2.0.1; platform=ios; os=27.3; build=182"
	verificationKey    = "rvk_78BBFC93-045B-4B88-A671-D2BB5B533164"
	reviewGate         = "rv-2bd0a139c1e29ab789eab6ef"
	userAgent          = "connect-dart/0.3.0"
	deviceModel        = "iPhone"
	appVersion         = "2.0.1"
	osVersion          = "27.3"
	requestTimeout     = 30 * time.Second
	maxErrorBodyLength = 512
)

type platformConfig struct {
	tenantID string
	dirName  string
}

var platformConfigs = map[Platform]platformConfig{
	PlatformEqualLove:      {tenantID: "1d85e1ca-d845-4594-a8d8-ad36db293f01", dirName: "equal-love"},
	PlatformNotEqualMe:     {tenantID: "aed48b34-b17b-4082-a42e-2bdc0d3022ff", dirName: "not-equal-me"},
	PlatformNearlyEqualJoy: {tenantID: "6554198c-baa7-482e-bf4e-01061b7ed1c7", dirName: "nearly-equal-joy"},
}

type Client struct {
	cfg      platformConfig
	deviceID string
	base     string // 測試時換成假的伺服器
	http     *http.Client
}

func NewClient(platform Platform) *Client {
	return &Client{
		cfg:      platformConfigs[platform],
		deviceID: deviceIDFor(""),
		base:     apiBase,
		http:     &http.Client{Timeout: requestTimeout},
	}
}

// UseAccount 依帳號固定裝置 ID：session 綁在登入時的裝置上，同一個帳號每次
// 都要帶同一個 ID，refresh 與之後的呼叫才認得。
func (c *Client) UseAccount(email string) { c.deviceID = deviceIDFor(email) }

// deviceIDFor 從帳號算出固定的 UUID 格式裝置 ID（大寫，同 iOS 的 identifierForVendor）。
func deviceIDFor(email string) string {
	h := sha256.Sum256([]byte("equal-love-link-crawler device " + strings.ToLower(strings.TrimSpace(email))))
	h[6] = h[6]&0x0f | 0x40 // version 4
	h[8] = h[8]&0x3f | 0x80 // RFC 4122 variant
	return strings.ToUpper(fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16]))
}

// APIError 是 Connect 的錯誤回應（JSON：code、message）；官方在 WAF 擋下時回 HTML。
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("%s（%s，HTTP %d）", e.Message, e.Code, e.Status)
}

// call 呼叫一個 Connect unary 方法，例如 "link.api.fan.v3.TalkService/ListTalkRooms"。
// accessToken 空白時不帶 Authorization（登入、refresh）。
func (c *Client) call(method, accessToken string, req *pbWriter) (pbMessage, error) {
	var body []byte
	if req != nil {
		body = req.buf
	}
	httpReq, err := http.NewRequest(http.MethodPost, c.base+method, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	h := httpReq.Header
	h.Set("User-Agent", userAgent)
	h.Set("Content-Type", "application/proto")
	h.Set("Connect-Protocol-Version", "1")
	h.Set("X-Link-Client", clientHeader)
	h.Set("X-Request-Verification-Key", verificationKey)
	h.Set("X-Link-Review-Gate", reviewGate)
	h.Set("X-Device-Uuid", c.deviceID)
	if accessToken != "" {
		h.Set("Authorization", "Bearer "+accessToken)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		apiErr := &APIError{Status: resp.StatusCode}
		var connectErr struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &connectErr) == nil && connectErr.Code != "" {
			apiErr.Code, apiErr.Message = connectErr.Code, connectErr.Message
		} else {
			if len(data) > maxErrorBodyLength {
				data = data[:maxErrorBodyLength]
			}
			apiErr.Message = strings.TrimSpace(string(data))
		}
		return nil, fmt.Errorf("%s: %w", method, apiErr)
	}
	m, err := parseMessage(data)
	if err != nil {
		return nil, fmt.Errorf("%s: 解析回應失敗: %w", method, err)
	}
	return m, nil
}

// DirName 是這個平台的備份資料夾名稱。
func (c *Client) DirName() string {
	return c.cfg.dirName
}

// ParsePlatform converts "love", "me", or "joy" (case-insensitive) to a Platform value.
func ParsePlatform(s string) (Platform, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "love":
		return PlatformEqualLove, nil
	case "me":
		return PlatformNotEqualMe, nil
	case "joy":
		return PlatformNearlyEqualJoy, nil
	default:
		return 0, fmt.Errorf("unknown platform %q: use \"love\", \"me\", or \"joy\"", s)
	}
}

// IsTermsRequired 回報 err 是否為「需要同意新版條款」（failed_precondition，
// 利用規約への同意が必要です）。同意後重新登入（LoginAcceptingTerms）就能解除。
func IsTermsRequired(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == "failed_precondition"
}
