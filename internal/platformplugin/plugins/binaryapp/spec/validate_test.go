package spec

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func baseConfig() *Config {
	return &Config{
		Carrier: Carrier{Type: CarrierCVM, Name: "cvm_group"},
		Package: Package{
			Source: SourceBkRepo, Version: "2.3.1", Target: "/data/pkg/game-{version}.tar.gz",
			BkRepo: &BkRepoSrc{FileSourceCode: "bkrepo_game", Path: "/game/{version}.tar.gz"},
		},
		ConfigTemplates: []ConfigTemplate{{Path: "/data/game/conf/app.yaml", Content: "a: 1", Mode: "0644"}},
		Deploy: Deploy{
			Scripts: []Script{
				{Name: "stop", Content: "echo stop", TimeoutSeconds: 600},
				{Name: "start", Content: "echo start", TimeoutSeconds: 300},
			},
			Sequences: map[string][]string{
				ActionCreate: {"start"}, ActionUpdate: {"stop", "start"}, ActionDelete: {"stop"},
			},
		},
	}
}

func cvmCarrier() CarrierInfo {
	return CarrierInfo{Type: CarrierCVM, Config: map[string]any{}}
}

func sandboxCarrier(agent bool, policy string) CarrierInfo {
	return CarrierInfo{Type: CarrierSandbox, Config: map[string]any{
		"agent":               map[string]any{"enabled": agent},
		"image_update_policy": policy,
		"root_disk":           map[string]any{"size": "20Gi"},
	}}
}

func imageConfig() *Config {
	c := baseConfig()
	c.Carrier = Carrier{Type: CarrierSandbox, Name: "sbx_game"}
	c.Package = Package{Source: SourceImage, Version: "2.3.1"}
	return c
}

func cfsConfig() *Config {
	c := baseConfig()
	c.Package = Package{Source: SourceCFS, Version: "2.3.1", Target: "/data/game",
		CFS: &CFSSrc{IP: "10.0.0.8", SubFolder: "/game"}}
	c.ConfigTemplates = []ConfigTemplate{{Path: "/data/conf/app.yaml", Content: "a", Mode: "0644"}}
	return c
}

func hostConfig() *Config {
	c := baseConfig()
	c.Package.Source = SourceHost
	c.Package.BkRepo = nil
	c.Package.Host = &HostSrc{IP: "10.0.0.9", Path: "/data/release/game-{version}.tar.gz"}
	return c
}

func TestValidate_Pass(t *testing.T) {
	cases := map[string]struct {
		cfg     *Config
		applied *Config
		carrier CarrierInfo
	}{
		"cvm + bkrepo":            {cfg: baseConfig(), carrier: cvmCarrier()},
		"cvm + host":              {cfg: hostConfig(), carrier: cvmCarrier()},
		"cvm + cfs":               {cfg: cfsConfig(), carrier: cvmCarrier()},
		"sandbox + image + reset": {cfg: imageConfig(), carrier: sandboxCarrier(false, "reset")},
		"sandbox + cfs 无需 agent":  {cfg: cfsConfig(), carrier: sandboxCarrier(false, "keep")},
		"sandbox + bkrepo + agent": {
			cfg: baseConfig(), carrier: sandboxCarrier(true, ""),
		},
		// 沙箱交付已安装 GSE Agent，分发更新不再要求载体配置 agent.enabled
		"sandbox + bkrepo 无 agent 配置": {cfg: baseConfig(), carrier: sandboxCarrier(false, "")},
		"sandbox + host 无 agent 配置":   {cfg: hostConfig(), carrier: sandboxCarrier(false, "")},
		"bkrepo → host 切换":            {cfg: hostConfig(), applied: baseConfig(), carrier: cvmCarrier()},
		"host → bkrepo 切换":            {cfg: baseConfig(), applied: hostConfig(), carrier: cvmCarrier()},
		"来源不变":                        {cfg: cfsConfig(), applied: cfsConfig(), carrier: cvmCarrier()},
		"version 为引用表达式跳过格式校验": {
			cfg: func() *Config {
				c := baseConfig()
				c.Package.Version = "{{ .vars.game_version }}"
				return c
			}(), carrier: cvmCarrier(),
		},
		"载体配置未知时跳过载体相关校验": {cfg: imageConfig(), carrier: CarrierInfo{Type: CarrierSandbox}},
		"无脚本与序列": {
			cfg: func() *Config {
				c := baseConfig()
				c.Deploy = Deploy{}
				return c
			}(), carrier: cvmCarrier(),
		},
		"系统目录的孙子路径允许": {
			cfg: func() *Config {
				c := baseConfig()
				c.ConfigTemplates[0].Path = "/etc/game/app.conf"
				return c
			}(), carrier: cvmCarrier(),
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, Validate(c.cfg, c.applied, c.carrier))
		})
	}
}

