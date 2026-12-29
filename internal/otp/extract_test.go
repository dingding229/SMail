package otp

import (
	"strings"
	"testing"
	"time"
)

func TestExtractVectors(t *testing.T) {
	when := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, subject, text, code string
		minutes                   int
	}{
		{"QQ", "【腾讯 QQ】登录验证码：482913", "请输入验证码，5 分钟内有效。", "482913", 5},
		{"腾讯云", "腾讯云登录验证通知", "您的动态密码为 731624，10分钟内有效。", "731624", 10},
		{"Google", "G-123456 is your Google verification code", "", "G-123456", 10},
		{"Microsoft", "Microsoft account security code", "Security code: 8457931. Do not share it.", "8457931", 10},
		{"Apple", "Your Apple Account verification code", "Verification code: 358901. Enter it to continue.", "358901", 10},
		{"GitHub", "GitHub sign-in code", "Your sign-in code is 591240. It expires in 15 minutes.", "591240", 15},
		{"银行", "网银交易认证码", "本次交易金额￥1,250.00，认证码：541837，请勿泄露。", "541837", 10},
		{"动态码", "您的动态码为 246813", "", "246813", 10},
		{"校验码", "校验码 31415926", "", "31415926", 10},
		{"确认码", "请使用 608132 确认码", "", "608132", 10},
		{"安全码", "安全码：9842", "", "9842", 10},
		{"登录码", "登录码 A2B3C4", "", "A2B3C4", 10},
		{"分组数字", "OTP: 482-913", "", "482-913", 10},
		{"分组英数", "Verification Code: 23AB-F678", "", "23AB-F678", 10},
		{"passcode", "PaSsCoDe: 654321", "", "654321", 10},
		{"PIN", "Your PIN is 4907", "", "4907", 10},
		{"confirmation", "Confirmation code: 764320", "This is valid for 2 minutes.", "764320", 2},
		{"login", "Login code: 677310", "Expires in 125 minutes.", "677310", 60},
		{"one-time", "Your one-time code is 132546", "", "132546", 10},
		{"your code", "Your code: AB123C", "", "AB123C", 10},
		{"中英分字段", "Your verification code", "525936", "525936", 10},
		{"最近优先", "验证码：876432，请将其与下方流水号区别。", "交易号 857183", "876432", 10},
		{"同码双现", "验证码: 482913", "验证码: 482913", "482913", 10},
		{"句号阻断", "OTP。654321", "", "", 0},
		{"Outlook 授权", "这是你的验证通知", "Microsoft security code: 738124", "738124", 10},
		{"GitHub 一次性密码", "GitHub ONE-TIME PASSWORD: 74F631", "", "74F631", 10},
		{"银行借记提示", "网银交易提醒", "安全码 475826，有效期为 3分钟内有效。", "475826", 3},
		{"Steam 登录", "Your login code: DG847B", "Use within this session", "DG847B", 10},
		{"远距离拒绝", "OTP" + strings.Repeat("。", 61) + "654321", "", "", 0},
		{"年份", "验证码 2026", "", "", 0},
		{"年份 1997", "OTP: 1997", "", "", 0},
		{"年", "验证码于 2142 年更新", "", "", 0},
		{"日后", "验证码在第 0167日被取消", "", "", 0},
		{"年月日", "OTP 2142-11-26", "", "", 0},
		{"斜线日期", "验证码 2026/11/26", "", "", 0},
		{"手机号", "验证码 13800138000", "", "", 0},
		{"分段手机号", "OTP 138-0013-8000", "", "", 0},
		{"货币符号", "安全码扣款 ¥4500", "", "", 0},
		{"金额单位", "验证码扣款 562300 元", "", "", 0},
		{"美元", "security code payment $465000", "", "", 0},
		{"小数", "PIN 金额 4567.89", "", "", 0},
		{"千分位", "OTP 3456,789 元", "", "", 0},
		{"时间", "验证码 12:30", "", "", 0},
		{"订单", "验证码查询：订单号 490872", "", "", 0},
		{"invoice", "security code notice – invoice 779883", "", "", 0},
		{"tracking", "OTP notice tracking 849360", "", "", 0},
		{"邮编", "动态码通知 邮编 300112", "", "", 0},
		{"zip", "PIN notice: zip code 94103", "", "", 0},
		{"URL", "verification code: https://example.test/code/482913", "", "", 0},
		{"URL 参数", "验证码 https://example.test/?v=G-123456", "", "", 0},
		{"邮箱", "OTP: alice+439821@fixture.test", "", "", 0},
		{"无关键词", "订单通知 AB3821", "", "", 0},
		{"小写候选", "verification code ax2109", "", "", 0},
		{"没有数字", "verification code JKLMNO", "", "", 0},
		{"长度过短", "verification code Z-3829", "", "", 0},
		{"长度过长", "OTP 954731290", "", "", 0},
		{"多个连字符", "验证码 42-28-82", "", "", 0},
		{"前后等距优先关键词之后", "482913 验证码 316275", "", "316275", 10},
		{"只给有效期", "验证码", "valid for 4620 minutes", "", 0},
		{"限定 4KB", "普通通知", strings.Repeat("x", 4096) + "验证码 482913", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ExtractParts(tc.subject, tc.text, "", when)
			if tc.code == "" {
				if ok || got != nil {
					t.Fatal("应拒绝无关或歧义候选")
				}
				return
			}
			if !ok || got.Confidence < .56 || got.Confidence > 1 || got.Code != tc.code || !got.ExpiresAt.Equal(when.Add(time.Duration(tc.minutes)*time.Minute)) {
				t.Fatal("验证码格式、匹配或有效期不正确")
			}
		})
	}
}

