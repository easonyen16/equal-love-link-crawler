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
	// 裝置資訊的平台與種類（iOS App 送 1、1）。
	devicePlatformIOS = 1
	deviceKindPhone   = 1
)

// Login 用帳密登入。
//
//	request:  1 帳號、2 密碼、3 tenant、4 裝置資訊
//	          {1 平台、2 裝置 ID、3 機型、4 App 版本、5 種類、6 OS 版本}
func (c *Client) Login(username, password string) (*LoginResponse, error) {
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
