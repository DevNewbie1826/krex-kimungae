package binance

import (
	"errors"
	"fmt"
)

// errMissing 은 필수 파라미터 누락 에러를 만듭니다.
func errMissing(name string) error {
	return fmt.Errorf("%s 파라미터는 필수입니다", name)
}

// errMissingOneOf 는 둘 중 하나가 필수인 파라미터 누락 에러를 만듭니다.
func errMissingOneOf(a, b string) error {
	return fmt.Errorf("%s 또는 %s 파라미터 중 하나는 필수입니다", a, b)
}

// errOrderbookEntry 는 호가 배열 형식이 [가격, 잔량] 이 아닐 때 반환됩니다.
var errOrderbookEntry = errors.New("호가 항목은 [가격, 잔량] 2원소 배열이어야 합니다")

// ErrNotFound 는 조회 결과가 0건일 때 반환됩니다.
// Upbit/Bithumb 클라이언트와 달리 Binance 파생 조회(GetDeposit, GetWithdrawal)는
// (nil, nil) 을 돌려주면 호출 측이 nil 역참조로 죽으므로 명시적 센티널을 씁니다.
var ErrNotFound = errors.New("조회 결과가 없습니다")

// errNotFoundf 는 대상 정보를 담은 ErrNotFound 를 만듭니다. (errors.Is(err, ErrNotFound) 로 판별)
func errNotFoundf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrNotFound, fmt.Sprintf(format, args...))
}

// errExclusive 는 함께 쓸 수 없는 파라미터가 동시에 지정됐을 때 반환됩니다.
// Binance 는 이 조합을 -1128/-1106 로 거부하므로, 요청을 보내기 전에 알려줍니다.
func errExclusive(a, b string) error {
	return fmt.Errorf("%s 와 %s 는 함께 사용할 수 없습니다", a, b)
}
