package binance

import (
	"context"
	"fmt"
	"net/http"
)

// Withdraw 은 출금 내역입니다. (GET /sapi/v1/capital/withdraw/history)
type Withdraw struct {
	ID              string `json:"id"`              // 출금 ID
	Amount          string `json:"amount"`          // 출금 수량
	TransactionFee  string `json:"transactionFee"`  // 출금 수수료
	Coin            string `json:"coin"`            // 자산 코드
	Status          int    `json:"status"`          // 상태 코드 (0: 이메일 인증, 1: 취소, 2: 처리 중, 6: 완료 등)
	Address         string `json:"address"`         // 수신 주소
	TxID            string `json:"txId"`            // 트랜잭션 ID
	ApplyTime       string `json:"applyTime"`       // 요청 시각 (UTC 문자열)
	Network         string `json:"network"`         // 네트워크
	TransferType    int    `json:"transferType"`    // 0: 외부 출금, 1: 내부 이체
	WithdrawOrderID string `json:"withdrawOrderId"` // 클라이언트 출금 ID (Upbit identifier 대응)
	Info            string `json:"info"`            // 실패 사유 등 상세 정보
	ConfirmNo       int    `json:"confirmNo"`       // 컨펌 수
	WalletType      int    `json:"walletType"`      // 1: 펀딩 지갑, 0: 현물 지갑
	TxKey           string `json:"txKey"`           // 트랜잭션 키
	CompleteTime    string `json:"completeTime"`    // 완료 시각 (UTC 문자열)
}

// ListWithdrawalsRequest 는 출금 내역 조회 요청입니다.
type ListWithdrawalsRequest struct {
	Coin            string `json:"coin"`            // 자산 코드 (선택)
	TxID            string `json:"txId"`            // 트랜잭션 ID (선택)
	WithdrawOrderID string `json:"withdrawOrderId"` // 클라이언트 출금 ID
	Status          int    `json:"status"`          // 상태 코드
	StartTime       int64  `json:"startTime"`       // 조회 시작 시각 (ms)
	EndTime         int64  `json:"endTime"`         // 조회 종료 시각 (ms)
	Offset          int    `json:"offset"`          // 페이지 오프셋
	Limit           int    `json:"limit"`           // 개수 (기본 1000)
}

// ListWithdrawals 는 출금 내역을 조회합니다. (GET /sapi/v1/capital/withdraw/history)
// 요청 가중치(UID): 18000 — 호출 빈도를 낮게 유지하세요.
// withdraw/history 문서에는 txId 필터가 없으므로 TxID/WithdrawOrderID 는 응답 레코드를
// 클라이언트에서 대조해 걸러냅니다. (WithdrawOrderID 는 문서 파라미터로도 전송합니다.)
func (c *Client) ListWithdrawals(ctx context.Context, req *ListWithdrawalsRequest) ([]Withdraw, error) {
	query := map[string]any{}
	if req != nil {
		if req.Coin != "" {
			query["coin"] = req.Coin
		}
		if req.WithdrawOrderID != "" {
			query["withdrawOrderId"] = req.WithdrawOrderID
		}
		if req.Status != 0 {
			query["status"] = req.Status
		}
		if req.StartTime > 0 {
			query["startTime"] = req.StartTime
		}
		if req.EndTime > 0 {
			query["endTime"] = req.EndTime
		}
		if req.Offset > 0 {
			query["offset"] = req.Offset
		}
		if req.Limit > 0 {
			query["limit"] = req.Limit
		}
	}

	var withdrawals []Withdraw
	if err := c.DoQuery(ctx, http.MethodGet, true, "/sapi/v1/capital/withdraw/history", query, &withdrawals); err != nil {
		return nil, err
	}

	if req != nil && (req.TxID != "" || req.WithdrawOrderID != "") {
		filtered := withdrawals[:0]
		for _, w := range withdrawals {
			if matchesWithdrawal(w, req.TxID, req.WithdrawOrderID) {
				filtered = append(filtered, w)
			}
		}
		withdrawals = filtered
	}

	return withdrawals, nil
}

