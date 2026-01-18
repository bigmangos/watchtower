// Package wechat sends notifications through a WeChat Work application.
package wechat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// Type is the identifier for legacy WeChat Work notifications.
	Type            = "wechat"
	apiBaseURL      = "https://qyapi.weixin.qq.com"
	maxResponseSize = 1 << 20
	maxMessageBytes = 2048
)

// Client sends text messages through the WeChat Work API.
type Client struct {
	corpID     string
	corpSecret string
	toUser     string
	agentID    int
	apiURL     string
	httpClient *http.Client
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ErrCode     *int   `json:"errcode"`
}

type sendResponse struct {
	ErrCode *int `json:"errcode"`
}

// New parses comma-separated Corp ID, Corp secret, recipient and agent ID.
func New(params string) (*Client, error) {
	values := strings.Split(params, ",")
	if len(values) != 4 {
		return nil, errors.New("notification-wechat-params must contain Corp ID, secret, recipient and agent ID")
	}

	for i := range values {
		values[i] = strings.TrimSpace(values[i])
		if values[i] == "" {
			return nil, errors.New("notification-wechat-params contains an empty value")
		}
	}

	agentID, err := strconv.Atoi(values[3])
	if err != nil || agentID <= 0 {
		return nil, errors.New("notification-wechat-params agent ID must be a positive integer")
	}

	return &Client{
		corpID:     values[0],
		corpSecret: values[1],
		toUser:     values[2],
		agentID:    agentID,
		apiURL:     apiBaseURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}, nil
}

// Send delivers a text notification to the configured WeChat Work recipient.
func (c *Client) Send(message string) error {
	if strings.TrimSpace(message) == "" {
		return errors.New("WeChat notification message is empty")
	}
	if len(message) > maxMessageBytes {
		return fmt.Errorf("WeChat notification message exceeds %d bytes", maxMessageBytes)
	}

	ctx := context.Background()
	token, err := c.accessToken(ctx)
	if err != nil {
		return err
	}

	payload := struct {
		ToUser  string `json:"touser"`
		MsgType string `json:"msgtype"`
		AgentID int    `json:"agentid"`
		Text    struct {
			Content string `json:"content"`
		} `json:"text"`
		Safe int `json:"safe"`
	}{
		ToUser:  c.toUser,
		MsgType: "text",
		AgentID: c.agentID,
		Safe:    0,
	}
	payload.Text.Content = message

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode WeChat notification: %w", err)
	}

	endpoint, err := url.Parse(c.apiURL + "/cgi-bin/message/send")
	if err != nil {
		return errors.New("invalid WeChat API endpoint")
	}
	query := endpoint.Query()
	query.Set("access_token", token)
	endpoint.RawQuery = query.Encode()

	response, err := c.post(ctx, endpoint.String(), body)
	if err != nil {
		return fmt.Errorf("send WeChat notification: %w", err)
	}

	var result sendResponse
	if err := json.Unmarshal(response, &result); err != nil {
		return errors.New("decode WeChat send response")
	}
	if result.ErrCode == nil {
		return errors.New("WeChat send response did not contain an error code")
	}
	if *result.ErrCode != 0 {
		return fmt.Errorf("WeChat rejected notification (%d)", *result.ErrCode)
	}

	return nil
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	endpoint, err := url.Parse(c.apiURL + "/cgi-bin/gettoken")
	if err != nil {
		return "", errors.New("invalid WeChat API endpoint")
	}
	query := endpoint.Query()
	query.Set("corpid", c.corpID)
	query.Set("corpsecret", c.corpSecret)
	endpoint.RawQuery = query.Encode()

	response, err := c.get(ctx, endpoint.String())
	if err != nil {
		return "", fmt.Errorf("get WeChat access token: %w", err)
	}

	var result tokenResponse
	if err := json.Unmarshal(response, &result); err != nil {
		return "", errors.New("decode WeChat token response")
	}
	if result.ErrCode == nil {
		return "", errors.New("WeChat token response did not contain an error code")
	}
	if *result.ErrCode != 0 {
		return "", fmt.Errorf("WeChat rejected token request (%d)", *result.ErrCode)
	}
	if result.AccessToken == "" {
		return "", errors.New("WeChat token response did not contain an access token")
	}

	return result.AccessToken, nil
}

func (c *Client) get(ctx context.Context, endpoint string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("create WeChat API request")
	}

	return c.do(request)
}

func (c *Client) post(ctx context.Context, endpoint string, body []byte) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("create WeChat API request")
	}
	request.Header.Set("Content-Type", "application/json")

	return c.do(request)
}

func (c *Client) do(request *http.Request) ([]byte, error) {
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, errors.New("WeChat API request failed")
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return nil, errors.New("read WeChat API response")
	}
	if len(body) > maxResponseSize {
		return nil, errors.New("WeChat API response is too large")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("WeChat API returned HTTP status %d", response.StatusCode)
	}

	return body, nil
}
