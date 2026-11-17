package binance

import (
	"context"
	"net/http"
)

// NetworkInfo 는 자산별 네트워크 정보입니다. (GET /sapi/v1/capital/config/getall networkList)
type NetworkInfo struct {
	Network              string `json:"network"`              // 네트워크 코드 (예: BTC, ERC20)
	Coin                 string `json:"coin"`                 // 자산 코드
	IsDefault            bool   `json:"isDefault"`            // 기본 네트워크 여부
	DepositEnable        bool   `json:"depositEnable"`        // 입금 가능 여부
	WithdrawEnable       bool   `json:"withdrawEnable"`       // 출금 가능 여부
	DepositDesc          string `json:"depositDesc"`          // 입금 불가 사유
	WithdrawDesc         string `json:"withdrawDesc"`         // 출금 불가 사유
	SpecialTips          string `json:"specialTips"`          // 공통 유의사항
	SpecialWithdrawTips  string `json:"specialWithdrawTips"`  // 출금 유의사항
	Name                 string `json:"name"`                 // 네트워크 표시명
	ResetAddressStatus   bool   `json:"resetAddressStatus"`   // 주소 재등록 필요 여부
	AddressRegex         string `json:"addressRegex"`         // 주소 형식 정규식
	MemoRegex            string `json:"memoRegex"`            // 메모 형식 정규식
	WithdrawFee          string `json:"withdrawFee"`          // 출금 수수료
	WithdrawMin          string `json:"withdrawMin"`          // 최소 출금 수량
	WithdrawMax          string `json:"withdrawMax"`          // 최대 출금 수량
	WithdrawInternalMin  string `json:"withdrawInternalMin"`  // 내부 이체 최소 수량
	DepositDust          string `json:"depositDust"`          // 입금 먼지 기준
	MinConfirm           int    `json:"minConfirm"`           // 입금 확정 컨펌 수
	UnLockConfirm        int    `json:"unLockConfirm"`        // 출금 잠금 해제 컨펌 수
	SameAddress          bool   `json:"sameAddress"`          // 입출금 주소 동일 여부
	WithdrawTag          bool   `json:"withdrawTag"`          // 출금 태그 필요 여부
	EstimatedArrivalTime int    `json:"estimatedArrivalTime"` // 예상 소요 시간 (분)
	Busy                 bool   `json:"busy"`                 // 네트워크 혼잡 여부
	ContractAddressURL   string `json:"contractAddressUrl"`   // 컨트랙트 주소 URL
	ContractAddress      string `json:"contractAddress"`      // 컨트랙트 주소
	Denomination         int    `json:"denomination"`         // 단위 (예: 8)
}

// CoinInfo 는 자산(코인)별 입출금 가능 정보입니다. (GET /sapi/v1/capital/config/getall)
// Upbit 의 GetServiceStatus / GetDepositChance 에 대응하는 Binance 방식입니다.
type CoinInfo struct {
	Coin              string        `json:"coin"`              // 자산 코드
	Name              string        `json:"name"`              // 자산 이름
	Free              string        `json:"free"`              // 사용 가능 수량
	Locked            string        `json:"locked"`            // 잠긴 수량
	Freeze            string        `json:"freeze"`            // 동결 수량
	Withdrawing       string        `json:"withdrawing"`       // 출금 처리 중 수량
	Ipoing            string        `json:"ipoing"`            // 상장 진행 중 수량
	Ipoable           string        `json:"ipoable"`           // 상장 가능 수량
	Storage           string        `json:"storage"`           // 보관 수량
	IsLegalMoney      bool          `json:"isLegalMoney"`      // 법정화폐 여부
	Trading           bool          `json:"trading"`           // 거래 가능 여부
	DepositAllEnable  bool          `json:"depositAllEnable"`  // 모든 네트워크 입금 가능 여부
	WithdrawAllEnable bool          `json:"withdrawAllEnable"` // 모든 네트워크 출금 가능 여부
	NetworkList       []NetworkInfo `json:"networkList"`       // 네트워크별 정보
}

