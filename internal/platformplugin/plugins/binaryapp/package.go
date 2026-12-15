package binaryapp

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/spf13/cast"

	app "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
)

// transferTimeout 制品包分发作业超时（prepare_package 步骤超时 1800s 内留出落位余量）。
const transferTimeout = 1500 * time.Second

// preparePackage 按包来源准备制品包，产物含运行端点 instances[] 与包信息。
func (r *stepRun) preparePackage(ctx context.Context) (map[string]any, error) {
	var err error
	switch r.cfg.Package.Source {
	case app.SourceImage:
		err = r.checkImageReady()
	case app.SourceBkRepo, app.SourceHost:
		err = r.distribute(ctx)
	case app.SourceCFS:
		err = r.mount(ctx)
	default:
		err = fmt.Errorf("不支持的包来源 %q", r.cfg.Package.Source)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"instances":       r.instances(),
		"package_source":  r.cfg.Package.Source,
		"package_version": r.cfg.Package.Version,
		"package_path":    packagePath(r.cfg),
	}, nil
}

func (r *stepRun) instances() []any {
	out := make([]any, 0, len(r.carrier.Hosts))
	for _, h := range r.carrier.Hosts {
		inst := map[string]any{
			"bk_cloud_id": h.BkCloudID, "ip": h.IP, "cloud_inst_id": h.CloudInstID, "version": r.cfg.Package.Version,
		}
		if h.BkHostID > 0 {
			inst["bk_host_id"] = h.BkHostID
		}
		out = append(out, inst)
	}
	return out
}

// checkImageReady 镜像更新：包随载体镜像下发，仅要求载体全部实例已就绪。
func (r *stepRun) checkImageReady() error {
	var notReady []string
	for _, h := range r.carrier.Hosts {
		if !h.Ready {
			notReady = append(notReady, h.IP)
		}
	}
	if len(notReady) > 0 {
		return fmt.Errorf("载体 %s 存在未就绪的实例 %s，%s", r.carrier.Name, strings.Join(notReady, ","), unreachableHint)
	}
	return nil
}

// distribute 分发更新：每次全量分发到 target 同盘的暂存目录，再原子落位到 target。
func (r *stepRun) distribute(ctx context.Context) error {
	jobExec, err := r.p.jobExecutor(ctx, r.carrier, r.step.TaskID, cast.ToString(r.config[keyOperator]), r.scope)
	if err != nil {
		return err
	}
	version := r.cfg.Package.Version
	var source job.FileSource
	switch r.cfg.Package.Source {
	case app.SourceBkRepo:
		source = job.FileSource{
			FileSourceCode: r.cfg.Package.BkRepo.FileSourceCode,
			Path:           app.RenderVersion(r.cfg.Package.BkRepo.Path, version),
		}
	case app.SourceHost:
		source = job.FileSource{
			Server:  &job.Host{CloudID: r.cfg.Package.Host.BkCloudID, IP: r.cfg.Package.Host.IP},
			Account: r.p.cfg.JOB.Account,
			Path:    app.RenderVersion(r.cfg.Package.Host.Path, version),
		}
	}
	target := app.RenderVersion(r.cfg.Package.Target, version)
	stage := path.Join(path.Dir(target), stageDirName, r.scope.taskDir(r.step.TaskID))
	if err := jobExec.TransferFile(ctx, r.step.Step, r.carrier.Hosts, source, stage, transferTimeout); err != nil {
		return err
	}
	_, err = r.exec.RunScript(ctx, ScriptRequest{
		Step: r.step.Step + "-mv", Body: placePackageScript(stage, path.Base(source.Path), target),
		Timeout: shortJobTimeout, Hosts: r.carrier.Hosts,
	})
	return err
}

// mount 轻量化更新：按组件标记幂等挂载 CFS 并校验版本目录。
func (r *stepRun) mount(ctx context.Context) error {
	id, err := r.componentID()
	if err != nil {
		return err
	}
	cfs := r.cfg.Package.CFS
	_, err = r.exec.RunScript(ctx, ScriptRequest{
		Step: r.step.Step, Body: mountScript(id, cfs.IP, cfs.SubFolder, r.cfg.Package.Target, r.cfg.Package.Version),
		Timeout: shortJobTimeout, Hosts: r.carrier.Hosts,
	})
	return err
}
