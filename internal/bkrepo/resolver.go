// Package bkrepo provides a small, reusable resolver for read-only BKRepo artifacts.
package bkrepo

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

var (
	// ErrInvalidPath 表示 BKRepo 路径段不符合平台白名单。
	ErrInvalidPath = errors.New("bkrepo: invalid path")
	// ErrChecksumMismatch 表示下载内容与 BKRepo 响应 checksum 不一致。
	ErrChecksumMismatch = errors.New("bkrepo: checksum mismatch")
	// ErrUnsafeArchive 表示压缩包包含路径穿越、软链、脚本或不受支持的条目。
	ErrUnsafeArchive = errors.New("bkrepo: unsafe archive")
	// ErrNoTables 表示表结构包中没有可用 XML/Proto 表定义。
	ErrNoTables = errors.New("bkrepo: no table schemas")
)

// Config 定义 BKRepo resolver 的最小配置边界。
type Config struct {
	APIURL             string
	Username           string
	Token              string
	InsecureSkipVerify bool
	Project            string
	Repo               string
	TopPrefix          string
	SegmentPattern     string
	AllowedExtensions  []string
	MaxPackageSize     int64
	MaxFileCount       int
	MaxSingleFileSize  int64
	DownloadTimeout    time.Duration
}

// SchemaSource 对应 Tcaplus input_config 中的 schema_source。
type SchemaSource struct {
	Branch   string `json:"branch"`
	Version  string `json:"version"`
	Artifact string `json:"artifact"`
}

// ResolveRequest 描述一次制品解析请求。
type ResolveRequest struct {
	BkBizID int
	Source  SchemaSource
	WorkDir string
	// Repository 非空时访问业务自己的仓库与账号，为空时使用启动配置。
	Repository *Repository
}

// Repository 是单次请求覆盖的业务仓库坐标与基本认证账号（实例地址沿用启动配置）。
type Repository struct {
	Project  string
	Repo     string
	Username string
	Password string
}

// repoTarget 是一次请求实际访问的仓库与账号。
type repoTarget struct {
	project  string
	repo     string
	username string
	password string
}

func (r *Resolver) target(override *Repository) (repoTarget, error) {
	if override == nil {
		return repoTarget{project: r.cfg.Project, repo: r.cfg.Repo, username: r.cfg.Username, password: r.cfg.Token}, nil
	}
	if err := r.validateSegment("project", override.Project); err != nil {
		return repoTarget{}, err
	}
	if err := r.validateSegment("repo", override.Repo); err != nil {
		return repoTarget{}, err
	}
	if override.Username == "" || override.Password == "" {
		return repoTarget{}, fmt.Errorf("%w: repository credential requires username and password", ErrInvalidPath)
	}
	return repoTarget{
		project:  override.Project,
		repo:     override.Repo,
		username: override.Username,
		password: override.Password,
	}, nil
}

func (t repoTarget) setBasicAuth(req *http.Request) {
	if t.username != "" || t.password != "" {
		req.SetBasicAuth(t.username, t.password)
	}
}

// Manifest 是解析后的表结构摘要，调用方可将其写入组件 state/output。
type Manifest struct {
	FullPath      string      `json:"full_path"`
	PackageSHA256 string      `json:"package_sha256"`
	ManifestHash  string      `json:"manifest_hash"`
	Tables        []TableFile `json:"tables"`
}