// ListCoins 는 입출금 가능 자산과 네트워크 정보를 조회합니다. (GET /sapi/v1/capital/config/getall)
// 요청 가중치(IP): 10.
func (c *Client) ListCoins(ctx context.Context) ([]CoinInfo, error) {
	var coins []CoinInfo
	if err := c.DoQuery(ctx, http.MethodGet, true, "/sapi/v1/capital/config/getall", nil, &coins); err != nil {
		return nil, err
	}

	return coins, nil
}

// WalletStatus 는 자산/네트워크별 입출금 상태입니다.
// Upbit 의 WalletStatus(지갑 상태)에 대응합니다.
type WalletStatus struct {
	Coin                 string `json:"coin"`                 // 자산 코드
	Network              string `json:"network"`              // 네트워크 코드
	DepositEnable        bool   `json:"depositEnable"`        // 입금 가능 여부
	WithdrawEnable       bool   `json:"withdrawEnable"`       // 출금 가능 여부
	DepositDesc          string `json:"depositDesc"`          // 입금 불가 사유
	WithdrawDesc         string `json:"withdrawDesc"`         // 출금 불가 사유
	Busy                 bool   `json:"busy"`                 // 네트워크 혼잡 여부
	MinConfirm           int    `json:"minConfirm"`           // 입금 확정 컨펌 수
	EstimatedArrivalTime int    `json:"estimatedArrivalTime"` // 예상 소요 시간 (분)
}

// ListWalletStatuses 는 자산/네트워크별 입출금 가능 상태를 조회합니다.
func (c *Client) ListWalletStatuses(ctx context.Context) ([]WalletStatus, error) {
	coins, err := c.ListCoins(ctx)
	if err != nil {
		return nil, err
	}

	statuses := make([]WalletStatus, 0, len(coins))
	for _, coin := range coins {
		for _, network := range coin.NetworkList {
			statuses = append(statuses, WalletStatus{
				Coin:                 coin.Coin,
				Network:              network.Network,
				DepositEnable:        network.DepositEnable,
				WithdrawEnable:       network.WithdrawEnable,
				DepositDesc:          network.DepositDesc,
				WithdrawDesc:         network.WithdrawDesc,
				Busy:                 network.Busy,
				MinConfirm:           network.MinConfirm,
				EstimatedArrivalTime: network.EstimatedArrivalTime,
			})
		}
	}

	return statuses, nil
}

// GetDepositChanceRequest 는 자산 단위 입금 가능 정보 조회 요청입니다.
type GetDepositChanceRequest struct {
	Coin    string `json:"coin"`    // 자산 코드 (필수)
	Network string `json:"network"` // 네트워크 (선택, 생략 시 모든 네트워크)
}

// AvailableDepositInformationResponse 는 자산 단위 입금 가능 정보입니다.
// Upbit 의 AvailableDepositInformationResponse 에 대응합니다.
type AvailableDepositInformationResponse struct {
	Coin              string        `json:"coin"`              // 자산 코드
	IsDepositPossible bool          `json:"isDepositPossible"` // 입금 가능 여부
	Networks          []NetworkInfo `json:"networks"`          // 네트워크별 상세
}

