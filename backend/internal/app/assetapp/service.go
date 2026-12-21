package assetapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const (
	PermissionAssetRead      = "asset:library:read"
	PermissionAssetWrite     = "asset:library:write"
	PermissionPublishDept    = "asset:library:publish_dept"
	PermissionPublishCompany = "asset:library:publish_company"
	PermissionWorkspaceRead  = "project:workspace:read"
	PermissionWorkspaceWrite = "project:workspace:write"
)

// StorageError classifies infrastructure/storage failures inside asset upload & persistence flows
// without exposing raw storage paths, URLs, or credentials to HTTP callers.
type StorageError struct {
	Stage string
	Cause error
}

func (e *StorageError) Error() string {
	if e.Cause == nil {
		return "asset storage failure (" + e.Stage + ")"
	}
	return fmt.Sprintf("asset storage failure (%s): %v", e.Stage, e.Cause)
}

func (e *StorageError) Unwrap() error { return e.Cause }

type Service struct {
	store     Store
	uploads   UploadStore
	blob      BlobTransfer
	mirror    MediaMirror
	refFinder ReferenceFinder
	ids       IDGenerator
	wsChecker WorkspaceAccessChecker
}

func NewService(store Store, ids IDGenerator) *Service {
	svc := &Service{store: store, ids: ids}
	if us, ok := store.(UploadStore); ok {
		svc.uploads = us
	}
	return svc
}

func (s *Service) SetWorkspaceChecker(checker WorkspaceAccessChecker) {
	s.wsChecker = checker
}

func (s *Service) SetBlobTransfer(blob BlobTransfer) {
	s.blob = blob
}

func (s *Service) SetMediaMirror(mirror MediaMirror) {
	s.mirror = mirror
}

func (s *Service) SetUploadStore(uploads UploadStore) {
	s.uploads = uploads
}

func (s *Service) SetReferenceFinder(finder ReferenceFinder) {
	s.refFinder = finder
}

func (s *Service) ListAssetReferences(ctx context.Context, actor iam.SubjectContext, assetID string) ([]asset.AssetReference, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canReadAssets(actor) {
		return nil, iam.NewError(403, "permission_denied", "缺少企业资产读取权限")
	}
	id := strings.TrimSpace(assetID)
	if id == "" {
		return nil, asset.ErrValidation("id", "资产编号不能为空")
	}
	mgr, ok := s.store.(AssetManageStore)
	if !ok {
		return []asset.AssetReference{}, nil
	}
	item, err := mgr.GetAssetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, asset.ErrNotFound("未找到指定资产")
	}
	if !CanAccessAsset(actor, *item) {
		return nil, iam.NewError(403, "permission_denied", "当前账号无权读取该资产")
	}
	if s.refFinder == nil || strings.TrimSpace(item.MediaURL) == "" {
		return []asset.AssetReference{}, nil
	}
	refs, err := s.refFinder.FindAssetReferences(ctx, item.WorkspaceID, item.MediaURL)
	if err != nil {
		return nil, &StorageError{Stage: "list_references", Cause: err}
	}
	if refs == nil {
		return []asset.AssetReference{}, nil
	}
	return refs, nil
}

func (s *Service) checkWorkspaceAccess(ctx context.Context, actor iam.SubjectContext, workspaceID string) error {
	if s.wsChecker == nil || actor.Access.IsSuperAdmin {
		return nil
	}
	ws := strings.TrimSpace(workspaceID)
	if ws == "" {
		return nil
	}
	ok, err := s.wsChecker.CanAccessWorkspace(ctx, actor, ws)
	if err != nil {
		return err
	}
	if !ok {
		return iam.NewError(403, "permission_denied", "当前账号无权访问目标工作空间")
	}
	return nil
}

