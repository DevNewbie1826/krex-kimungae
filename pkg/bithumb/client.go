package bithumb

import (
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/goccy/go-json"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	BaseUrl = "https://api.bithumb.com"
)

type Client struct {
	*common.BaseClient
}

func NewClient(apiKey, apiSecretKey string, opts ...common.Option) *Client {
	return &Client{
		BaseClient: common.NewClient(BaseUrl, apiKey, apiSecretKey, "", signer, decodeError, opts...),
	}
}

func signer(bc *common.BaseClient, keys []string, params map[string]any, req *http.Request) error {
	claim := jwt.MapClaims{
		"access_key": bc.ApiKey,
		"nonce":      uuid.NewString(),
		"timestamp":  time.Now().UnixMilli(),
	}

	if len(keys) > 0 {
		queryHash := getHash()
		defer putHash(queryHash)

		queryHash.Write([]byte(common.BuildQueryParams(keys, params)))
		claim["query_hash"] = hex.EncodeToString(queryHash.Sum(nil))
		claim["query_hash_alg"] = "SHA512"
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claim)
	tokenString, err := token.SignedString([]byte(bc.ApiSecretKey))
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+tokenString)
	return nil
}

// ErrorResponse는 API가 반환하는 표준 에러 구조체입니다.
type ErrorResponse struct {
	ErrorInfo struct {
		Message string `json:"message"`
		Name    string `json:"name"`
	} `json:"error"`
}

func (e ErrorResponse) Error() string {
	return fmt.Sprintf("API 에러: %s (코드: %s)", e.ErrorInfo.Message, e.ErrorInfo.Name)
}

// errorText accepts exchange error fields that arrive as JSON strings or
// numbers (for example Upbit's "name": 404) and stores their text form.
type errorText string

func (t *errorText) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*t = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal([]byte(trimmed), &s); err != nil {
			return err
		}
		*t = errorText(s)
		return nil
	}
	*t = errorText(trimmed)
	return nil
}

func decodeError(r io.Reader, statusCode int) (bool, error) {
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	if err := json.NewDecoder(r).Decode(&envelope); err != nil {
		return false, nil
	}
	rawError := strings.TrimSpace(string(envelope.Error))
	if rawError == "" || rawError[0] != '{' {
		return false, nil
	}
	var info struct {
		Message errorText `json:"message"`
		Name    errorText `json:"name"`
	}
	if err := json.Unmarshal([]byte(rawError), &info); err != nil {
		return false, nil
	}
	var errResp ErrorResponse
	errResp.ErrorInfo.Message = string(info.Message)
	errResp.ErrorInfo.Name = string(info.Name)
	return true, errResp
}

// 해시 객체 생성에 따르는 오버헤드를 줄여 성능을 향상시킵니다.
var hashPool = sync.Pool{
	New: func() any {
		return sha512.New()
	},
}

func getHash() hash.Hash {
	h := hashPool.Get().(hash.Hash)
	// 이전에 사용했던 데이터가 남아있지 않도록 해시 상태를 초기화합니다.
	h.Reset()
	return h
}

func putHash(h hash.Hash) {
	hashPool.Put(h)
}