func TestValidate_Reject(t *testing.T) {
	mutate := func(base func() *Config, fn func(c *Config)) *Config {
		c := base()
		fn(c)
		return c
	}
	cases := map[string]struct {
		cfg     *Config
		applied *Config
		carrier CarrierInfo
		want    string
	}{
		// 包来源与载体匹配
		"image 用于 cvm": {cfg: mutate(imageConfig, func(c *Config) { c.Carrier.Type = CarrierCVM }),
			carrier: cvmCarrier(), want: "仅支持 sandbox"},
		"image 载体未配置 reset": {cfg: imageConfig(), carrier: sandboxCarrier(false, "keep"),
			want: "image_update_policy: reset"},
		"来源非法": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Source = "ftp" }),
			carrier: cvmCarrier(), want: "package.source"},

		// 包来源切换
		"cfs → bkrepo": {cfg: baseConfig(), applied: cfsConfig(), carrier: cvmCarrier(), want: "不可从 cfs 切换"},
		"bkrepo → cfs": {cfg: cfsConfig(), applied: baseConfig(), carrier: cvmCarrier(), want: "不可从 bkrepo 切换"},

		// 来源参数互斥
		"bkrepo 同时填 host": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Host = &HostSrc{IP: "10.0.0.1", Path: "/a/b"} }),
			carrier: cvmCarrier(), want: "package.host"},
		"bkrepo 缺少 bkrepo": {cfg: mutate(baseConfig, func(c *Config) { c.Package.BkRepo = nil }),
			carrier: cvmCarrier(), want: "package.bkrepo"},
		"host 缺少 host": {cfg: mutate(hostConfig, func(c *Config) { c.Package.Host = nil }),
			carrier: cvmCarrier(), want: "package.host"},
		"cfs 缺少 cfs": {cfg: mutate(cfsConfig, func(c *Config) { c.Package.CFS = nil }),
			carrier: cvmCarrier(), want: "package.cfs"},
		"cfs 同时填 bkrepo": {cfg: mutate(cfsConfig, func(c *Config) { c.Package.BkRepo = &BkRepoSrc{FileSourceCode: "x", Path: "/y"} }),
			carrier: cvmCarrier(), want: "package.bkrepo"},
		"image 填写 target": {cfg: mutate(imageConfig, func(c *Config) { c.Package.Target = "/data/x" }),
			carrier: sandboxCarrier(false, "reset"), want: "package.target"},
		"image 填写 cfs": {cfg: mutate(imageConfig, func(c *Config) { c.Package.CFS = &CFSSrc{IP: "10.0.0.1"} }),
			carrier: sandboxCarrier(false, "reset"), want: "package.cfs"},
		"bkrepo 缺少 target": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Target = "" }),
			carrier: cvmCarrier(), want: "package.target 不能为空"},
		"bkrepo 文件源为空": {cfg: mutate(baseConfig, func(c *Config) { c.Package.BkRepo.FileSourceCode = "" }),
			carrier: cvmCarrier(), want: "file_source_code"},
		"host ip 非法": {cfg: mutate(hostConfig, func(c *Config) { c.Package.Host.IP = "abc" }),
			carrier: cvmCarrier(), want: "package.host.ip"},
		"host path 含 ..": {cfg: mutate(hostConfig, func(c *Config) { c.Package.Host.Path = "/data/../etc/x" }),
			carrier: cvmCarrier(), want: "package.host.path"},
		"cfs ip 非法": {cfg: mutate(cfsConfig, func(c *Config) { c.Package.CFS.IP = "" }),
			carrier: cvmCarrier(), want: "package.cfs.ip"},
		"cfs sub_folder 非法": {cfg: mutate(cfsConfig, func(c *Config) { c.Package.CFS.SubFolder = "game" }),
			carrier: cvmCarrier(), want: "package.cfs.sub_folder"},
		"cfs target 含 {version}": {cfg: mutate(cfsConfig, func(c *Config) { c.Package.Target = "/data/game/{version}" }),
			carrier: cvmCarrier(), want: "不能包含 {version}"},

		// 版本
		"version 为空": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Version = "" }),
			carrier: cvmCarrier(), want: "package.version 不能为空"},
		"version 含非法字符": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Version = "2.3/1" }),
			carrier: cvmCarrier(), want: "package.version"},

		// 路径格式与黑名单
		"target 非绝对路径": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Target = "data/x.tgz" }),
			carrier: cvmCarrier(), want: "绝对路径"},
		"target 以 / 结尾": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Target = "/data/pkg/" }),
			carrier: cvmCarrier(), want: "不能以 / 结尾"},
		"target 含 ..": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Target = "/data/../x.tgz" }),
			carrier: cvmCarrier(), want: ".."},
		"target 为系统目录子路径": {cfg: mutate(baseConfig, func(c *Config) { c.Package.Target = "/usr/game.tgz" }),
			carrier: cvmCarrier(), want: "系统目录"},
		"cfs target 为根下直接子路径": {cfg: mutate(cfsConfig, func(c *Config) { c.Package.Target = "/data" }),
			carrier: cvmCarrier(), want: "系统目录"},
		"配置文件为系统目录子路径": {cfg: mutate(baseConfig, func(c *Config) { c.ConfigTemplates[0].Path = "/etc/hosts" }),
			carrier: cvmCarrier(), want: "系统目录"},
		"配置文件为 /root 子路径": {cfg: mutate(baseConfig, func(c *Config) { c.ConfigTemplates[0].Path = "/root/.bashrc" }),
			carrier: cvmCarrier(), want: "系统目录"},

		// 路径冲突
		"cfs 配置文件位于挂载目录内": {cfg: mutate(cfsConfig, func(c *Config) { c.ConfigTemplates[0].Path = "/data/game/conf/a.yaml" }),
			carrier: cvmCarrier(), want: "只读挂载目录"},
		"配置文件与包路径相同": {cfg: mutate(baseConfig, func(c *Config) { c.ConfigTemplates[0].Path = "/data/pkg/game-2.3.1.tar.gz" }),
			carrier: cvmCarrier(), want: "与包路径"},

		// 配置文件
		"配置文件路径重复": {cfg: mutate(baseConfig, func(c *Config) {
			c.ConfigTemplates = append(c.ConfigTemplates, c.ConfigTemplates[0])
		}), carrier: cvmCarrier(), want: "重复"},
		"配置文件权限非法": {cfg: mutate(baseConfig, func(c *Config) { c.ConfigTemplates[0].Mode = "755" }),
			carrier: cvmCarrier(), want: "mode"},

		// 脚本与序列
		"脚本名重复": {cfg: mutate(baseConfig, func(c *Config) {
			c.Deploy.Scripts = append(c.Deploy.Scripts, Script{Name: "start", Content: "x"})
		}), carrier: cvmCarrier(), want: "重复"},
		"脚本名格式非法": {cfg: mutate(baseConfig, func(c *Config) { c.Deploy.Scripts[0].Name = "Stop" }),
			carrier: cvmCarrier(), want: "格式非法"},
		"脚本名为保留名": {cfg: mutate(baseConfig, func(c *Config) { c.Deploy.Scripts[0].Name = "push_config" }),
			carrier: cvmCarrier(), want: "保留"},
		"脚本内容为空": {cfg: mutate(baseConfig, func(c *Config) { c.Deploy.Scripts[0].Content = " " }),
			carrier: cvmCarrier(), want: "content"},
		"脚本超时过小": {cfg: mutate(baseConfig, func(c *Config) { c.Deploy.Scripts[0].TimeoutSeconds = 10 }),
			carrier: cvmCarrier(), want: "timeout_seconds"},
		"脚本超时过大": {cfg: mutate(baseConfig, func(c *Config) { c.Deploy.Scripts[0].TimeoutSeconds = 7201 }),
			carrier: cvmCarrier(), want: "timeout_seconds"},
		"序列引用未定义脚本": {cfg: mutate(baseConfig, func(c *Config) { c.Deploy.Sequences[ActionUpdate] = []string{"deploy"} }),
			carrier: cvmCarrier(), want: "未定义"},
		"序列内脚本重复": {cfg: mutate(baseConfig, func(c *Config) { c.Deploy.Sequences[ActionCreate] = []string{"start", "start"} }),
			carrier: cvmCarrier(), want: "重复"},
		"序列操作非法": {cfg: mutate(baseConfig, func(c *Config) { c.Deploy.Sequences["restart"] = []string{"start"} }),
			carrier: cvmCarrier(), want: "仅支持"},
		"stop 序列总超时超上限": {cfg: mutate(baseConfig, func(c *Config) {
			c.Deploy.Scripts = []Script{
				{Name: "drain", Content: "echo drain", TimeoutSeconds: 4000},
				{Name: "stop", Content: "echo stop", TimeoutSeconds: 4000},
				{Name: "start", Content: "echo start", TimeoutSeconds: 300},
			}
			c.Deploy.Sequences[ActionStop] = []string{"drain", "stop"}
		}), carrier: cvmCarrier(), want: "超过单动作上限"},
		"start 序列总超时超上限": {cfg: mutate(baseConfig, func(c *Config) {
			c.Deploy.Scripts = []Script{
				{Name: "stop", Content: "echo stop", TimeoutSeconds: 300},
				{Name: "pre", Content: "echo pre", TimeoutSeconds: 3600},
				{Name: "start", Content: "echo start", TimeoutSeconds: 3600},
			}
			c.Deploy.Sequences[ActionStart] = []string{"pre", "start"}
		}), carrier: cvmCarrier(), want: "超过单动作上限"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			err := Validate(c.cfg, c.applied, c.carrier)
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func TestValidateRendered(t *testing.T) {
	require.NoError(t, ValidateRendered(baseConfig()))
	require.NoError(t, ValidateRendered(cfsConfig()))

	unrendered := baseConfig()
	unrendered.Package.Version = "{{ .GAME_VERSION }}"
	require.ErrorContains(t, ValidateRendered(unrendered), "package.version")

	badVersion := baseConfig()
	badVersion.Package.Version = "1.0/../x"
	require.ErrorContains(t, ValidateRendered(badVersion), "package.version")

	systemPath := baseConfig()
	systemPath.Package.Target = "/{version}/game.tar.gz"
	systemPath.Package.Version = "etc"
	systemPath.ConfigTemplates = nil
	require.ErrorContains(t, ValidateRendered(systemPath), "系统目录")

	imageOnCVM := imageConfig()
	imageOnCVM.Carrier.Type = CarrierCVM
	require.ErrorContains(t, ValidateRendered(imageOnCVM), "仅支持 sandbox")
}

func TestConfig_OperationScripts(t *testing.T) {
	t.Run("优先按 deploy.sequences.{stop|start} 展开", func(t *testing.T) {
		cfg := baseConfig()
		cfg.Deploy.Scripts = append(cfg.Deploy.Scripts, Script{Name: "drain", Content: "echo drain", TimeoutSeconds: 120})
		cfg.Deploy.Sequences[ActionStop] = []string{"drain", "stop"}
		require.NoError(t, Validate(cfg, nil, cvmCarrier()))

		scripts, err := cfg.OperationScripts(ActionStop)
		require.NoError(t, err)
		require.Len(t, scripts, 2)
		assert.Equal(t, "drain", scripts[0].Name)
		assert.Equal(t, "stop", scripts[1].Name)
	})

	t.Run("未配置序列时回退同名脚本", func(t *testing.T) {
		cfg := baseConfig()
		scripts, err := cfg.OperationScripts(ActionStart)
		require.NoError(t, err)
		require.Len(t, scripts, 1)
		assert.Equal(t, "start", scripts[0].Name)
	})

	t.Run("序列与同名脚本均不存在时返回明确错误", func(t *testing.T) {
		cfg := baseConfig()
		cfg.Deploy.Scripts = nil
		cfg.Deploy.Sequences = nil
		_, err := cfg.OperationScripts(ActionStop)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "deploy.sequences.stop")
		assert.Contains(t, err.Error(), "stop")
	})
}

