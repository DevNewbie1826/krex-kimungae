package main

import (
	"fmt"
	"time"
)

// 테스트 결과 추적
type TestResult struct {
	Total   int
	Passed  int
	Failed  int
	Skipped int
}

var result = TestResult{}

func testAPI(name string, fn func() error) {
	result.Total++
	fmt.Printf("   [%d] %s... ", result.Total, name)
	start := time.Now()

	err := fn()
	elapsed := time.Since(start)

	if err != nil {
		result.Failed++
		fmt.Printf("      ❌ 실패 (%v) [%v]\n", err, elapsed)
	} else {
		result.Passed++
		fmt.Printf("      ✅ 완료 [%v]\n", elapsed)
	}
}

func skipAPI(name, reason string) {
	result.Total++
	result.Skipped++
	fmt.Printf("   [%d] %s... ⏭️  스킵 (%s)\n", result.Total, name, reason)
}