// matchesWithdrawal 은 출금 레코드가 지정된 TxID/WithdrawOrderID 필터와 일치하는지 확인합니다.
// 지정하지 않은 필터는 검사하지 않습니다.
func matchesWithdrawal(w Withdraw, txID, withdrawOrderID string) bool {
	if txID != "" && w.TxID != txID {
		return false
	}
	if withdrawOrderID != "" && w.WithdrawOrderID != withdrawOrderID {
		return false
	}
	return true
}

// GetWithdrawalRequest 는 단일 출금 내역 조회 요청입니다.
type GetWithdrawalRequest struct {
	Coin            string `json:"coin"`            // 자산 코드 (필수)
	TxID            string `json:"txId"`            // 트랜잭션 ID (선택)
	WithdrawOrderID string `json:"withdrawOrderId"` // 클라이언트 출금 ID (선택)
	Limit           int    `json:"limit"`           // 조회 개수 상한 (생략 시 문서 최대 1000)
}

// GetWithdrawal 는 출금 내역 1건을 조회합니다.
// Binance 에는 UUID 단위 조회 엔드포인트가 없어, txId/withdrawOrderId 로 필터링한
// 목록에서 요청 조건과 일치하는 항목을 반환합니다. Limit 을 지정하지 않으면 문서의
// 최대값인 1000건을 조회하고, 지정하면 그 값을 그대로 사용합니다. startTime/endTime 을
// 지정하지 않으므로 문서상 기본 조회 기간은 최근 90일입니다.
// 결과가 0건이거나 일치하는 항목이 없으면 ErrNotFound 를 감싼 오류를 반환합니다.
// 이 오류는 조회한 범위(기간: 기본 최근 90일, limit) 안에서 요청과 일치하는 출금 기록을
// 찾지 못했다는 뜻이며, 출금이 없었다는 뜻이 아닙니다. 호출 측은 더 넓은 기간/조건으로
// 확인한 뒤 판단해야 합니다.
func (c *Client) GetWithdrawal(ctx context.Context, req *GetWithdrawalRequest) (*Withdraw, error) {
	if req == nil || req.Coin == "" {
		return nil, errMissing("coin")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 1000
	}

	withdrawals, err := c.ListWithdrawals(ctx, &ListWithdrawalsRequest{
		Coin:            req.Coin,
		TxID:            req.TxID,
		WithdrawOrderID: req.WithdrawOrderID,
		Limit:           limit,
	})
	if err != nil {
		return nil, err
	}
	// 서버가 필터를 무시하고 다른 출금을 돌려줄 수 있으므로 요청 조건과 직접 대조합니다.
	for i := range withdrawals {
		if matchesWithdrawal(withdrawals[i], req.TxID, req.WithdrawOrderID) {
			return &withdrawals[i], nil
		}
	}

	return nil, errNotFoundf("조회한 범위(기간: 기본 최근 90일, limit=%d) 안에서 요청과 일치하는 출금 기록을 찾지 못했습니다 (coin=%s, txId=%s, withdrawOrderId=%s). 출금이 없었다는 뜻은 아닙니다 — 더 넓은 기간/조건으로 확인하세요",
		limit, req.Coin, req.TxID, req.WithdrawOrderID)
}

// WithdrawalAddress 는 출금 허용 주소입니다. (GET /sapi/v1/capital/withdraw/address/list)
type WithdrawalAddress struct {
	Address     string `json:"address"`     // 출금 주소
	AddressTag  string `json:"addressTag"`  // 2차 주소(태그/메모)
	Coin        string `json:"coin"`        // 자산 코드
	Name        string `json:"name"`        // 사용자 지정 주소 이름
	Network     string `json:"network"`     // 네트워크
	Origin      string `json:"origin"`      // 주소 출처 (직접 입력 시 채워짐)
	OriginType  string `json:"originType"`  // 주소 출처 유형 (거래소/지갑명)
	WhiteStatus bool   `json:"whiteStatus"` // 화이트리스트 등록 여부
}

