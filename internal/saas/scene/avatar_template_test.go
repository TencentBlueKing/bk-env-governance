package scene

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAvatarTemplateRoundTripAndValidation(t *testing.T) {
	cfg := SpaceSceneConfig{
		BKRepo:                &RepositoryBinding{CredentialID: "cred-repo", Project: "proj", Repo: "custom", BkBizID: 100148},
		ImagePullCredentialID: "cred-img",
		TcaplusTemplate:       &TcaplusTemplateConfig{AppID: 2001, SetID: 3001, Min: 2001, Max: 2099},
	}

	bp := AvatarTemplateBlueprint{
		Name:        "game-template",
		DisplayName: "王者测试服模板",
		Version:     "1.0.0",
		Description: "标准沙箱 + 区表 + CLB",
		Enabled:     true,
		Sandbox: AvatarSandbox{
			Replicas:          2,
			CPU:               4,
			Memory:            8,
			RootDiskSize:      100,
			DataDisks:         []AvatarDataDisk{{Size: 200}},
			Image:             "mirrors.tencent.com/game/srv:v1",
			ImageUpdatePolicy: "reset",
		},
		Tcaplus: AvatarTcaplus{
			Enabled:         true,
			ZoneCount:       2,
			CreateMode:      "schema",
			OMSCredentialID: "cred-oms",
			SchemaBranch:    "main",
			SchemaVersion:   "v2",
			SchemaArtifact:  "schema.tgz",
		},
		CLB: AvatarCLB{
			Enabled:         true,
			SourceComponent: "space_clb",
			Rules:           []AvatarCLBRule{{Protocol: "TCP", ListenerPort: 8080, TargetPort: 8080}},
		},
		BinaryApp: AvatarBinaryApp{
			PackageSource:  "image",
			PackageVersion: "1.0.0",
			ConfigFiles: []AvatarConfigFile{
				{TargetPath: "/data/game/server.xml", Content: "<server port=\"8080\"/>"},
			},
			Scripts: AvatarScripts{
				ConfigSetRef: "game-scripts",
				Deploy:       "deploy.sh",
				Start:        "start.sh",
				Stop:         "stop.sh",
				Reload:       "reload.sh",
			},
		},
	}

	std, err := BuildStandardTemplateFromAvatar(bp, cfg, nil)
	require.NoError(t, err)
	require.Contains(t, std.ManifestYaml, "image_pull_credential_id: cred-img")
	require.Contains(t, std.ManifestYaml, "componentRef: sandbox")
	require.Contains(t, std.ManifestYaml, "componentRef: tcaplus")
	require.Contains(t, std.ManifestYaml, "componentRef: clb")
	require.Contains(t, std.ManifestYaml, "componentRef: binary-app")
	require.Contains(t, std.ManifestYaml, "path: /data/game/server.xml")
	require.Len(t, std.Variables, 1)
	require.Equal(t, avatarSchemaVersionVar, std.Variables[0]["name"])

	parsed, err := ParseStandardTemplateToAvatar(std)
	require.NoError(t, err)
	require.Empty(t, parsed.ExtraComponents)
	require.Empty(t, parsed.UnmappedWarnings)
	require.Equal(t, "cred-img", parsed.Sandbox.ImagePullCredentialID)
	require.Equal(t, 2, parsed.Tcaplus.ZoneCount)
	require.Equal(t, "100148", parsed.Tcaplus.BkBizID)
	require.Equal(t, "v2", parsed.Tcaplus.SchemaVersion)
	require.Equal(t, "space_clb", parsed.CLB.SourceComponent)
	require.Equal(t, "/data/game/server.xml", parsed.BinaryApp.ConfigFiles[0].TargetPath)
	require.Equal(t, "<server port=\"8080\"/>", parsed.BinaryApp.ConfigFiles[0].Content)
	require.Equal(t, "game-scripts", parsed.BinaryApp.Scripts.ConfigSetRef)

	// 二次更新应保留原组件名与仓库设置，并顺利往返。
	parsed.DisplayName = "王者测试服模板 v2"
	parsed.Sandbox.CPU = 8
	updated, err := BuildStandardTemplateFromAvatar(parsed, SpaceSceneConfig{}, &std)
	require.NoError(t, err)
	require.Contains(t, updated.ManifestYaml, "cpu: 8")
	require.Contains(t, updated.ManifestYaml, "project: proj")
}

func TestAvatarTemplatePackageSources(t *testing.T) {
	base := AvatarTemplateBlueprint{
		Name: "pkg-demo", DisplayName: "制品测试", Version: "1.0.0", Enabled: true,
		Sandbox: AvatarSandbox{Replicas: 1, CPU: 2, Memory: 4, RootDiskSize: 50, Image: "mirrors.tencent.com/a/b:v1"},
		BinaryApp: AvatarBinaryApp{
			PackageSource:        "bkrepo",
			BKRepoFileSourceCode: "job-repo",
			BKRepoPath:           "/packages/100/main/v1/game.tgz",
			TargetDir:            "/data/game/game.tgz",
		},
	}
	std, err := BuildStandardTemplateFromAvatar(base, SpaceSceneConfig{}, nil)
	require.NoError(t, err)
	parsed, err := ParseStandardTemplateToAvatar(std)
	require.NoError(t, err)
	require.Equal(t, "bkrepo", parsed.BinaryApp.PackageSource)
	require.Equal(t, "job-repo", parsed.BinaryApp.BKRepoFileSourceCode)
	require.Empty(t, std.Variables)

	cfs := base
	cfs.BinaryApp = AvatarBinaryApp{
		PackageSource: "cfs",
		CFSIP:         "10.0.0.8",
		CFSSubFolder:  "/games/main",
		TargetDir:     "/data/run",
	}
	std, err = BuildStandardTemplateFromAvatar(cfs, SpaceSceneConfig{}, nil)
	require.NoError(t, err)
	parsed, err = ParseStandardTemplateToAvatar(std)
	require.NoError(t, err)
	require.Equal(t, "cfs", parsed.BinaryApp.PackageSource)
	require.Equal(t, "10.0.0.8", parsed.BinaryApp.CFSIP)
	require.Equal(t, "/games/main", parsed.BinaryApp.CFSSubFolder)
}

func TestAvatarTemplateRejectsExtraComponentsOnUpdate(t *testing.T) {
	withExtra := StandardAvatarTemplate{
		Name: "mixed", DisplayName: "混合模板", Version: "1.0.0", Enabled: true,
		ManifestYaml: `version: "2"
kind: Environment
metadata: {}
resources:
  - name: sandbox
    componentRef: sandbox
    provider: system
    instanceType: managed
    inputConfig:
      replicas: 1
      spec: {cpu: 2, memory: 4Gi}
      image: mirrors.tencent.com/a/b:v1
      root_disk: {size: 50Gi}
      image_update_policy: reset
  - name: extra_db
    componentRef: mysql
    provider: system
    instanceType: managed
    inputConfig: {}
applications:
  - name: binary_app
    componentRef: binary-app
    provider: system
    instanceType: managed
    inputConfig:
      carrier: {type: sandbox, name: sandbox}
      package: {source: image, version: "1.0.0"}
`,
	}
	parsed, err := ParseStandardTemplateToAvatar(withExtra)
	require.NoError(t, err)
	require.Equal(t, []string{"extra_db"}, parsed.ExtraComponents)

	_, err = BuildStandardTemplateFromAvatar(parsed, SpaceSceneConfig{}, &withExtra)
	require.ErrorContains(t, err, "切换为标准编辑")
}
