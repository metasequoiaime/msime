package feedback

import (
	"net/url"
	"unicode/utf16"
)

// MaxURLLength bounds the whole issue URL a host opens (use-external-url.ts externalUrlMaxLength).
const MaxURLLength = 4096

// MaxDetail is the most characters the report's description takes (feedback-report-fields.tsx).
const MaxDetail = 4000

// MaxSubmission is the most UTF-16 units the feedback service accepts in a report (feedback-contracts.ts feedbackMaxText, Android FeedbackApi.MAX_TEXT).
const MaxSubmission = 500

// Report is the problem report a user copies or submits (use-feedback-report.ts).
func Report(kind, detail, diagnostics string) string {
	return "### 类型\n" + kind + "\n\n### 描述\n" + detail + "\n\n### 环境\n" + diagnostics + "\n"
}

// IssueURL is the GitHub new-issue URL with title and report prefilled. The report is cut by code points, never inside a percent escape or a surrogate pair, to the longest prefix whose whole URL fits MaxURLLength.
func IssueURL(issues, title, report string) string {
	characters := []rune(report)
	urlFor := func(n int) string {
		return issues + "/new?title=" + url.QueryEscape(title) + "&body=" + url.QueryEscape(string(characters[:n]))
	}
	low, high := 0, len(characters)
	for low < high {
		middle := (low + high + 1) / 2
		if len(urlFor(middle)) <= MaxURLLength {
			low = middle
		} else {
			high = middle - 1
		}
	}
	return urlFor(low)
}

// UTF16Length is the text's length as a JavaScript string counts it, which is what the service limits.
func UTF16Length(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}