// ListWithdrawalAddresses 는 출금 허용 주소 목록을 조회합니다. (GET /sapi/v1/capital/withdraw/address/list)
// 요청 가중치(IP): 10.
func (c *Client) ListWithdrawalAddresses(ctx context.Context) ([]WithdrawalAddress, error) {
	var addresses []WithdrawalAddress
	if err := c.DoQuery(ctx, http.MethodGet, true, "/sapi/v1/capital/withdraw/address/list", nil, &addresses); err != nil {
		return nil, err
	}

	return addresses, nil
}

// CancelWithdrawal 은 출금 취소를 요청합니다.
// Binance 는 출금 취소 API 를 제공하지 않으므로, 호출 시 명시적 에러를 반환합니다.
// (출금 전 취소가 필요하면 웹/앱에서 처리해야 합니다.)
func (c *Client) CancelWithdrawal(ctx context.Context, withdrawID string) error {
	_ = ctx
	_ = withdrawID
	return fmt.Errorf("Binance 는 출금 취소 API 를 제공하지 않습니다 (출금 ID: %q)", withdrawID)
}

// WithdrawRequest 는 디지털 자산 출금 요청입니다.
// WalletType 이 nil 이면 요청 쿼리에 walletType 이 전송되지 않으며,
// 이 경우 Binance 계정에서 현재 선택된 지갑으로 출금됩니다.
// 0(현물, spot)을 지정하면 walletType=0 이 명시적으로 전송되고,
// 1(펀딩)을 지정하면 walletType=1 이 전송됩니다.
type WithdrawRequest struct {
	Coin               string `json:"coin"`               // 자산 코드 (필수)
	Network            string `json:"network"`            // 네트워크 (필수)
	Address            string `json:"address"`            // 수신 주소 (필수)
	Amount             string `json:"amount"`             // 출금 수량 (필수)
	AddressTag         string `json:"addressTag"`         // 2차 주소(태그/메모)
	WithdrawOrderID    string `json:"withdrawOrderId"`    // 클라이언트 출금 ID
	Name               string `json:"name"`               // 주소 별칭
	TransactionFeeFlag bool   `json:"transactionFeeFlag"` // 수수료를 수신자 부담으로 할지 여부
	WalletType         *int   `json:"walletType"`         // nil: 생략(현재 선택된 지갑), 0: 현물, 1: 펀딩
}

// WithdrawResponse 는 출금 요청 응답입니다.
type WithdrawResponse struct {
	ID string `json:"id"` // 출금 ID (Binance 는 문자열 ID 반환)
}

// Withdraw 는 디지털 자산 출금을 요청합니다. (POST /sapi/v1/capital/withdraw/apply)
// 되돌릴 수 없는 동작이므로 재시도하지 말고, 실패 시 ListWithdrawals 로 처리 여부를 확인하세요.
func (c *Client) Withdraw(ctx context.Context, req *WithdrawRequest) (*WithdrawResponse, error) {
	if req == nil {
		return nil, errMissing("요청 파라미터")
	}
	if req.Coin == "" {
		return nil, errMissing("coin")
	}
	if req.Network == "" {
		return nil, errMissing("network")
	}
	if req.Address == "" {
		return nil, errMissing("address")
	}
	if req.Amount == "" {
		return nil, errMissing("amount")
	}

	query := map[string]any{
		"coin":    req.Coin,
		"network": req.Network,
		"address": req.Address,
		"amount":  req.Amount,
	}
	if req.AddressTag != "" {
		query["addressTag"] = req.AddressTag
	}
	if req.WithdrawOrderID != "" {
		query["withdrawOrderId"] = req.WithdrawOrderID
	}
	if req.Name != "" {
		query["name"] = req.Name
	}
	if req.TransactionFeeFlag {
		query["transactionFeeFlag"] = true
	}
	if req.WalletType != nil {
		query["walletType"] = *req.WalletType
	}

	var response WithdrawResponse
	if err := c.DoQuery(ctx, http.MethodPost, true, "/sapi/v1/capital/withdraw/apply", query, &response); err != nil {
		return nil, err
	}

	return &response, nil
}
