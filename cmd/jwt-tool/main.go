// Package main provides the JWT utility CLI entrypoint.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/component/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
)

func main() {
	genCmd := flag.NewFlagSet("generate", flag.ExitOnError)
	genUID := genCmd.String("uid", "", "用户 ID (必填)")
	genUsername := genCmd.String("username", "", "用户名 (必填)")
	genDisplayName := genCmd.String("display-name", "", "显示名称")
	genSecret := genCmd.String("secret", "", "JWT 密钥 (必填，需与 gateway 配置一致)")
	genIssuer := genCmd.String("issuer", "bk-env-governance", "签发者")
	genAccessExpiry := genCmd.Duration("access-expiry", 2*time.Hour, "Access Token 有效期")
	genRefreshExpiry := genCmd.Duration("refresh-expiry", 168*time.Hour, "Refresh Token 有效期")
	genRefresh := genCmd.Bool("refresh", true, "是否同时生成 Refresh Token")

	verifyCmd := flag.NewFlagSet("verify", flag.ExitOnError)
	verifyToken := verifyCmd.String("token", "", "要验证的 Token (必填)")
	verifySecret := verifyCmd.String("secret", "", "JWT 密钥 (必填)")
	verifyIssuer := verifyCmd.String("issuer", "bk-env-governance", "签发者")

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "generate", "gen":
		if err := genCmd.Parse(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if *genUID == "" || *genUsername == "" || *genSecret == "" {
			fmt.Fprintln(os.Stderr, "错误: -uid, -username, -secret 为必填参数")
			genCmd.Usage()
			os.Exit(1)
		}
		runGenerate(
			*genUID,
			*genUsername,
			*genDisplayName,
			*genSecret,
			*genIssuer,
			*genAccessExpiry,
			*genRefreshExpiry,
			*genRefresh,
		)

	case "verify":
		if err := verifyCmd.Parse(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if *verifyToken == "" || *verifySecret == "" {
			fmt.Fprintln(os.Stderr, "错误: -token, -secret 为必填参数")
			verifyCmd.Usage()
			os.Exit(1)
		}
		runVerify(*verifyToken, *verifySecret, *verifyIssuer)

	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `JWT Token 工具 — 用于开发调试时签发和验证 JWT Token

用法:
jwt-tool generate [参数]    签发 Token
jwt-tool verify   [参数]    验证并解析 Token

示例:
# 为 admin 用户签发 token
jwt-tool generate -uid admin-001 -username admin -display-name "管理员" -secret my-secret

# 为 viewer 签发短期 token
jwt-tool generate -uid viewer-001 -username viewer -secret my-secret -access-expiry 10m

# 验证 token
jwt-tool verify -token eyJ... -secret my-secret

# 配合 curl 使用
TOKEN=$(jwt-tool generate -uid dev-001 -username dev -secret my-secret -refresh=false)
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/v1/spaces

运行 jwt-tool <子命令> -h 查看具体参数`)
}

func runGenerate(
	uid, username, displayName, secret, issuer string,
	accessExpiry, refreshExpiry time.Duration,
	withRefresh bool,
) {
	if displayName == "" {
		displayName = username
	}

	cfg := config.JWTConfig{
		Enabled:       true,
		SecretKey:     secret,
		Issuer:        issuer,
		AccessExpiry:  accessExpiry,
		RefreshExpiry: refreshExpiry,
	}

	user := &bklogin.UserInfo{
		BkUID:       uid,
		Username:    username,
		DisplayName: displayName,
	}

	accessToken, err := middleware.GenerateAccessToken(cfg, user)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成 Access Token 失败: %v\n", err)
		os.Exit(1)
	}

	if !withRefresh {
		fmt.Print(accessToken)
		return
	}

	refreshToken, err := middleware.GenerateRefreshToken(cfg, user)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成 Refresh Token 失败: %v\n", err)
		os.Exit(1)
	}

	output := map[string]interface{}{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
		"expires_in":    int(accessExpiry.Seconds()),
		"user": map[string]string{
			"uid":          uid,
			"username":     username,
			"display_name": displayName,
		},
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(output); err != nil {
		fmt.Fprintf(os.Stderr, "输出 JSON 失败: %v\n", err)
		os.Exit(1)
	}
}

func runVerify(tokenStr, secret, issuer string) {
	cfg := config.JWTConfig{
		Enabled:   true,
		SecretKey: secret,
		Issuer:    issuer,
	}

	claims, err := middleware.ValidateToken(cfg, tokenStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Token 验证失败: %v\n", err)
		os.Exit(1)
	}

	output := map[string]interface{}{
		"valid":        true,
		"user_id":      claims.Subject,
		"username":     claims.Username,
		"display_name": claims.DisplayName,
		"token_type":   claims.TokenType,
		"issuer":       claims.Issuer,
		"jti":          claims.ID,
		"issued_at":    claims.IssuedAt.Format(time.RFC3339),
		"expires_at":   claims.ExpiresAt.Format(time.RFC3339),
		"remaining":    time.Until(claims.ExpiresAt.Time).Round(time.Second).String(),
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(output); err != nil {
		fmt.Fprintf(os.Stderr, "输出 JSON 失败: %v\n", err)
		os.Exit(1)
	}
}
