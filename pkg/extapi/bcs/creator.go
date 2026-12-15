package bcs

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cast"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkci"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/extapi/tof"
	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
)

type projectCreator interface {
	CreateProject(ctx context.Context, username string, req *CreateProjectRequest) error
}

// ceCreator 社区版本期不实现容器项目自建。
type ceCreator struct{}

func (ceCreator) CreateProject(context.Context, string, *CreateProjectRequest) error {
	return ErrCreateUnimplemented
}

// WithCECreator 显式使用社区版创建策略（与默认相同）。
func WithCECreator() Option {
	return func(c *client) {
		c.creator = ceCreator{}
	}
}

type teCreator struct {
	bkci     bkci.Client
	orgs     *tof.Client
	products *ccProductLookup
}

// TEDeps 内部版创建路径的下游依赖。由装配方传入已构造的蓝盾网关与配置。
type TEDeps struct {
	Bkci   *gateway.Client
	TOF    tof.Config
	TxCMDB txcmdb.Config
	BKCC   bkcc.Client
	Logger *zap.Logger
}

// WithTE 内部版：在包内装配蓝盾、TOF、TxCMDB 与运营产品查找。
func WithTE(deps TEDeps) Option {
	return func(c *client) {
		if deps.TOF.Endpoint == "" {
			deps.Logger.Warn("tof client not configured; te create will omit organization fields",
				zap.String("reason", "extapi.tof.endpoint is empty"),
			)
		}
		bkciClient := bkci.NewClient(deps.Bkci)
		tofClient := tof.NewClient(deps.TOF, deps.Logger)
		txcmdbClient := txcmdb.NewClient(deps.TxCMDB, deps.Logger)
		WithTECreator(bkciClient, tofClient, deps.BKCC, txcmdbClient)(c)
	}
}

// WithTECreator 内部版：蓝盾代建，TOF 补组织，CC/TxCMDB 补运营产品。
// TOF 失败则整单失败；空组织则省略蓝盾组织字段。空产品则省略蓝盾产品字段。
func WithTECreator(bkciClient bkci.Client, orgs *tof.Client, cc bkcc.Client, tx *txcmdb.Client) Option {
	return func(c *client) {
		c.creator = teCreator{
			bkci:     bkciClient,
			orgs:     orgs,
			products: newCCProductLookup(cc, tx),
		}
	}
}

func (c teCreator) CreateProject(ctx context.Context, username string, req *CreateProjectRequest) error {
	if username == "" {
		return gateway.ErrUsernameRequired
	}
	var org *tof.Organization
	if c.orgs != nil {
		var err error
		org, err = c.orgs.GetUserOrganization(ctx, username)
		if err != nil {
			return fmt.Errorf("bcs: lookup organization: %w", err)
		}
	}
	product, err := c.products.Lookup(ctx, req.BkBizID)
	if err != nil {
		return fmt.Errorf("bcs: lookup product: %w", err)
	}
	projectName := req.ProjectName
	if projectName == "" {
		projectName = req.ProjectCode
	}
	bkciReq := &bkci.CreateProjectRequest{
		ProjectName: projectName,
		EnglishName: req.ProjectCode,
		Description: req.Description,
		ProductID:   product.ID,
		ProductName: product.Name,
	}
	if org != nil {
		bkciReq.Organization = &bkci.Organization{
			BgID:     org.BgID,
			BgName:   org.BgName,
			DeptID:   org.DeptID,
			DeptName: org.DeptName,
		}
	}
	return c.bkci.CreateProject(ctx, bkciReq)
}

type ccProductLookup struct {
	cc bkcc.Client
	tx *txcmdb.Client
}

// newCCProductLookup 用 CC 业务的二级业务 ID 查 TxCMDB 运营产品。
// cc 或 tx 未配置时省略产品字段。
func newCCProductLookup(cc bkcc.Client, tx *txcmdb.Client) *ccProductLookup {
	return &ccProductLookup{cc: cc, tx: tx}
}

func (l *ccProductLookup) Lookup(ctx context.Context, bizID string) (Product, error) {
	if bizID == "" || l.cc == nil || l.tx == nil {
		return Product{}, nil
	}
	id, err := strconv.ParseInt(bizID, 10, 64)
	if err != nil {
		return Product{}, fmt.Errorf("bcs: invalid business id %q: %w", bizID, err)
	}
	result, err := l.cc.SearchBusinesses(ctx, bkcc.SearchBusinessesParams{BkBizID: id})
	if err != nil {
		return Product{}, err
	}
	if len(result.Businesses) == 0 {
		return Product{}, nil
	}
	level2ID := cast.ToInt64(result.Businesses[0].Level2BizID)
	if level2ID <= 0 {
		return Product{}, nil
	}
	detail, err := l.tx.GetLevel2BusinessDetail(ctx, level2ID)
	if err != nil {
		return Product{}, err
	}
	if detail == nil {
		return Product{}, nil
	}
	return Product{ID: detail.ObsProductID, Name: detail.ObsProductName}, nil
}
