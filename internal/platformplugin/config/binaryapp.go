package config

import (
	"fmt"
	"slices"
	"time"

	"github.com/spf13/viper"
)

// 二进制应用配置默认值。
const (
	defaultBinaryAppJOBAccount      = "root"
	defaultBinaryAppPollInterval    = 3 * time.Second
	defaultBinaryAppE2BConcurrency  = 20
	minBinaryAppPollInterval        = time.Second
	maxBinaryAppE2BConcurrencyLimit = 200
)

// 沙箱载体的执行通道。
const (
	// SandboxExecutorJOB 经蓝鲸 JOB（依赖沙箱交付时安装的 GSE Agent）
	SandboxExecutorJOB = "job"
	// SandboxExecutorE2B 经 E2B 协议直连沙箱内 envd
	SandboxExecutorE2B = "e2b"
)

var sandboxExecutors = []string{SandboxExecutorJOB, SandboxExecutorE2B}

// BinaryAppConfig 二进制应用插件配置。
type BinaryAppConfig struct {
	// SandboxExecutor 沙箱载体的执行通道：job（默认）或 e2b
	SandboxExecutor string `mapstructure:"sandbox_executor" yaml:"sandbox_executor"`
	// JOB cvm 载体及 sandbox_executor=job 时的沙箱载体经蓝鲸作业平台执行
	JOB BinaryAppJOBConfig `mapstructure:"job" yaml:"job"`
	// E2B sandbox_executor=e2b 时沙箱载体经 E2B 协议执行；接入地址与 API Key 在 sandbox.clusters[].e2b
	E2B BinaryAppE2BConfig `mapstructure:"e2b" yaml:"e2b"`
}

// BinaryAppJOBConfig JOB 通道配置。
type BinaryAppJOBConfig struct {
	// Account 执行账号，默认 root
	Account string `mapstructure:"account" yaml:"account"`
	// PollInterval 作业状态轮询间隔，默认 3s
	PollInterval time.Duration `mapstructure:"poll_interval" yaml:"poll_interval"`
	// WebURLTmpl 作业详情链接模板（可选），支持 {bk_biz_id} 与 {job_instance_id} 占位符
	WebURLTmpl string `mapstructure:"web_url_tmpl" yaml:"web_url_tmpl"`
	// UserToken 以发起人的 access_token（由 environment-server 托管）调用 JOB；关闭时只传 bk_username
	UserToken bool `mapstructure:"user_token" yaml:"user_token"`
}

// BinaryAppE2BConfig E2B 通道配置。
type BinaryAppE2BConfig struct {
	// Concurrency 单步骤并发操作的沙箱数，默认 20
	Concurrency int `mapstructure:"concurrency" yaml:"concurrency"`
	// PollInterval 后台脚本状态轮询间隔，默认 3s
	PollInterval time.Duration `mapstructure:"poll_interval" yaml:"poll_interval"`
}

func setBinaryAppDefaults(v *viper.Viper) {
	v.SetDefault("binary_app.sandbox_executor", SandboxExecutorJOB)
	v.SetDefault("binary_app.job.account", defaultBinaryAppJOBAccount)
	v.SetDefault("binary_app.job.poll_interval", defaultBinaryAppPollInterval.String())
	v.SetDefault("binary_app.e2b.concurrency", defaultBinaryAppE2BConcurrency)
	v.SetDefault("binary_app.e2b.poll_interval", defaultBinaryAppPollInterval.String())
}

// Normalize 补齐未设置（零值）的默认值（就地修改）。
func (c *BinaryAppConfig) Normalize() {
	if c.SandboxExecutor == "" {
		c.SandboxExecutor = SandboxExecutorJOB
	}
	if c.JOB.Account == "" {
		c.JOB.Account = defaultBinaryAppJOBAccount
	}
	if c.JOB.PollInterval == 0 {
		c.JOB.PollInterval = defaultBinaryAppPollInterval
	}
	if c.E2B.Concurrency == 0 {
		c.E2B.Concurrency = defaultBinaryAppE2BConcurrency
	}
	if c.E2B.PollInterval == 0 {
		c.E2B.PollInterval = defaultBinaryAppPollInterval
	}
}

// Validate 校验二进制应用配置；需在 Normalize 之后调用。
func (c *BinaryAppConfig) Validate() error {
	if !slices.Contains(sandboxExecutors, c.SandboxExecutor) {
		return fmt.Errorf("binary_app.sandbox_executor 取值 %q 非法，可选 %v", c.SandboxExecutor, sandboxExecutors)
	}
	if c.JOB.PollInterval < minBinaryAppPollInterval {
		return fmt.Errorf("binary_app.job.poll_interval 不能小于 %s", minBinaryAppPollInterval)
	}
	if c.E2B.PollInterval < minBinaryAppPollInterval {
		return fmt.Errorf("binary_app.e2b.poll_interval 不能小于 %s", minBinaryAppPollInterval)
	}
	if c.E2B.Concurrency < 1 || c.E2B.Concurrency > maxBinaryAppE2BConcurrencyLimit {
		return fmt.Errorf("binary_app.e2b.concurrency 取值范围为 1 ~ %d", maxBinaryAppE2BConcurrencyLimit)
	}
	return nil
}