// GetDepositChance 는 자산의 입금 가능 정보를 조회합니다. (GET /sapi/v1/capital/config/getall)
// 자산이 없거나, Network 를 지정했는데 그 네트워크가 없으면 ErrNotFound 를 반환합니다.
func (c *Client) GetDepositChance(ctx context.Context, req *GetDepositChanceRequest) (*AvailableDepositInformationResponse, error) {
	if req == nil || req.Coin == "" {
		return nil, errMissing("coin")
	}

	coins, err := c.ListCoins(ctx)
	if err != nil {
		return nil, err
	}

	for _, coin := range coins {
		if coin.Coin != req.Coin {
			continue
		}

		res := &AvailableDepositInformationResponse{Coin: coin.Coin}
		for _, network := range coin.NetworkList {
			if req.Network != "" && network.Network != req.Network {
				continue
			}
			res.Networks = append(res.Networks, network)
			if network.DepositEnable {
				res.IsDepositPossible = true
			}
		}

		// 네트워크를 지정했는데 그 네트워크가 없으면 "입금 불가"가 아니라 "그런 네트워크 없음"입니다.
		if req.Network != "" && len(res.Networks) == 0 {
			return nil, errNotFoundf("자산 %s 에 네트워크 %s 가 없습니다", req.Coin, req.Network)
		}

		return res, nil
	}

	return nil, errNotFoundf("지원하지 않는 자산입니다 (coin=%s)", req.Coin)
}

// DepositAddress 는 입금 주소입니다. (GET /sapi/v1/capital/deposit/address)
type DepositAddress struct {
	Address string `json:"address"` // 입금 주소
	Coin    string `json:"coin"`    // 자산 코드
	Tag     string `json:"tag"`     // 2차 주소(태그/메모)
	URL     string `json:"url"`     // 블록 익스플로러 URL
}

// GetDepositAddressRequest 는 입금 주소 조회 요청입니다.
type GetDepositAddressRequest struct {
	Coin    string `json:"coin"`    // 자산 코드 (필수)
	Network string `json:"network"` // 네트워크 (필수)
}

// GetDepositAddress 는 자산/네트워크별 입금 주소를 조회합니다. (GET /sapi/v1/capital/deposit/address)
// 요청 가중치(IP): 10.
func (c *Client) GetDepositAddress(ctx context.Context, req *GetDepositAddressRequest) (*DepositAddress, error) {
	if req == nil || req.Coin == "" {
		return nil, errMissing("coin")
	}
	if req.Network == "" {
		return nil, errMissing("network")
	}

	var address DepositAddress
	if err := c.DoQuery(ctx, http.MethodGet, true, "/sapi/v1/capital/deposit/address", map[string]any{
		"coin":    req.Coin,
		"network": req.Network,
	}, &address); err != nil {
		return nil, err
	}

	return &address, nil
}

// ListDepositAddressesRequest 는 입금 주소 목록 조회 요청입니다.
type ListDepositAddressesRequest struct {
	Coin    string `json:"coin"`    // 자산 코드 (선택)
	Network string `json:"network"` // 네트워크 (선택)
}

// ListDepositAddresses 는 입금 주소 목록을 조회합니다. (GET /sapi/v1/capital/deposit/address/list)
// 요청 가중치(IP): 10.
func (c *Client) ListDepositAddresses(ctx context.Context, req *ListDepositAddressesRequest) ([]DepositAddress, error) {
	query := map[string]any{}
	if req != nil {
		if req.Coin != "" {
			query["coin"] = req.Coin
		}
		if req.Network != "" {
			query["network"] = req.Network
		}
	}

	var addresses []DepositAddress
	if err := c.DoQuery(ctx, http.MethodGet, true, "/sapi/v1/capital/deposit/address/list", query, &addresses); err != nil {
		return nil, err
	}

	return addresses, nil
}

// Deposit 은 입금 내역입니다. (GET /sapi/v1/capital/deposit/hisrec)
type Deposit struct {
	ID            string `json:"id"`            // 입금 ID
	Amount        string `json:"amount"`        // 입금 수량
	Coin          string `json:"coin"`          // 자산 코드
	Network       string `json:"network"`       // 네트워크
	Status        int    `json:"status"`        // 상태 코드 (0: 대기, 1: 성공, 6: 크레딧 처리 등)
	Address       string `json:"address"`       // 입금 주소
	AddressTag    string `json:"addressTag"`    // 2차 주소(태그/메모)
	TxID          string `json:"txId"`          // 트랜잭션 ID
	InsertTime    int64  `json:"insertTime"`    // 요청 시각 (ms)
	CompleteTime  int64  `json:"completeTime"`  // 완료 시각 (ms)
	TransferType  int    `json:"transferType"`  // 0: 외부 입금, 1: 내부 이체
	ConfirmTimes  string `json:"confirmTimes"`  // 컨펌 진행 상황
	UnlockConfirm int    `json:"unlockConfirm"` // 잠금 해제 컨펌 수
	WalletType    int    `json:"walletType"`    // 1: 펀딩 지갑, 0: 현물 지갑
}

