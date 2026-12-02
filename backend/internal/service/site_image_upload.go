package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// SiteImageMaxBytes 是站点品牌图片（Logo 等）上传的大小上限。
const SiteImageMaxBytes = 2 << 20

var (
	ErrSiteImageStorageNotConfigured = infraerrors.BadRequest("SITE_IMAGE_STORAGE_NOT_CONFIGURED", "对象存储未配置，请先在「备份 → 图片存储」中填写 Bucket 与密钥")
	ErrSiteImagePublicURLRequired    = infraerrors.BadRequest("SITE_IMAGE_PUBLIC_URL_REQUIRED", "请先在「备份 → 图片存储」中配置公开访问地址（public_base_url），否则上传后只能得到会过期的临时链接")
	ErrSiteImageInvalid              = infraerrors.BadRequest("SITE_IMAGE_INVALID", "仅支持 PNG、JPG、GIF、WebP、SVG、ICO 图片，且不超过 2MB")
	ErrSiteImageUploadFailed         = infraerrors.ServiceUnavailable("SITE_IMAGE_UPLOAD_FAILED", "图片上传到对象存储失败")
)

// UploadSiteImage 把后台上传的站点图片写入对象存储（复用异步生图的 S3 兼容存储配置），
// 返回公开直链。设置里只保存这个 URL，不再把 base64 存库并内联进每个页面的 HTML。
func (s *ImageStorageSettingService) UploadSiteImage(ctx context.Context, filename string, data []byte) (string, error) {
	if s == nil || s.factory == nil {
		return "", ErrSiteImageStorageNotConfigured
	}
	if len(data) == 0 || len(data) > SiteImageMaxBytes {
		return "", ErrSiteImageInvalid
	}
	contentType, ext := detectSiteImageType(filename, data)
	if contentType == "" {
		return "", ErrSiteImageInvalid
	}

	cfg, err := s.effectiveConfig(ctx)
	if err != nil || cfg == nil || !cfg.IsConfigured() {
		return "", ErrSiteImageStorageNotConfigured
	}
	if strings.TrimSpace(cfg.PublicBaseURL) == "" {
		return "", ErrSiteImagePublicURLRequired
	}
	storage, err := s.factory(ctx, cfg)
	if err != nil {
		return "", ErrSiteImageStorageNotConfigured
	}

	// 内容哈希作文件名：同图重复上传幂等，换图即换 URL，CDN/浏览器可长期缓存。
	sum := sha256.Sum256(data)
	key := cfg.Prefix + "site/" + hex.EncodeToString(sum[:])[:20] + ext
	url, err := storage.Save(ctx, key, contentType, data)
	if err != nil {
		return "", ErrSiteImageUploadFailed.WithCause(err)
	}
	return url, nil
}

func detectSiteImageType(filename string, data []byte) (string, string) {
	switch strings.ToLower(path.Ext(filename)) {
	case ".svg":
		head := strings.ToLower(string(data[:min(len(data), 1024)]))
		if strings.Contains(head, "<svg") {
			return "image/svg+xml", ".svg"
		}
		return "", ""
	case ".ico":
		return "image/x-icon", ".ico"
	}
	switch ct := detectedImageContentType(data); ct {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return ct, extensionForContentType(ct)
	case "image/x-icon", "image/vnd.microsoft.icon":
		return "image/x-icon", ".ico"
	}
	return "", ""
}