// CanAccessAsset evaluates the 5-level asset library visibility rules cleanly:
// 1: self (owner only), 2: group (owner or shared group member),
// 3: dept (owner or same primary dept), 4: dept_and_children (subtree), 5: company (all users).
func CanAccessAsset(actor iam.SubjectContext, item asset.Asset) bool {
	if actor.Access.IsSuperAdmin {
		return true
	}
	if actor.UserID != "" && actor.UserID == item.OwnerUserID {
		return true
	}
	switch item.ScopeLevel {
	case int(iam.ScopeSelf):
		return false
	case int(iam.ScopeGroup):
		return item.GroupID != nil && *item.GroupID != "" && slices.Contains(actor.GroupIDs, *item.GroupID)
	case int(iam.ScopeDept):
		return actor.PrimaryDeptID != "" && actor.PrimaryDeptID == item.DeptID
	case int(iam.ScopeDeptAndChildren):
		if actor.PrimaryDeptID != "" && actor.PrimaryDeptID == item.DeptID {
			return true
		}
		return actor.PrimaryDeptPath != "" && item.DeptAncestorsPath != "" &&
			iam.IsDescendantOrSelf(actor.PrimaryDeptPath, item.DeptAncestorsPath)
	case int(iam.ScopeAllPublic):
		return true
	default:
		return false
	}
}

func (s *Service) newID(prefix string) (string, error) {
	if s.ids == nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano()), nil
	}
	tok, err := s.ids.NewToken()
	if err != nil {
		return "", err
	}
	if len(tok) > 12 {
		tok = tok[:12]
	}
	return prefix + "_" + tok, nil
}

func canReadAssets(actor iam.SubjectContext) bool {
	return iam.HasPermission(actor.Access, PermissionAssetRead) ||
		iam.HasPermission(actor.Access, PermissionAssetWrite) ||
		iam.HasPermission(actor.Access, PermissionWorkspaceRead) ||
		iam.HasPermission(actor.Access, PermissionWorkspaceWrite)
}

func canWriteAssets(actor iam.SubjectContext) bool {
	return iam.HasPermission(actor.Access, PermissionAssetWrite) ||
		iam.HasPermission(actor.Access, PermissionWorkspaceWrite)
}

func (s *Service) ListAssets(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]asset.Asset, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canReadAssets(actor) {
		return nil, iam.NewError(403, "permission_denied", "缺少企业资产库读取权限")
	}
	wsID := strings.TrimSpace(workspaceID)
	if err := s.checkWorkspaceAccess(ctx, actor, wsID); err != nil {
		return nil, err
	}
	all, err := s.store.ListAssets(ctx, wsID)
	if err != nil {
		return nil, err
	}
	if actor.Access.IsSuperAdmin {
		if all == nil {
			return []asset.Asset{}, nil
		}
		return all, nil
	}
	visible := make([]asset.Asset, 0, len(all))
	for _, item := range all {
		if CanAccessAsset(actor, item) {
			visible = append(visible, item)
		}
	}
	return visible, nil
}

func (s *Service) AuthorizeMediaKey(ctx context.Context, actor iam.SubjectContext, key string) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if actor.Access.IsSuperAdmin {
		return nil
	}
	if !canReadAssets(actor) {
		return iam.NewError(403, "permission_denied", "缺少企业资产读取权限")
	}
	if lookup, ok := s.store.(MediaLookupStore); ok {
		item, err := lookup.GetAssetByMediaKey(ctx, key)
		if err != nil {
			return err
		}
		if item != nil {
			if !CanAccessAsset(actor, *item) {
				return iam.NewError(403, "permission_denied", "当前账号无权读取该资产媒体")
			}
			return nil
		}
	}
	// Fallback when no asset row matches (e.g. direct path assets/<workspaceID>/...): verify workspace membership.
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(key), "/"), "/")
	if len(parts) >= 3 && parts[0] == "assets" && parts[1] != "" {
		return s.checkWorkspaceAccess(ctx, actor, parts[1])
	}
	return nil
}