func TestExtractPartsV2(t *testing.T) {
	for _, v := range []struct{ name, subject, text, html, want string }{
		{"ChatGPT 登录仅 HTML", "你的临时 ChatGPT 登录代码", "", `<p>输入此临时验证码以继续：</p><div><b>492637</b></div>`, "492637"},
		{"HTML 第二来源", "登录通知", "设备验证通知", `<p>你的验证码：</p><div>492637</div>`, "492637"},
		{"仅主题", "你的新登录代码：845739", "", "", "845739"},
		{"短信取件", "快递提醒", "【快递】取件码：8845，请前往柜台。", "", "8845"},
		{"日语", "ログイン通知", "認証コードは 524690 です。", "", "524690"},
		{"韩国", "로그인 안내", "인증번호: 349286", "", "349286"},
		{"2FA", "安全提醒", "2FA code: 644321", "", "644321"},
		{"一行间隔", "设备验证", "验证码：\n\n926351", "", "926351"},
		{"HTML 连续三次换行", "设备验证", "", `<p>验证码：<br><br><br>926351</p>`, "926351"},
		{"HTML 连续四次换行", "设备验证", "", `<p>验证码：<br><br><br><br>926351</p>`, ""},
		{"两行间隔", "设备验证", "验证码：\n\n\n926351", "", "926351"},
		{"三行以上", "设备验证", "验证码：\n\n\n\n926351", "", ""},
		{"缺少冒号", "设备验证", "验证码\n926351", "", ""},
		{"另一行有标签", "设备验证", "验证码：\n记录 926351", "", ""},
		{"另一行有说明", "设备验证", "验证码：\n926351 请输入", "", ""},
		{"主题兜底", "你的临时登录代码", "请输入下面的数字\n529463\n然后继续", "", "529463"},
		{"主题兜底英数", "Your sign-in code", "输入下列内容\nA1B2", "", "A1B2"},
		{"主题兜底排除订单行", "Your sign-in code", "订单号：\n529463", "", ""},
		{"主题兜底多行不猜", "你的临时登录代码", "529463\n837620", "", ""},
		{"主题兜底重复行不猜", "你的临时登录代码", "529463\n529463", "", ""},
		{"两个 MIME 相同数字", "你的临时登录代码", "529463", `<p>529463</p>`, "529463"},
		{"排除紧凑日期", "验证码：20261127", "", "", ""},
		{"排除过期数字", "Login code expires after 873456", "", "", ""},
		{"排除 minutes", "OTP: 4857 minutes", "", "", ""},
		{"排除电话标签", "验证码：电话 4857382", "", "", ""},
		{"排除号码后标记", "验证码：4857382 电话号码", "", "", ""},
		{"排除英数运单", "验证码：运单号 AB394857", "", "", ""},
		{"忽略大于号", "验证码邮件", "> 验证码: 492637\n没有新码", "", ""},
		{"忽略英文回复", "验证码邮件", "Hello\nOn Fri, A wrote:\nVerification code: 492637", "", ""},
		{"忽略中文回复", "验证码邮件", "继续登录\n在周五阿明写道：\n验证码：492637", "", ""},
		{"忽略原始邮件", "验证码邮件", "继续登录\n-----原始邮件-----\n验证码：492637", "", ""},
		{"忽略 HTML 引用", "通知", "", `<blockquote><p>验证码：492637</p></blockquote>`, ""},
		{"忽略脚本和样式", "通知", "", `<style>.a{验证码：492637}</style><script>验证码：492637</script><p>通知</p>`, ""},
		{"同向同分不猜", "通知", "验证码：492637\n验证码：786531", "", ""},
	} {
		t.Run(v.name, func(t *testing.T) {
			got, ok := ExtractParts(v.subject, v.text, v.html, time.Now())
			if v.want == "" {
				if ok || got != nil {
					t.Fatal("未拒绝干扰项")
				}
				return
			}
			if !ok || got.Code != v.want || got.Confidence < .56 || got.Confidence > 1 {
				t.Fatal("结果与验证码或置信度约定不同")
			}
		})
	}
}
