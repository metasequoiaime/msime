package voice

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Ports of the 14 tests of crates/client-providers/src/voice/numbers.rs.

func voiceNumbersBecomes(t *testing.T, said, written string) {
	t.Helper()
	if got := ConvertNumbers(said); got != written {
		t.Errorf("ConvertNumbers(%q) = %q, want %q", said, got, written)
	}
}

func voiceNumbersStays(t *testing.T, said string) {
	t.Helper()
	voiceNumbersBecomes(t, said, said)
}

// voiceNumbersValue returns the cardinal value of said, or -1 when it does not read as a number.
func voiceNumbersValue(said string) int64 {
	value, ok := numbersCardinalValue([]rune(said))
	if !ok {
		return -1
	}
	return int64(value)
}

func voiceNumbersExpectValue(t *testing.T, said string, want int64) {
	t.Helper()
	if got := voiceNumbersValue(said); got != want {
		t.Errorf("value(%q) = %d, want %d", said, got, want)
	}
}

func TestVoiceNumbersOnlyTransducerModelsTakeRuleBasedNumbers(t *testing.T) {
	for kind, want := range map[string]bool{
		"online_transducer":   true,
		"offline_transducer":  true,
		"offline_sense_voice": false,
		"offline_funasr_nano": false,
		"":                    false,
	} {
		if got := NumbersApplyToKind(kind); got != want {
			t.Errorf("NumbersApplyToKind(%q) = %v, want %v", kind, got, want)
		}
	}
}

func TestVoiceNumbersReadsWholeNumbers(t *testing.T) {
	voiceNumbersExpectValue(t, "零", 0)
	voiceNumbersExpectValue(t, "十", 10)
	voiceNumbersExpectValue(t, "三百二十", 320)
	voiceNumbersExpectValue(t, "一千零八", 1008)
	voiceNumbersExpectValue(t, "三千五", 3500)
	voiceNumbersExpectValue(t, "两万五", 25_000)
	voiceNumbersExpectValue(t, "十二万零三百", 120_300)
	voiceNumbersExpectValue(t, "一千四百万", 14_000_000)
	voiceNumbersExpectValue(t, "三亿五千万", 350_000_000)
	for _, nonsense := range []string{"万一", "千万", "三四", "十十", "百", "一千零", "零零五", "九亿亿"} {
		voiceNumbersExpectValue(t, nonsense, -1)
	}
}

// The Rust test runs these inputs on a thread with a 1 MiB stack in a child process, because a stack overflow aborts the process. Goroutine stacks grow on demand and the recursion is at most three levels deep (numbersCardinalValue), so the Go port runs the same inputs directly.
func TestVoiceNumbersRepeatedLargeUnitsFitASmallStack(t *testing.T) {
	for _, unit := range []string{"一万", "一亿"} {
		said := strings.Repeat(unit, 5_000)
		if got := ConvertNumbers(said); got != said {
			t.Errorf("repeated %s changed (%d characters)", unit, utf8.RuneCountInString(got))
		}
	}
	if got := ConvertNumbers(strings.Repeat("一", 10_000)); got != strings.Repeat("1", 10_000) {
		t.Errorf("long digit run converted to %d characters", utf8.RuneCountInString(got))
	}
	invalid := strings.Repeat("一千", 5_000)
	if got := ConvertNumbers(invalid); got != invalid {
		t.Errorf("repeated 一千 changed (%d characters)", utf8.RuneCountInString(got))
	}
}

func TestVoiceNumbersLargeUnitsKeepValidSectionsAndRejectRepetition(t *testing.T) {
	voiceNumbersExpectValue(t, "一万亿", 1_000_000_000_000)
	voiceNumbersExpectValue(t, "一万亿一万", 1_000_000_010_000)
	voiceNumbersExpectValue(t, "一亿零三万零五", 100_030_005)
	for _, said := range []string{"一万一万", "一亿一亿", "一亿零一亿", "一万零一万"} {
		voiceNumbersExpectValue(t, said, -1)
		voiceNumbersStays(t, said)
	}
	voiceNumbersStays(t, "一万一万月三号")
	voiceNumbersStays(t, "一亿一亿点五元")
	voiceNumbersStays(t, "百分之一万一万")
}

func TestVoiceNumbersYearsAndDates(t *testing.T) {
	voiceNumbersBecomes(t, "我二零二四年毕业", "我2024年毕业")
	voiceNumbersBecomes(t, "九八年那场洪水", "98年那场洪水")
	voiceNumbersBecomes(t, "八零后的父母", "80后的父母")
	voiceNumbersBecomes(t, "九零年代的歌", "90年代的歌")
	voiceNumbersBecomes(t, "十月一日放假", "10月1日放假")
	voiceNumbersBecomes(t, "三月十五号见", "3月15号见")
	for _, said := range []string{"三年级的学生", "五月天的演唱会", "过一两年再说", "两三年前", "三四年前的事", "七八年没见"} {
		voiceNumbersStays(t, said)
	}
}