func TestParse_PrunesInactiveEmptyPackageSources(t *testing.T) {
	t.Run("image 模式忽略表单自动初始化的空子对象", func(t *testing.T) {
		cfg, err := Parse(map[string]any{
			"carrier": map[string]any{"type": CarrierSandbox, "name": "sbx_game"},
			"package": map[string]any{
				"source":  SourceImage,
				"version": "1.0.0",
				"bkrepo":  map[string]any{"file_source_code": "", "path": ""},
				"host":    map[string]any{"bk_cloud_id": 0, "ip": "", "path": ""},
				"cfs":     map[string]any{"ip": "", "sub_folder": "/"},
			},
		})
		require.NoError(t, err)
		assert.Nil(t, cfg.Package.BkRepo)
		assert.Nil(t, cfg.Package.Host)
		assert.Nil(t, cfg.Package.CFS)
		require.NoError(t, Validate(cfg, nil, sandboxCarrier(false, "reset")))
	})

	t.Run("image 模式显式填写非空子对象仍被严格拒绝", func(t *testing.T) {
		cfg, err := Parse(map[string]any{
			"carrier": map[string]any{"type": CarrierSandbox, "name": "sbx_game"},
			"package": map[string]any{
				"source":  SourceImage,
				"version": "1.0.0",
				"bkrepo":  map[string]any{"file_source_code": "repo1", "path": "/a.tgz"},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, cfg.Package.BkRepo)
		require.ErrorContains(t, Validate(cfg, nil, sandboxCarrier(false, "reset")), "package.bkrepo")
	})
}