func (s *Service) resolveScopeAndPlacement(
	ctx context.Context,
	actor iam.SubjectContext,
	workspaceID string,
	groupID *string,
	scopeCode string,
	scopeLevel int,
) (wsID string, deptID string, resolvedGroup *string, resolvedLevel int, resolvedCode string, err error) {
	wsID = strings.TrimSpace(workspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	if err = s.checkWorkspaceAccess(ctx, actor, wsID); err != nil {
		return "", "", nil, 0, "", err
	}
	if groupID != nil && strings.TrimSpace(*groupID) != "" {
		g := strings.TrimSpace(*groupID)
		if !actor.Access.IsSuperAdmin && !slices.Contains(actor.GroupIDs, g) {
			return "", "", nil, 0, "", iam.NewError(403, "permission_denied", "当前账号不属于目标项目组")
		}
		resolvedGroup = &g
	}
	deptID = actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	resolvedLevel = asset.ScopeLevelFromCode(scopeCode, scopeLevel)
	if resolvedLevel < 1 || resolvedLevel > 5 {
		return "", "", nil, 0, "", asset.ErrValidation("scope_level", "数据可见范围必须在 1 到 5 之间")
	}
	resolvedCode = asset.ScopeCodeFromLevel(resolvedLevel)
	if resolvedLevel == int(iam.ScopeGroup) && resolvedGroup == nil {
		return "", "", nil, 0, "", asset.ErrValidation("group_id", "项目组范围资产必须指定项目组")
	}
	if (resolvedLevel == int(iam.ScopeDept) || resolvedLevel == int(iam.ScopeDeptAndChildren)) &&
		!iam.HasPermission(actor.Access, PermissionPublishDept) {
		return "", "", nil, 0, "", iam.NewError(403, "permission_denied", "缺少向本部门发布资产权限")
	}
	if resolvedLevel == int(iam.ScopeAllPublic) &&
		!iam.HasPermission(actor.Access, PermissionPublishCompany) {
		return "", "", nil, 0, "", iam.NewError(403, "permission_denied", "缺少向全公司公开资产库发布权限")
	}
	return wsID, deptID, resolvedGroup, resolvedLevel, resolvedCode, nil
}

func deriveStorageKeyFromMediaURL(mediaURL string) string {
	const prefix = "/api/v1/media/"
	trimmed := strings.TrimSpace(mediaURL)
	if idx := strings.Index(trimmed, prefix); idx >= 0 {
		return strings.TrimPrefix(trimmed[idx+len(prefix):], "/")
	}
	return ""
}

func (s *Service) CreateAsset(ctx context.Context, actor iam.SubjectContext, in CreateAssetInput) (*asset.Asset, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canWriteAssets(actor) {
		return nil, iam.NewError(403, "permission_denied", "缺少企业资产保存权限")
	}
	wsID, deptID, groupID, scopeLevel, scopeCode, err := s.resolveScopeAndPlacement(ctx, actor, in.WorkspaceID, in.GroupID, in.ScopeCode, in.ScopeLevel)
	if err != nil {
		return nil, err
	}
	id, err := s.newID("ast")
	if err != nil {
		return nil, err
	}
	mediaURL := strings.TrimSpace(in.MediaURL)
	storageKey := strings.TrimSpace(in.StorageKey)
	shaRaw := in.SHA256
	sizeBytes := in.SizeBytes
	contentType := strings.TrimSpace(in.ContentType)
	if s.mirror != nil && (strings.HasPrefix(mediaURL, "http://") || strings.HasPrefix(mediaURL, "https://")) {
		mirrored, mirrorErr := s.mirror.MirrorExternalMedia(ctx, wsID, id, mediaURL)
		if mirrorErr != nil {
			return nil, asset.ErrValidation("media_url", "无法转存外部媒体地址，请确认链接未过期或重新上传本地文件")
		}
		mediaURL = strings.TrimSpace(mirrored.MediaURL)
		storageKey = strings.TrimSpace(mirrored.StorageKey)
		if mirrored.SHA256 != "" {
			shaRaw = mirrored.SHA256
		}
		if mirrored.SizeBytes > 0 {
			sizeBytes = mirrored.SizeBytes
		}
		if mirrored.ContentType != "" {
			contentType = strings.TrimSpace(mirrored.ContentType)
		}
	}
	if storageKey == "" {
		storageKey = deriveStorageKeyFromMediaURL(mediaURL)
	}
	sha, err := asset.NormalizeSHA256(shaRaw)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	rec := asset.Asset{
		ID:                id,
		WorkspaceID:       wsID,
		OwnerUserID:       actor.UserID,
		DeptID:            deptID,
		DeptAncestorsPath: actor.PrimaryDeptPath,
		GroupID:           groupID,
		ScopeLevel:        scopeLevel,
		ScopeCode:         scopeCode,
		Kind:              in.Kind,
		Name:              in.Name,
		MediaURL:          mediaURL,
		StorageKey:        storageKey,
		SHA256:            sha,
		SizeBytes:         sizeBytes,
		ContentType:       contentType,
		Meta:              strings.TrimSpace(in.Meta),
		LockedVersion:     1,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := asset.ValidateAsset(&rec); err != nil {
		return nil, err
	}
	return s.store.CreateAsset(ctx, rec)
}

func (s *Service) requireUploadDeps() error {
	if s.uploads == nil || s.blob == nil {
		return iam.NewError(503, "storage_unavailable", "分片上传存储尚未配置")
	}
	return nil
}

func (s *Service) canControlUpload(actor iam.SubjectContext, sess *asset.UploadSession) bool {
	if actor.Access.IsSuperAdmin {
		return true
	}
	return actor.UserID != "" && sess.OwnerUserID == actor.UserID
}

func (s *Service) InitUpload(ctx context.Context, actor iam.SubjectContext, in InitUploadInput) (*asset.UploadSessionDetail, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canWriteAssets(actor) {
		return nil, iam.NewError(403, "permission_denied", "缺少企业资产上传权限")
	}
	if err := s.requireUploadDeps(); err != nil {
		return nil, err
	}
	if !asset.IsValidKind(in.Kind) {
		return nil, asset.ErrValidation("kind", "资产类型必须为 character、scene、prop、brand、audio、image 或 video")
	}
	filename := filepath.Base(strings.TrimSpace(in.Filename))
	if filename == "" || filename == "." || filename == "/" {
		return nil, asset.ErrValidation("filename", "上传文件名不能为空")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = filename
	}
	if in.TotalSize <= 0 || in.TotalSize > asset.MaxUploadTotalSize {
		return nil, asset.ErrValidation("total_size", "文件大小必须大于 0 且不超过 1GiB")
	}
	chunkSize := in.ChunkSize
	if chunkSize == 0 {
		chunkSize = asset.DefaultUploadChunkSize
	}
	if chunkSize < 1 || chunkSize > asset.MaxUploadChunkSize {
		return nil, asset.ErrValidation("chunk_size", "分片大小必须在 1B 到 32MiB 之间")
	}
	totalParts64 := (in.TotalSize + int64(chunkSize) - 1) / int64(chunkSize)
	if totalParts64 < 1 || totalParts64 > 10000 {
		return nil, asset.ErrValidation("total_parts", "分片数量超出限制（1..10000）")
	}
	expectedSHA, err := asset.NormalizeSHA256(in.ExpectedSHA256)
	if err != nil {
		return nil, err
	}
	wsID, deptID, groupID, scopeLevel, scopeCode, err := s.resolveScopeAndPlacement(ctx, actor, in.WorkspaceID, in.GroupID, in.ScopeCode, in.ScopeLevel)
	if err != nil {
		return nil, err
	}
	uploadID, err := s.newID("upl")
	if err != nil {
		return nil, err
	}
	ct := strings.TrimSpace(in.ContentType)
	if ct == "" {
		ct = "application/octet-stream"
	}
	now := time.Now().UTC()
	sess := asset.UploadSession{
		ID:                uploadID,
		WorkspaceID:       wsID,
		OwnerUserID:       actor.UserID,
		DeptID:            deptID,
		DeptAncestorsPath: actor.PrimaryDeptPath,
		GroupID:           groupID,
		ScopeLevel:        scopeLevel,
		ScopeCode:         scopeCode,
		AssetKind:         in.Kind,
		AssetName:         name,
		Filename:          filename,
		ContentType:       ct,
		TotalSize:         in.TotalSize,
		ChunkSize:         chunkSize,
		TotalParts:        int(totalParts64),
		ExpectedSHA256:    expectedSHA,
		StorageKey:        fmt.Sprintf("uploads/%s/%s", wsID, uploadID),
		Status:            asset.UploadStatusUploading,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	created, err := s.uploads.CreateUploadSession(ctx, sess)
	if err != nil {
		return nil, err
	}
	return &asset.UploadSessionDetail{
		Session:       *created,
		UploadedParts: []asset.UploadPart{},
	}, nil
}

func (s *Service) GetUpload(ctx context.Context, actor iam.SubjectContext, uploadID string) (*asset.UploadSessionDetail, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if err := s.requireUploadDeps(); err != nil {
		return nil, err
	}
	sess, err := s.uploads.GetUploadSession(ctx, strings.TrimSpace(uploadID))
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, iam.NewError(404, "not_found", "上传会话不存在")
	}
	if !s.canControlUpload(actor, sess) {
		return nil, iam.NewError(403, "permission_denied", "当前账号无权查看该上传会话")
	}
	parts, err := s.uploads.ListUploadParts(ctx, sess.ID)
	if err != nil {
		return nil, err
	}
	if parts == nil {
		parts = []asset.UploadPart{}
	}
	detail := &asset.UploadSessionDetail{Session: *sess, UploadedParts: parts}
	if sess.AssetID != "" {
		if mgr, ok := s.store.(AssetManageStore); ok {
			if a, err := mgr.GetAssetByID(ctx, sess.AssetID); err == nil && a != nil {
				detail.Asset = a
			}
		}
	}
	return detail, nil
}

func expectedPartSize(sess *asset.UploadSession, partNumber int) int64 {
	if partNumber < sess.TotalParts {
		return int64(sess.ChunkSize)
	}
	return sess.TotalSize - int64(partNumber-1)*int64(sess.ChunkSize)
}

func (s *Service) UploadPart(ctx context.Context, actor iam.SubjectContext, uploadID string, partNumber int, expectedSHA string, body io.Reader) (*asset.UploadPart, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canWriteAssets(actor) {
		return nil, iam.NewError(403, "permission_denied", "缺少企业资产上传权限")
	}
	if err := s.requireUploadDeps(); err != nil {
		return nil, err
	}
	if body == nil {
		return nil, asset.ErrValidation("body", "分片内容不能为空")
	}
	normSHA, err := asset.NormalizeSHA256(expectedSHA)
	if err != nil {
		return nil, err
	}
	sess, err := s.uploads.GetUploadSession(ctx, strings.TrimSpace(uploadID))
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, iam.NewError(404, "not_found", "上传会话不存在")
	}
	if !s.canControlUpload(actor, sess) {
		return nil, iam.NewError(403, "permission_denied", "当前账号无权写入该上传会话")
	}
	if sess.Status == asset.UploadStatusCancelled || sess.Status == asset.UploadStatusCompleted {
		return nil, iam.NewError(409, "upload_closed", "上传会话已结束，无法继续写入分片")
	}
	if partNumber < 1 || partNumber > sess.TotalParts {
		return nil, asset.ErrValidation("part_number", fmt.Sprintf("分片序号必须在 1 到 %d 之间", sess.TotalParts))
	}
	wantSize := expectedPartSize(sess, partNumber)

	tmpFile, err := os.CreateTemp("", "studio-part-*")
	if err != nil {
		return nil, &StorageError{Stage: "temp_file", Cause: err}
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmpFile, hasher), io.LimitReader(body, wantSize+1))
	if err != nil {
		return nil, &StorageError{Stage: "temp_file", Cause: err}
	}
	if written != wantSize {
		return nil, asset.ErrValidation("part_size", fmt.Sprintf("分片 #%d 大小应为 %d 字节，实际收到 %d 字节", partNumber, wantSize, written))
	}
	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if normSHA != "" && normSHA != actualSHA {
		return nil, asset.ErrValidation("chunk_sha256", fmt.Sprintf("分片 #%d SHA-256 校验失败", partNumber))
	}
	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		return nil, &StorageError{Stage: "temp_file", Cause: err}
	}
	partKey := fmt.Sprintf("%s/part_%05d", sess.StorageKey, partNumber)
	if _, err := s.blob.PutStream(ctx, partKey, tmpFile, "application/octet-stream"); err != nil {
		return nil, &StorageError{Stage: "blob_put", Cause: err}
	}
	part := asset.UploadPart{
		UploadID:   sess.ID,
		PartNumber: partNumber,
		ByteOffset: int64(partNumber-1) * int64(sess.ChunkSize),
		SizeBytes:  written,
		SHA256:     actualSHA,
		StorageKey: partKey,
		CreatedAt:  time.Now().UTC(),
	}
	savedPart, err := s.uploads.UpsertUploadPart(ctx, part)
	if err != nil {
		return nil, &StorageError{Stage: "db_write", Cause: err}
	}
	return savedPart, nil
}