func TestVoiceNumbersClockTimes(t *testing.T) {
	voiceNumbersBecomes(t, "上午十点半开会", "上午10点半开会")
	voiceNumbersBecomes(t, "晚上八点见", "晚上8点见")
	voiceNumbersBecomes(t, "两点十五分出发", "2点15分出发")
	voiceNumbersBecomes(t, "九点零五分到站", "9点05分到站")
	voiceNumbersBecomes(t, "下午一点半到", "下午1点半到")
	voiceNumbersBecomes(t, "十二点整吃饭", "12点整吃饭")
	for _, said := range []string{"有一点累", "一点一点来", "这一点很重要", "一点半信半疑", "等五分钟", "这一点十分重要", "这两点十分关键"} {
		voiceNumbersStays(t, said)
	}
	voiceNumbersBecomes(t, "晚上八点十分到", "晚上8点10分到")
}

func TestVoiceNumbersPercentagesAndDecimals(t *testing.T) {
	voiceNumbersBecomes(t, "涨了百分之十二", "涨了12%")
	voiceNumbersBecomes(t, "利率百分之三点五", "利率3.5%")
	voiceNumbersBecomes(t, "零点五公斤", "0.5公斤")
	voiceNumbersBecomes(t, "售价九点九元", "售价9.9元")
	voiceNumbersBecomes(t, "营收三点五亿", "营收3.5亿")
	for _, said := range []string{"百分之百确定", "百分之二十几", "百分之三四十"} {
		voiceNumbersStays(t, said)
	}
}

func TestVoiceNumbersApproximatePercentagesKeepTheirWholeExpression(t *testing.T) {
	for _, said := range []string{
		"利率百分之三点几",
		"利率百分之二十点几",
		"涨幅百分之三点多",
		"涨幅百分之三点五多",
		"涨幅百分之二十多",
		"涨幅百分之二十来",
		"涨幅百分之一二三点几",
	} {
		voiceNumbersStays(t, said)
	}
	voiceNumbersBecomes(t, "约百分之三点几，精确值百分之三点五", "约百分之三点几，精确值3.5%")
}

func TestVoiceNumbersAPercentageRequiresACompleteDecimalFraction(t *testing.T) {
	for _, said := range []string{"百分之三点", "百分之二十点", "百分之零点", "百分之三点五十", "百分之二十点五百"} {
		voiceNumbersStays(t, said)
	}
}

func TestVoiceNumbersAnInvalidPercentageIsNotPartlyNormalized(t *testing.T) {
	for _, said := range []string{"百分之一二三", "百分之一二三点五"} {
		voiceNumbersStays(t, said)
	}
}

func TestVoiceNumbersAmountsAndCounts(t *testing.T) {
	voiceNumbersBecomes(t, "一共三百二十块", "一共320块")
	voiceNumbersBecomes(t, "人口一千四百万", "人口1400万")
	voiceNumbersBecomes(t, "预算两万五", "预算25000")
	voiceNumbersBecomes(t, "月薪三千五", "月薪3500")
	voiceNumbersBecomes(t, "第十二届", "第12届")
	voiceNumbersBecomes(t, "十个苹果", "10个苹果")
	voiceNumbersBecomes(t, "第十名", "第10名")
	voiceNumbersBecomes(t, "十五个人", "15个人")
	voiceNumbersBecomes(t, "第十一届", "第11届")
	voiceNumbersStays(t, "十一放假")
	voiceNumbersStays(t, "十一长假去哪")
	voiceNumbersBecomes(t, "等了二十分钟", "等了20分钟")
	voiceNumbersBecomes(t, "电话一三八零零", "电话13800")
	voiceNumbersBecomes(t, "二百五十块", "250块")
	voiceNumbersBecomes(t, "二百五十万", "250万")
}

func TestVoiceNumbersWordsThatAreNotAmounts(t *testing.T) {
	for _, word := range []string{
		"一个人",
		"三四个",
		"十分好看",
		"万一下雨",
		"千万别去",
		"几十个",
		"二十几岁",
		"十来个人",
		"一五一十",
		"三三两两",
		"七七八八",
		"一一说明",
		"十全十美",
		"二百五",
		"五十步笑百步",
		"三十而立",
		"成千上万",
		"第三点",
		"两人",
	} {
		voiceNumbersStays(t, word)
	}
}

func TestVoiceNumbersIdiomsEndingInWordsStayIntactBeforeAnotherNumber(t *testing.T) {
	voiceNumbersStays(t, "三十而立四十不惑")
	voiceNumbersBecomes(t, "十万火急十分钟内出发", "十万火急10分钟内出发")
	for _, idiom := range numbersKeepAsWritten {
		if !numbersIsNumeral(numbersLastRune(idiom)) {
			voiceNumbersBecomes(t, idiom+"二十分钟", idiom+"20分钟")
		}
	}
}

func TestVoiceNumbersLeavesOtherTextAlone(t *testing.T) {
	voiceNumbersBecomes(t, "下午三点十分 meeting，room 3", "下午3点10分 meeting，room 3")
	voiceNumbersStays(t, "昨天是 Monday，today is 礼拜二。")
	voiceNumbersStays(t, "九亿亿")
	voiceNumbersStays(t, "零")
	voiceNumbersBecomes(t, "凌晨零点出发", "凌晨0点出发")
	voiceNumbersStays(t, "")
}
