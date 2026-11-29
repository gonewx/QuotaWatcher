package provider

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"quotawatcher/internal/model"
)

// Colab 是 Google Colab CLI 提供商：运行 `colab usage`，读取计算单元余额、消耗速率与当前分配的运行时数量。
// colab 的 OAuth 令牌存放在系统 keyring 中、与目录无关，因此只支持默认目录。
type Colab struct{}

func (Colab) ID() string         { return "colab-cli" }
func (Colab) Name() string       { return "Colab CLI" }
func (Colab) ShortName() string  { return "Colab" }
func (Colab) Code() string       { return "CB" }
func (Colab) BinaryName() string { return "colab" }

// colab 写死使用 ~/.config/colab-cli（各平台相同，不看 XDG_CONFIG_HOME）。
func colabDefaultDir() string { return filepath.Join(home(), ".config", "colab-cli") }

func (Colab) DefaultDirs() []string {
	if d := colabDefaultDir(); isDir(d) {
		return []string{d}
	}
	return nil
}

func (Colab) ValidateDir(dir string) error {
	if !isDir(dir) {
		return fmt.Errorf("目录不存在：%s", dir)
	}
	if !sameDir(dir, colabDefaultDir()) {
		return errors.New("Colab CLI 的登录保存在系统钥匙串中、与目录无关，只支持默认位置 ~/.config/colab-cli")
	}
	return nil
}

// ReadAccount：colab 在本地不保存账号邮箱，卡片以实例名显示。
func (Colab) ReadAccount(string) (model.Account, error) { return model.Account{}, nil }

func (Colab) Command(_ string, baseEnv []string) (args, env []string) {
	return []string{"usage"}, append([]string(nil), baseEnv...)
}

// 未登录时 colab 在 stderr 打印授权链接，再从 stdin 读授权码。
var colabLoginMarker = []byte("To authorize colab-cli, visit this URL")

func (Colab) LoginRequired(stderr []byte) bool { return bytes.Contains(stderr, colabLoginMarker) }

var (
	colabBalanceRe = regexp.MustCompile(`(?m)^Current balance:\s*(-?[\d.]+)\s*compute units`)
	colabRateRe    = regexp.MustCompile(`(?m)^Usage rate:\s*(-?[\d.]+)\s*/hr`)
	colabCountRe   = regexp.MustCompile(`(?m)^Active assignments:\s*(\d+)`)
)

func colabNum(re *regexp.Regexp, s []byte) (float64, bool) {
	m := re.FindSubmatch(s)
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(string(m[1]), 64)
	return v, err == nil
}

// Parse 解析 `colab usage` 的三行纯文本输出；识别不到余额时返回原文。
func (Colab) Parse(stdout []byte, _ time.Time) (model.ParseResult, error) {
	var res model.ParseResult
	bal, ok := colabNum(colabBalanceRe, stdout)
	if !ok {
		res.RawFallback = truncate(string(stdout), 500)
		return res, nil
	}
	rate, _ := colabNum(colabRateRe, stdout)
	res.Windows = append(res.Windows, model.QuotaWindow{
		Key: "balance", Label: "余额", Type: model.TypeBalance, Value: bal, Unit: "CU", RatePerHour: rate,
		Hint: "计算单元（compute units）余额", Order: 0,
	})
	if n, ok := colabNum(colabCountRe, stdout); ok {
		res.Windows = append(res.Windows, model.QuotaWindow{
			Key: "assignments", Label: "运行时", Type: model.TypeCount, Value: n,
			Hint: "当前分配的运行时数量（Active assignments）", Order: 1,
		})
	}
	return res, nil
}
