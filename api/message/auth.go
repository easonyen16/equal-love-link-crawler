package message

import (
	"errors"
	"fmt"
)

type LoginResponse struct {
	AccessToken  string
	RefreshToken string
	AccountUUID  string
}

const (
	methodLogin   = "link.api.public.v3.SessionService/LoginWithPassword"
	methodRefresh = "link.api.public.v3.SessionService/RefreshSession"
	methodTerms   = "link.api.public.v3.TermsService/ListCurrentTerms"
	// 要同意的文件種類：2 使用條款、3 隱私權政策（App 登入時送的就是這兩種）。
	termsKindTerms   = 2
	termsKindPrivacy = 3
	// 裝置資訊的平台與種類（iOS App 送 1、1）。
	devicePlatformIOS = 1
	deviceKindPhone   = 1
)

// CurrentTerms 回傳這個 tenant 目前版本的使用條款與隱私權政策的版本 UUID（不需要登入）。
//
//	request:  1 種類（packed repeated）、2 tenant
//	response: repeated 1 {1 種類、2 版本 {1 版本 UUID、2 種類、3 tenant、4 日期、6 名稱…}}
func (c *Client) CurrentTerms() ([]string, error) {
	kinds := &pbWriter{}
	kinds.varint(termsKindTerms)
	kinds.varint(termsKindPrivacy)
	req := &pbWriter{}
	req.Bytes(1, kinds.buf)
	req.String(2, c.cfg.tenantID)
	resp, err := c.call(methodTerms, "", req)
	if err != nil {
		return nil, fmt.Errorf("list current terms failed: %w", err)
	}
	items, err := resp.Msgs(1)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, item := range items {
		version, err := item.Msg(2)
		if err != nil {
			return nil, err
		}
		if id := version.Str(1); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// Login 用帳密登入。
//
//	request:  1 帳號、2 密碼、3 tenant、4 裝置資訊
//	          {1 平台、2 裝置 ID、3 機型、4 App 版本、5 種類、6 OS 版本}
func (c *Client) Login(username, password string) (*LoginResponse, error) {
	return c.login(username, password, nil)
}

// LoginAcceptingTerms 登入並同意目前版本的使用條款與隱私權政策（和 App 按「同意」一樣），
// 在欄位 5 帶上 repeated {4 條款版本 UUID}。只在使用者答應後呼叫。
func (c *Client) LoginAcceptingTerms(username, password string) (*LoginResponse, error) {
	terms, err := c.CurrentTerms()
	if err != nil {
		return nil, err
	}
	return c.login(username, password, terms)
}

func (c *Client) login(username, password string, consents []string) (*LoginResponse, error) {
	c.UseAccount(username)
	device := &pbWriter{}
	device.Uint(1, devicePlatformIOS)
	device.String(2, c.deviceID)
	device.String(3, deviceModel)
	device.String(4, appVersion)
	device.Uint(5, deviceKindPhone)
	device.String(6, osVersion)

	req := &pbWriter{}
	req.String(1, username)
	req.String(2, password)
	req.String(3, c.cfg.tenantID)
	req.Message(4, device)
	for _, id := range consents {
		consent := &pbWriter{}
		consent.String(4, id)
		req.Message(5, consent)
	}

	resp, err := c.call(methodLogin, "", req)
	if err != nil {
		return nil, fmt.Errorf("login failed: %w", err)
	}
	return parseSession(resp)
}

// RefreshToken 用 refresh token 換新的 session（refresh token 也會換新）。
// accessToken 留著是為了和舊版介面相同，新 API 不需要。
func (c *Client) RefreshToken(_ string, refreshToken string) (*LoginResponse, error) {
	req := &pbWriter{}
	req.String(1, refreshToken)
	resp, err := c.call(methodRefresh, "", req)
	if err != nil {
		return nil, fmt.Errorf("refresh token failed: %w", err)
	}
	return parseSession(resp)
}

// parseSession 解析登入與 refresh 共用的回應：
//
//	1 {1 {1 access token、2 到期、3 refresh token、4 到期}、2 帳號 UUID、3 session UUID}
func parseSession(resp pbMessage) (*LoginResponse, error) {
	session, err := resp.Msg(1)
	if err != nil {
		return nil, err
	}
	tokens, err := session.Msg(1)
	if err != nil {
		return nil, err
	}
	out := &LoginResponse{
		AccessToken:  tokens.Str(1),
		RefreshToken: tokens.Str(3),
		AccountUUID:  session.Str(2),
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		return nil, errors.New("回應裡沒有 token")
	}
	return out, nil
}
