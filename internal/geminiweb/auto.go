package geminiweb

import (
	"os"
	"strings"

	"github.com/MoeForge/moego/regexp"
)

// Only accept short, standalone questions. Reject arbitrary suffixes and pasted material.
var (
	publicQuestion = regexp.MustCompile(`(?i)^(?:(?:請問|請|幫我|請幫我)?(?:什麼是|甚麼是|搜尋|搜索|查詢|查一下|查|研究|介紹|解釋|查找|爬文)[ ]*[\p{Han}a-z0-9 ]{2,48}|` +
		`[\p{Han}a-z0-9 ]{2,36}(?:是什麼|是甚麼|是什麼意思|有什麼差別|最新消息|最新新聞|近期新聞|近況|最近一次財報|最新財報|今年財報|今日新聞|最新利率|利率決議)|` +
		`(?:what is|what are|search for|look up|latest news on|explain) [a-z0-9 ]{2,55})[?？。]?$`)
	earnings = regexp.MustCompile(`(?i)^(?:請|幫我|請幫我)?(?:查詢|查|研究|分析)?[\p{Han}a-z0-9 ]{2,24}(?:最近一次|最新|上季|本季)?財報[，, ]+(?:預估|評估|估算|分析)(?:今年|明年|全年)? *eps[?？。]?$`)
	excluded = regexp.MustCompile(`(?i)(我|你|他|她|它|這|那|此|剛|上述|上面|之前|前面|前文|` +
		`附件|檔案|文件|截圖|圖片|對話|接續|繼續|同樣|再幫|` +
		`地址|手機|工號|薪資|員工|鑰匙|授權碼|驗證碼|代號|私人|內部|機密|保密|客戶|同事|公司內|帳|賬|登入|個資|住址|姓名|電話|信箱|密碼|密鑰|金鑰|憑證|病歷|身分|身份|持股|成本價|庫存|部位|投資組合|餘額|` +
		`本機|專案|伺服器|網站後台|分支|資料庫|倉庫|目錄|路徑|程式|指令|工具|瀏覽器|設定|` +
		`規劃|計畫|計劃|審查|審核|開發|測試|修改|更新|修復|執行|安裝|部署|除錯|重構|整理|摘要|` +
		`然後|並且|順便|再查|上次|剛才|相關內容|不要|不用|別用|不准|禁止|` +
		`[0-9]{5}|[a-z]{16}|token|secret|credential|address|phone|email|salary|password|cookie|key|private|account|login|internal|` +
		`localhost|local|project|repo|file|code|git|proxy|api|mcp|chrome|tradingview|plugin|agent|terminal|shell|review|plan|reasoning|effort|` +
		`astra|opus|neon|terra|hydrogen|claude|gemini|gpt|t3|` +
		`\b(?:my|our|your|this|that|these|those|previous|above|it|his|her|me|and|then|low|medium|high|xhigh)\b)`)
)

func planMode(s string) bool {
	return strings.Contains(s, "<collaboration_mode>") && (strings.Contains(s, "# Plan Mode") || strings.Contains(s, "Collaboration Mode: Plan"))
}

func automatic(req request, text string) bool {
	if os.Getenv("CLIPROXY_GW_AUTO") == "0" || req.Previous != "" || len(text) > 240 {
		return false
	}
	// Codex sends medium even when no effort was selected.
	if effort := req.Reasoning.Effort; effort != "" && effort != "medium" {
		return false
	}
	if choice := string(req.ToolChoice); choice != "" && choice != `"auto"` {
		return false
	}
	s := strings.TrimSpace(text)
	subject := strings.TrimPrefix(s, "請幫我")
	if subject == s {
		subject = strings.TrimPrefix(s, "幫我")
	}
	return (publicQuestion.MatchString(s) || earnings.MatchString(s)) && !excluded.MatchString(subject) && !sensitive.MatchString(s)
}