// TableFile 描述单个 XML/Proto 表结构文件。
type TableFile struct {
	Name       string `json:"name"`
	Format     string `json:"format"`
	SourceFile string `json:"source_file"`
	LocalPath  string `json:"-"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
}

// Resolver 下载、校验并解析 BKRepo 表结构制品。
type Resolver struct {
	cfg               Config
	httpClient        *http.Client
	logger            *zap.Logger
	segmentRegexp     *regexp.Regexp
	allowedExtensions []string
}

// NewResolver 创建 BKRepo resolver。
func NewResolver(cfg Config, logger *zap.Logger) (*Resolver, error) {
	if logger == nil {
		logger = zap.NewNop()
	}
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}
	segmentRegexp, err := regexp.Compile(cfg.SegmentPattern)
	if err != nil {
		return nil, fmt.Errorf("compile bkrepo segment pattern: %w", err)
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.InsecureSkipVerify}}
	return &Resolver{
		cfg: cfg,
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout:   cfg.DownloadTimeout,
			Transport: transport,
		}, "bkrepo", logger),
		logger:            logger,
		segmentRegexp:     segmentRegexp,
		allowedExtensions: append([]string(nil), cfg.AllowedExtensions...),
	}, nil
}

// Resolve 下载并解析表结构包。
func (r *Resolver) Resolve(ctx context.Context, req ResolveRequest) (*Manifest, error) {
	fullPath, err := r.fullPath(req)
	if err != nil {
		return nil, err
	}
	target, err := r.target(req.Repository)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.WorkDir) == "" {
		return nil, fmt.Errorf("bkrepo work dir is required")
	}
	if err := os.MkdirAll(req.WorkDir, 0o755); err != nil {
		return nil, fmt.Errorf("create bkrepo work dir: %w", err)
	}

	packagePath := filepath.Join(req.WorkDir, "package", req.Source.Artifact)
	packageSHA, err := r.download(ctx, target, fullPath, packagePath)
	if err != nil {
		return nil, err
	}

	extractDir := filepath.Join(req.WorkDir, "extracted")
	tables, err := r.extract(packagePath, req.Source.Artifact, extractDir)
	if err != nil {
		return nil, err
	}
	if len(tables) == 0 {
		return nil, ErrNoTables
	}
	sort.Slice(tables, func(i, j int) bool {
		return tables[i].SourceFile < tables[j].SourceFile
	})

	manifestHash, err := calcManifestHash(tables)
	if err != nil {
		return nil, err
	}
	manifest := &Manifest{
		FullPath:      fullPath,
		PackageSHA256: packageSHA,
		ManifestHash:  manifestHash,
		Tables:        tables,
	}
	r.logger.Info("bkrepo schema artifact resolved",
		zap.String("full_path", fullPath),
		zap.String("package_sha256", packageSHA),
		zap.String("manifest_hash", manifestHash),
		zap.Int("table_count", len(tables)),
	)
	return manifest, nil
}

func validateConfig(cfg Config) error {
	missing := make([]string, 0)
	if strings.TrimSpace(cfg.APIURL) == "" {
		missing = append(missing, "api_url")
	}
	if strings.TrimSpace(cfg.Project) == "" {
		missing = append(missing, "project")
	}
	if strings.TrimSpace(cfg.Repo) == "" {
		missing = append(missing, "repo")
	}
	if strings.TrimSpace(cfg.TopPrefix) == "" {
		missing = append(missing, "top_prefix")
	}
	if strings.TrimSpace(cfg.SegmentPattern) == "" {
		missing = append(missing, "segment_pattern")
	}
	if cfg.MaxPackageSize <= 0 {
		missing = append(missing, "max_package_size")
	}
	if cfg.MaxFileCount <= 0 {
		missing = append(missing, "max_file_count")
	}
	if cfg.MaxSingleFileSize <= 0 {
		missing = append(missing, "max_single_file_size")
	}
	if cfg.DownloadTimeout <= 0 {
		missing = append(missing, "download_timeout")
	}
	if len(cfg.AllowedExtensions) == 0 {
		missing = append(missing, "allowed_extensions")
	}
	if len(missing) > 0 {
		return fmt.Errorf("invalid bkrepo resolver config: missing %s", strings.Join(missing, ", "))
	}
	return nil
}

func (r *Resolver) fullPath(req ResolveRequest) (string, error) {
	if req.BkBizID <= 0 {
		return "", fmt.Errorf("%w: bk_biz_id must be positive", ErrInvalidPath)
	}
	if err := r.validateSegment("branch", req.Source.Branch); err != nil {
		return "", err
	}
	if err := r.validateSegment("version", req.Source.Version); err != nil {
		return "", err
	}
	if err := r.validateSegment("artifact", req.Source.Artifact); err != nil {
		return "", err
	}
	if !hasAllowedExtension(req.Source.Artifact, r.allowedExtensions) {
		return "", fmt.Errorf("%w: artifact extension is not allowed", ErrInvalidPath)
	}
	return "/" + path.Join(
		strings.Trim(r.cfg.TopPrefix, "/"),
		strconv.Itoa(req.BkBizID),
		req.Source.Branch,
		req.Source.Version,
		req.Source.Artifact,
	), nil
}

func (r *Resolver) validateSegment(name, value string) error {
	if value == "." || value == ".." || !r.segmentRegexp.MatchString(value) {
		return fmt.Errorf("%w: %s %q does not match segment pattern", ErrInvalidPath, name, value)
	}
	if strings.Contains(value, "/") || strings.Contains(value, "\\") {
		return fmt.Errorf("%w: %s contains path separator", ErrInvalidPath, name)
	}
	return nil
}

func (r *Resolver) download(
	ctx context.Context, target repoTarget, fullPath string, packagePath string,
) (string, error) {
	downloadURL, err := r.downloadURL(target, fullPath)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", fmt.Errorf("create bkrepo download request: %w", err)
	}
	target.setBasicAuth(req)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download bkrepo artifact: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("download bkrepo artifact status %d: %s", resp.StatusCode, string(body))
	}
	expectedSHA := strings.TrimSpace(resp.Header.Get("X-Checksum-Sha256"))
	if expectedSHA == "" {
		return "", fmt.Errorf("%w: missing X-Checksum-Sha256 header", ErrChecksumMismatch)
	}
	if contentLength := resp.ContentLength; contentLength > r.cfg.MaxPackageSize {
		return "", fmt.Errorf("bkrepo artifact exceeds max package size: %d > %d", contentLength, r.cfg.MaxPackageSize)
	}

	if err := os.MkdirAll(filepath.Dir(packagePath), 0o755); err != nil {
		return "", fmt.Errorf("create bkrepo package dir: %w", err)
	}
	file, err := os.Create(packagePath)
	if err != nil {
		return "", fmt.Errorf("create bkrepo package file: %w", err)
	}
	defer file.Close()

	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, r.cfg.MaxPackageSize+1))
	if err != nil {
		return "", fmt.Errorf("write bkrepo package: %w", err)
	}
	if written > r.cfg.MaxPackageSize {
		return "", fmt.Errorf("bkrepo artifact exceeds max package size: %d > %d", written, r.cfg.MaxPackageSize)
	}
	actualSHA := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(expectedSHA, actualSHA) {
		return "", fmt.Errorf("%w: expected %s got %s", ErrChecksumMismatch, expectedSHA, actualSHA)
	}
	return actualSHA, nil
}

func (r *Resolver) downloadURL(target repoTarget, fullPath string) (string, error) {
	base, err := url.Parse(strings.TrimRight(r.cfg.APIURL, "/"))
	if err != nil {
		return "", fmt.Errorf("parse bkrepo api url: %w", err)
	}
	base.Path = path.Join(base.Path, "generic", target.project, target.repo, strings.TrimPrefix(fullPath, "/"))
	query := base.Query()
	query.Set("download", "true")
	base.RawQuery = query.Encode()
	return base.String(), nil
}

func (r *Resolver) extract(packagePath, artifact, destDir string) ([]TableFile, error) {
	if err := os.RemoveAll(destDir); err != nil {
		return nil, fmt.Errorf("clean bkrepo extract dir: %w", err)
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, fmt.Errorf("create bkrepo extract dir: %w", err)
	}
	extractor := archiveExtractor{
		destDir:           destDir,
		maxFileCount:      r.cfg.MaxFileCount,
		maxSingleFileSize: r.cfg.MaxSingleFileSize,
	}
	switch {
	case strings.HasSuffix(artifact, ".tgz") || strings.HasSuffix(artifact, ".tar.gz"):
		if err := extractor.extractTgz(packagePath); err != nil {
			return nil, err
		}
	case strings.HasSuffix(artifact, ".zip"):
		if err := extractor.extractZip(packagePath); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: unsupported artifact archive extension", ErrInvalidPath)
	}
	return extractor.tables, nil
}

type archiveExtractor struct {
	destDir           string
	maxFileCount      int
	maxSingleFileSize int64
	fileCount         int
	tables            []TableFile
}

func (e *archiveExtractor) extractTgz(packagePath string) error {
	file, err := os.Open(packagePath)
	if err != nil {
		return fmt.Errorf("open tgz package: %w", err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("%w: open gzip reader: %v", ErrUnsafeArchive, err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: read tar entry: %v", ErrUnsafeArchive, err)
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if _, _, err := safeArchivePath(e.destDir, header.Name); err != nil {
				return err
			}
			continue
		case tar.TypeReg:
			if header.FileInfo().Mode().Perm()&0o111 != 0 {
				return fmt.Errorf("%w: executable file %s is not allowed", ErrUnsafeArchive, header.Name)
			}
			if err := e.writeFile(header.Name, header.Size, tr); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: unsupported tar entry %s", ErrUnsafeArchive, header.Name)
		}
	}
}

func (e *archiveExtractor) extractZip(packagePath string) error {
	reader, err := zip.OpenReader(packagePath)
	if err != nil {
		return fmt.Errorf("%w: open zip reader: %v", ErrUnsafeArchive, err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			if _, _, err := safeArchivePath(e.destDir, file.Name); err != nil {
				return err
			}
			continue
		}
		mode := file.FileInfo().Mode()
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink %s is not allowed", ErrUnsafeArchive, file.Name)
		}
		if mode.Perm()&0o111 != 0 {
			return fmt.Errorf("%w: executable file %s is not allowed", ErrUnsafeArchive, file.Name)
		}
		src, err := file.Open()
		if err != nil {
			return fmt.Errorf("%w: open zip entry %s: %v", ErrUnsafeArchive, file.Name, err)
		}
		err = e.writeFile(file.Name, int64(file.UncompressedSize64), src)
		closeErr := src.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return fmt.Errorf("close zip entry %s: %w", file.Name, closeErr)
		}
	}
	return nil
}

func (e *archiveExtractor) writeFile(name string, size int64, src io.Reader) error {
	if size > e.maxSingleFileSize {
		return fmt.Errorf("archive entry %s exceeds max single file size: %d > %d", name, size, e.maxSingleFileSize)
	}
	cleanName, targetPath, err := safeArchivePath(e.destDir, name)
	if err != nil {
		return err
	}
	if err := validateArchiveFileLayout(cleanName); err != nil {
		return err
	}
	e.fileCount++
	if e.fileCount > e.maxFileCount {
		return fmt.Errorf("archive file count exceeds limit: %d > %d", e.fileCount, e.maxFileCount)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return fmt.Errorf("create archive entry dir: %w", err)
	}
	out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create archive entry %s: %w", cleanName, err)
	}
	defer out.Close()

	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(out, hash), io.LimitReader(src, e.maxSingleFileSize+1))
	if err != nil {
		return fmt.Errorf("write archive entry %s: %w", cleanName, err)
	}
	if written > e.maxSingleFileSize {
		return fmt.Errorf("archive entry %s exceeds max single file size: %d > %d", cleanName, written, e.maxSingleFileSize)
	}
	if table, ok := tableFromFile(cleanName, targetPath, written, hex.EncodeToString(hash.Sum(nil))); ok {
		e.tables = append(e.tables, table)
	}
	return nil
}

func safeArchivePath(root, name string) (string, string, error) {
	if strings.Contains(name, "\\") {
		return "", "", fmt.Errorf("%w: path separator in %s", ErrUnsafeArchive, name)
	}
	cleanName := path.Clean(name)
	if cleanName == "." || path.IsAbs(cleanName) || cleanName == ".." || strings.HasPrefix(cleanName, "../") {
		return "", "", fmt.Errorf("%w: invalid path %s", ErrUnsafeArchive, name)
	}
	targetPath := filepath.Join(root, filepath.FromSlash(cleanName))
	rel, err := filepath.Rel(root, targetPath)
	if err != nil {
		return "", "", fmt.Errorf("%w: resolve path %s: %v", ErrUnsafeArchive, name, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("%w: path escapes root %s", ErrUnsafeArchive, name)
	}
	return cleanName, targetPath, nil
}

func validateArchiveFileLayout(name string) error {
	if isNestedArchive(name) {
		return fmt.Errorf("%w: nested archive %s is not allowed", ErrUnsafeArchive, name)
	}
	if isScriptFile(name) {
		return fmt.Errorf("%w: script file %s is not allowed", ErrUnsafeArchive, name)
	}
	dir := path.Dir(name)
	if dir != "." && dir != "tables" {
		return fmt.Errorf("%w: nested file %s is not allowed", ErrUnsafeArchive, name)
	}
	if isTableSchema(name) || name == "tcaplus.manifest.json" || name == "tcaplus.list_table.json" {
		return nil
	}
	return fmt.Errorf("%w: unsupported file %s", ErrUnsafeArchive, name)
}

func tableFromFile(name, localPath string, size int64, sha string) (TableFile, bool) {
	if !isTableSchema(name) {
		return TableFile{}, false
	}
	ext := strings.TrimPrefix(path.Ext(name), ".")
	return TableFile{
		Name:       strings.TrimSuffix(path.Base(name), path.Ext(name)),
		Format:     ext,
		SourceFile: name,
		LocalPath:  localPath,
		SHA256:     sha,
		Size:       size,
	}, true
}

func calcManifestHash(tables []TableFile) (string, error) {
	type tableDigest struct {
		Name       string `json:"name"`
		Format     string `json:"format"`
		SourceFile string `json:"source_file"`
		SHA256     string `json:"sha256"`
		Size       int64  `json:"size"`
	}
	digest := make([]tableDigest, 0, len(tables))
	for _, table := range tables {
		digest = append(digest, tableDigest{
			Name:       table.Name,
			Format:     table.Format,
			SourceFile: table.SourceFile,
			SHA256:     table.SHA256,
			Size:       table.Size,
		})
	}
	data, err := json.Marshal(digest)
	if err != nil {
		return "", fmt.Errorf("marshal manifest digest: %w", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func isTableSchema(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".xml" || ext == ".proto"
}

func isNestedArchive(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".tgz") ||
		strings.HasSuffix(lower, ".tar.gz") ||
		strings.HasSuffix(lower, ".zip")
}

func isScriptFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".sh", ".bash", ".bat", ".cmd", ".ps1":
		return true
	default:
		return false
	}
}

func hasAllowedExtension(name string, allowed []string) bool {
	lower := strings.ToLower(name)
	for _, ext := range allowed {
		if strings.HasSuffix(lower, strings.ToLower(ext)) {
			return true
		}
	}
	return false
}