// ListDepositsRequest 는 입금 내역 조회 요청입니다.
type ListDepositsRequest struct {
	Coin          string `json:"coin"`          // 자산 코드 (선택)
	Status        int    `json:"status"`        // 상태 코드 (선택)
	StartTime     int64  `json:"startTime"`     // 조회 시작 시각 (ms)
	EndTime       int64  `json:"endTime"`       // 조회 종료 시각 (ms)
	Offset        int    `json:"offset"`        // 페이지 오프셋
	Limit         int    `json:"limit"`         // 개수 (기본 1000)
	TxID          string `json:"txId"`          // 트랜잭션 ID
	IncludeSource bool   `json:"includeSource"` // 소스 정보 포함 여부
}

// ListDeposits 는 입금 내역을 조회합니다. (GET /sapi/v1/capital/deposit/hisrec)
// 요청 가중치(IP): 1.
func (c *Client) ListDeposits(ctx context.Context, req *ListDepositsRequest) ([]Deposit, error) {
	query := map[string]any{}
	if req != nil {
		if req.Coin != "" {
			query["coin"] = req.Coin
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
		if req.TxID != "" {
			query["txId"] = req.TxID
		}
		if req.IncludeSource {
			query["includeSource"] = true
		}
	}

	var deposits []Deposit
	if err := c.DoQuery(ctx, http.MethodGet, true, "/sapi/v1/capital/deposit/hisrec", query, &deposits); err != nil {
		return nil, err
	}

	return deposits, nil
}

// GetDeposit 는 단일 입금 내역을 조회합니다.
// Binance 에는 UUID 단위 조회 엔드포인트가 없어, ListDeposits 결과에서
// txId 우선, 없으면 최신 1건을 반환합니다. 결과가 0건이면 ErrNotFound 를 반환합니다.
type GetDepositRequest struct {
	Coin  string `json:"coin"`  // 자산 코드
	TxID  string `json:"txId"`  // 트랜잭션 ID (선택)
	Limit int    `json:"limit"` // 조회 개수 상한 (기본 100)
}

// GetDeposit 는 입금 내역 1건을 조회합니다.
func (c *Client) GetDeposit(ctx context.Context, req *GetDepositRequest) (*Deposit, error) {
	if req == nil || req.Coin == "" {
		return nil, errMissing("coin")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}

	deposits, err := c.ListDeposits(ctx, &ListDepositsRequest{
		Coin:  req.Coin,
		TxID:  req.TxID,
		Limit: limit,
	})
	if err != nil {
		return nil, err
	}
	if len(deposits) == 0 {
		return nil, errNotFoundf("입금 내역이 없습니다 (coin=%s, txId=%s)", req.Coin, req.TxID)
	}

	// txId 를 지정했다면 서버가 필터링해 주더라도 응답 순서를 신뢰하지 않고 직접 확인합니다.
	// (SAPI 입금 엔드포인트는 공개 문서에 없어 정렬 규약을 보장할 수 없습니다.)
	if req.TxID != "" {
		for i := range deposits {
			if deposits[i].TxID == req.TxID {
				return &deposits[i], nil
			}
		}
		return nil, errNotFoundf("해당 txId 의 입금 내역이 없습니다 (coin=%s, txId=%s)", req.Coin, req.TxID)
	}

	return &deposits[0], nil
}
