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

func decodeError(r io.Reader, statusCode int) (bool, error) {
	var errResp ErrorResponse
	// 본문을 디코딩 시도
	if err := json.NewDecoder(r).Decode(&errResp); err == nil {
		// error.name 존재 시 상세 반환
		if strings.TrimSpace(errResp.ErrorInfo.Name) != "" {
			return true, errResp
		}
		// error.name이 없어도 error.message가 유효하면 상세 반환
		if strings.TrimSpace(errResp.ErrorInfo.Message) != "" {
			return true, errResp
		}
	}
	// 둘 다 없거나 디코딩 실패면 폴백
	return false, nil
}

// hashPool은 sha512.new()로 생성된 hash.Hash 객체를 재사용하기 위한 sync.Pool입니다.
// 해시 객체 생성에 따르는 오버헤드를 줄여 성능을 향상시킵니다.
var hashPool = sync.Pool{
	New: func() any {
		// 풀에 사용 가능한 객체가 없을 때 새로운 해시 객체를 생성합니다.
		return sha512.New()
	},
}

// getHash는 풀에서 해시 객체를 가져와 리셋한 후 반환합니다.
func getHash() hash.Hash {
	// 풀에서 객체를 가져옵니다. 타입 단언을 통해 hash.Hash로 변환합니다.
	h := hashPool.Get().(hash.Hash)
	// 이전에 사용했던 데이터가 남아있지 않도록 해시 상태를 초기화합니다.
	h.Reset()
	return h
}

// putHash는 사용이 끝난 해시 객체를 다시 풀에 반환합니다.
func putHash(h hash.Hash) {
	hashPool.Put(h)
}
