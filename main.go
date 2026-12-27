package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const canonicalImport = "auth.session.refresh"

type envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    *apiError       `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Client struct {
	baseURL string
	key     string
	http    *http.Client
}

func NewClient(baseURL, key string) (*Client, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("INFRAI_API_KEY is required")
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), key: key, http: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (c *Client) call(method, path string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequest(method, c.baseURL+path, strings.NewReader(string(payload)))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.http.Do(req)
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			return readErr
		}
		var env envelope
		if err := json.Unmarshal(data, &env); err != nil {
			return fmt.Errorf("decode envelope: %w", err)
		}
		if !env.OK {
			if res.StatusCode == http.StatusTooManyRequests && attempt < 2 {
				delay := time.Duration(1<<attempt) * 100 * time.Millisecond
				if retry := res.Header.Get("Retry-After"); retry != "" {
					delay = time.Second
				}
				time.Sleep(delay)
				continue
			}
			if env.Error == nil {
				return fmt.Errorf("api rejected request with status %d", res.StatusCode)
			}
			return fmt.Errorf("%s: %s", env.Error.Code, env.Error.Message)
		}
		if res.StatusCode >= 500 {
			return fmt.Errorf("api transport status %d", res.StatusCode)
		}
		if out != nil && len(env.Data) > 0 {
			return json.Unmarshal(env.Data, out)
		}
		return nil
	}
	return errors.New("request retry budget exhausted")
}

type Session struct {
	SessionID    string `json:"session_id"`
	RefreshToken string `json:"refresh_token"`
}

func (c *Client) CreateSession(userID string) (Session, error) {
	var out Session
	err := c.call(http.MethodPost, "/v1/auth/session/create", map[string]any{"user_id": userID, "method": "password", "require_mfa": false}, &out)
	return out, err
}

func (c *Client) RefreshSession(token string) (Session, error) {
	var out Session
	err := c.call(http.MethodPost, "/v1/auth/session/refresh", map[string]any{"refresh_token": token}, &out)
	return out, err
}

func (c *Client) RevokeSession(sessionID string) error {
	return c.call(http.MethodPost, "/v1/auth/session/revoke/"+sessionID, map[string]any{"session_id": sessionID}, nil)
}

type Delivery struct{ SubscriberID, AssetID, DownloadToken string }

type CreatorService struct{ sessions map[string]bool }

func NewCreatorService() *CreatorService { return &CreatorService{sessions: map[string]bool{}} }

func (s *CreatorService) RecordRefresh(sessionID string) { s.sessions[sessionID] = true }
func (s *CreatorService) Revoke(sessionID string)        { delete(s.sessions, sessionID) }
func (s *CreatorService) Deliver(sessionID, subscriberID, assetID string) (Delivery, error) {
	if !s.sessions[sessionID] {
		return Delivery{}, errors.New("session revoked")
	}
	return Delivery{SubscriberID: subscriberID, AssetID: assetID, DownloadToken: "delivery-" + assetID}, nil
}

func main() {
	key := os.Getenv("INFRAI_API_KEY")
	client, err := NewClient("https://api.infrai.cc", key)
	if err != nil {
		log.Fatal(err)
	}
	userID := strings.TrimSpace(os.Getenv("INFRAI_USER_ID"))
	if userID == "" {
		log.Fatal("INFRAI_USER_ID is required")
	}

	created, err := client.CreateSession(userID)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := client.RevokeSession(created.SessionID); err != nil {
			log.Printf("revoke created session: %v", err)
		}
	}()
	refreshed, err := client.RefreshSession(created.RefreshToken)
	if err != nil {
		log.Fatal(err)
	}
	if refreshed.SessionID != "" && refreshed.SessionID != created.SessionID {
		defer func() {
			if err := client.RevokeSession(refreshed.SessionID); err != nil {
				log.Printf("revoke refreshed session: %v", err)
			}
		}()
	}

	service := NewCreatorService()
	service.RecordRefresh(refreshed.SessionID)
	delivery, err := service.Deliver(refreshed.SessionID, "subscriber-7", "asset-42")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("delivered %s to %s\n", delivery.AssetID, delivery.SubscriberID)
}