func sniffMediaContentType(head []byte, fallback string) string {
	switch {
	case len(head) >= 8 && bytes.Equal(head[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return "image/png"
	case len(head) >= 3 && head[0] == 0xff && head[1] == 0xd8 && head[2] == 0xff:
		return "image/jpeg"
	case len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return "image/webp"
	case len(head) >= 6 && (bytes.HasPrefix(head, []byte("GIF87a")) || bytes.HasPrefix(head, []byte("GIF89a"))):
		return "image/gif"
	case len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WAVE")):
		return "audio/wav"
	case len(head) >= 4 && bytes.Equal(head[:4], []byte("OggS")):
		return "audio/ogg"
	case (len(head) >= 3 && bytes.Equal(head[:3], []byte("ID3"))) || (len(head) >= 2 && head[0] == 0xff && (head[1]&0xe0) == 0xe0):
		return "audio/mpeg"
	case len(head) >= 4 && bytes.Equal(head[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return "video/webm"
	case len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		if bytes.Equal(head[8:12], []byte("M4A ")) {
			return "audio/mp4"
		}
		return "video/mp4"
	}
	trimmed := strings.TrimSpace(strings.Split(fallback, ";")[0])
	if trimmed != "" {
		return trimmed
	}
	return "application/octet-stream"
}

func (s *Service) CompleteUpload(ctx context.Context, actor iam.SubjectContext, uploadID string) (*asset.Asset, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canWriteAssets(actor) {
		return nil, iam.NewError(403, "permission_denied", "缺少企业资产上传权限")
	}
	if err := s.requireUploadDeps(); err != nil {
		return nil, err
	}
	sess, err := s.uploads.GetUploadSession(ctx, strings.TrimSpace(uploadID))
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, iam.NewError(404, "not_found", "上传会话不存在")
	}
	if !s.canControlUpload(actor, sess) {
		return nil, iam.NewError(403, "permission_denied", "当前账号无权提交该上传会话")
	}
	if sess.Status == asset.UploadStatusCompleted && sess.AssetID != "" {
		if mgr, ok := s.store.(AssetManageStore); ok {
			if existing, err := mgr.GetAssetByID(ctx, sess.AssetID); err == nil && existing != nil {
				return existing, nil
			}
		}
	}
	if sess.Status == asset.UploadStatusCancelled {
		return nil, iam.NewError(409, "upload_closed", "上传会话已取消")
	}
	parts, err := s.uploads.ListUploadParts(ctx, sess.ID)
	if err != nil {
		return nil, err
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].PartNumber < parts[j].PartNumber })
	if len(parts) != sess.TotalParts {
		return nil, asset.ErrValidation("parts", fmt.Sprintf("分片尚未传完：已上传 %d / %d", len(parts), sess.TotalParts))
	}
	var sumSize int64
	for idx, p := range parts {
		wantNum := idx + 1
		if p.PartNumber != wantNum {
			return nil, asset.ErrValidation("parts", fmt.Sprintf("缺少分片 #%d", wantNum))
		}
		if p.SizeBytes != expectedPartSize(sess, wantNum) {
			return nil, asset.ErrValidation("parts", fmt.Sprintf("分片 #%d 大小不匹配", wantNum))
		}
		sumSize += p.SizeBytes
	}
	if sumSize != sess.TotalSize {
		return nil, asset.ErrValidation("total_size", fmt.Sprintf("总字节数不匹配：期望 %d，实际 %d", sess.TotalSize, sumSize))
	}

	tmpMerged, err := os.CreateTemp("", "studio-merged-*")
	if err != nil {
		return nil, &StorageError{Stage: "temp_file", Cause: err}
	}
	tmpPath := tmpMerged.Name()
	defer func() {
		_ = tmpMerged.Close()
		_ = os.Remove(tmpPath)
	}()

	hasher := sha256.New()
	var totalCopied int64
	headBuf := make([]byte, 0, 512)
	for _, p := range parts {
		rc, err := s.blob.GetStream(ctx, p.StorageKey)
		if err != nil {
			return nil, &StorageError{Stage: "blob_get", Cause: err}
		}
		buf := make([]byte, 32*1024)
		for {
			n, rErr := rc.Read(buf)
			if n > 0 {
				if len(headBuf) < 512 {
					take := 512 - len(headBuf)
					if n < take {
						take = n
					}
					headBuf = append(headBuf, buf[:take]...)
				}
				if _, wErr := tmpMerged.Write(buf[:n]); wErr != nil {
					_ = rc.Close()
					return nil, &StorageError{Stage: "temp_file", Cause: wErr}
				}
				_, _ = hasher.Write(buf[:n])
				totalCopied += int64(n)
			}
			if rErr == io.EOF {
				break
			}
			if rErr != nil {
				_ = rc.Close()
				return nil, &StorageError{Stage: "blob_get", Cause: rErr}
			}
		}
		_ = rc.Close()
	}
	if totalCopied != sess.TotalSize {
		return nil, asset.ErrValidation("total_size", "合并文件长度与声明大小不一致")
	}
	finalSHA := hex.EncodeToString(hasher.Sum(nil))
	if sess.ExpectedSHA256 != "" && sess.ExpectedSHA256 != finalSHA {
		_ = s.uploads.UpdateUploadSessionStatus(ctx, sess.ID, asset.UploadStatusFailed, time.Now().UTC())
		return nil, asset.ErrValidation("expected_sha256", "完整文件 SHA-256 与预期摘要不一致")
	}
	if _, err := tmpMerged.Seek(0, io.SeekStart); err != nil {
		return nil, &StorageError{Stage: "temp_file", Cause: err}
	}

	resolvedCT := sniffMediaContentType(headBuf, sess.ContentType)
	assetID, err := s.newID("ast")
	if err != nil {
		return nil, err
	}
	ext := asset.ExtensionForMedia(sess.Filename, resolvedCT)
	finalKey := fmt.Sprintf("assets/%s/%s/v1%s", sess.WorkspaceID, assetID, ext)
	if _, err := s.blob.PutStream(ctx, finalKey, tmpMerged, resolvedCT); err != nil {
		_ = s.uploads.UpdateUploadSessionStatus(ctx, sess.ID, asset.UploadStatusFailed, time.Now().UTC())
		return nil, &StorageError{Stage: "blob_put", Cause: err}
	}
	// Verify object exists and matches size before persisting the asset record & version.
	objInfo, err := s.blob.Stat(ctx, finalKey)
	if err != nil || objInfo.SizeBytes != sess.TotalSize {
		_ = s.blob.Delete(ctx, finalKey)
		_ = s.uploads.UpdateUploadSessionStatus(ctx, sess.ID, asset.UploadStatusFailed, time.Now().UTC())
		if err != nil {
			return nil, &StorageError{Stage: "blob_stat", Cause: err}
		}
		return nil, &StorageError{Stage: "blob_stat", Cause: fmt.Errorf("size mismatch: got %d want %d", objInfo.SizeBytes, sess.TotalSize)}
	}

	now := time.Now().UTC()
	finalAsset := asset.Asset{
		ID:                assetID,
		WorkspaceID:       sess.WorkspaceID,
		OwnerUserID:       sess.OwnerUserID,
		DeptID:            sess.DeptID,
		DeptAncestorsPath: sess.DeptAncestorsPath,
		GroupID:           sess.GroupID,
		ScopeLevel:        sess.ScopeLevel,
		ScopeCode:         asset.ScopeCodeFromLevel(sess.ScopeLevel),
		Kind:              sess.AssetKind,
		Name:              sess.AssetName,
		MediaURL:          "/api/v1/media/" + finalKey,
		StorageKey:        finalKey,
		SHA256:            finalSHA,
		SizeBytes:         sess.TotalSize,
		ContentType:       resolvedCT,
		Meta:              fmt.Sprintf("uploaded:%s:%d", sess.Filename, sess.TotalSize),
		LockedVersion:     1,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	version := asset.AssetVersion{
		AssetID:     assetID,
		Version:     1,
		MediaURL:    finalAsset.MediaURL,
		StorageKey:  finalKey,
		SHA256:      finalSHA,
		SizeBytes:   sess.TotalSize,
		ContentType: resolvedCT,
		CreatedBy:   actor.UserID,
		CreatedAt:   now,
	}
	saved, err := s.uploads.CompleteUploadSession(ctx, sess.ID, finalAsset, version)
	if err != nil {
		_ = s.blob.Delete(ctx, finalKey)
		return nil, &StorageError{Stage: "db_write", Cause: err}
	}
	for _, p := range parts {
		_ = s.blob.Delete(ctx, p.StorageKey)
	}
	return saved, nil
}

func (s *Service) CancelUpload(ctx context.Context, actor iam.SubjectContext, uploadID string) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if err := s.requireUploadDeps(); err != nil {
		return err
	}
	sess, err := s.uploads.GetUploadSession(ctx, strings.TrimSpace(uploadID))
	if err != nil {
		return err
	}
	if sess == nil {
		return iam.NewError(404, "not_found", "上传会话不存在")
	}
	if !s.canControlUpload(actor, sess) {
		return iam.NewError(403, "permission_denied", "当前账号无权取消该上传会话")
	}
	if sess.Status == asset.UploadStatusCompleted {
		return iam.NewError(409, "upload_closed", "上传已完成，无法取消")
	}
	parts, _ := s.uploads.ListUploadParts(ctx, sess.ID)
	if err := s.uploads.UpdateUploadSessionStatus(ctx, sess.ID, asset.UploadStatusCancelled, time.Now().UTC()); err != nil {
		return err
	}
	for _, p := range parts {
		_ = s.blob.Delete(ctx, p.StorageKey)
	}
	return nil
}

func (s *Service) DeleteAsset(ctx context.Context, actor iam.SubjectContext, assetID string) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canWriteAssets(actor) {
		return iam.NewError(403, "permission_denied", "缺少企业资产删除权限")
	}
	mgr, ok := s.store.(AssetManageStore)
	if !ok {
		return iam.NewError(503, "storage_unavailable", "资产删除功能尚未配置")
	}
	target, err := mgr.GetAssetByID(ctx, strings.TrimSpace(assetID))
	if err != nil {
		return err
	}
	if target == nil {
		return iam.NewError(404, "not_found", "资产不存在")
	}
	if !actor.Access.IsSuperAdmin && target.OwnerUserID != actor.UserID {
		return iam.NewError(403, "permission_denied", "仅资产创建者或超级管理员可删除该资产")
	}
	if err := s.checkWorkspaceAccess(ctx, actor, target.WorkspaceID); err != nil {
		return err
	}
	if err := mgr.DeleteAsset(ctx, target.ID); err != nil {
		return err
	}
	if s.blob != nil && target.StorageKey != "" {
		_ = s.blob.Delete(ctx, target.StorageKey)
	}
	return nil
}
