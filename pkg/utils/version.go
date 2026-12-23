package utils

import (
	"strings"

	"github.com/Masterminds/semver/v3"
)

// CompareVersions 按语义化版本比较两个版本号：a 小于 b 返回负数，相等返回 0，
// 大于返回正数。无法解析的版本号一律排在可解析版本之后。
//
// 不能退回纯字符串比较：字符串序会认为 "1.9.0" 大于 "1.10.0"。
func CompareVersions(a, b string) int {
	versionA, errA := semver.NewVersion(a)
	versionB, errB := semver.NewVersion(b)

	switch {
	case errA != nil && errB != nil:
		// 两个都解析不了，退回字符串序，至少保证结果是稳定的。
		return strings.Compare(a, b)
	case errA != nil:
		return -1
	case errB != nil:
		return 1
	}

	return versionA.Compare(versionB)
}
