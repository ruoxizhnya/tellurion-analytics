// Package repoguard 是本仓的**仓内护栏**包：只放静态检查与验收门禁，不放生产逻辑。
//
// 当前只有一条：`TestV2Evidence`（W1-00 证据门禁，见 evidence_test.go）——
// 让 `[R]` 类验收真正可失败，而不是在用例不存在时以「无匹配用例」exit 0 空跑变绿。
//
// 为什么本包只有一个 doc.go（没有生产代码）也要存在：门禁的判据要跑 `go test`，
// 而 `go test ./internal/repoguard` 只有在包存在时才有效；把门禁塞进业务包会让
// 「接口改坏」与「证据缺失」两种失败混在一起，定位成本高。
package repoguard
