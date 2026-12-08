package connectors

import (
	"context"
	"strconv"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/douyin"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/douyincli"
)

// DouyinDriver wraps the official douyin-open-cli Runner & Installer inside the unified Connector Hub.
type DouyinDriver struct {
	runner    *douyincli.Runner
	installer *douyincli.Installer
	meta      connector.Meta
}

func NewDouyinDriver(runner *douyincli.Runner, installer *douyincli.Installer) *DouyinDriver {
	return &DouyinDriver{
		runner:    runner,
		installer: installer,
		meta: connector.Meta{
			Code:          "douyin",
			Name:          "抖音开放平台",
			Vendor:        "ByteDance Douyin",
			Category:      "short_video",
			Description:   "通过官方 SHA-256 校验安装的 douyin-open-cli 完成多用户隔离扫码鉴权、个人作品/收藏读取、高清口播逐字稿提取与剪映发布衔接。",
			AuthMode:      "qr_oauth",
			InstallMethod: "official_sha256_binary",
			DocsURL:       "https://developer.open-douyin.com/",
			Capabilities: []string{
				"auth.qr_login",
				"video.list",
				"video.text",
				"user.favorites",
				"editor.jianying_publish_prep",
			},
			ResourceKinds:  []string{"videos", "favorites"},
			SkillSlug:      "douyin-assistant",
			EnvOverrideKey: "DOUYIN_CLI_BIN",
		},
	}
}

func (d *DouyinDriver) Meta() connector.Meta { return d.meta }

func mapDouyinErr(err error) error {
	if err == nil {
		return nil
	}
	if dErr, ok := err.(*douyin.Error); ok {
		return connector.NewFieldError(dErr.HTTPStatus, dErr.Code, dErr.Message, dErr.Field)
	}
	return err
}

func (d *DouyinDriver) Status(ctx context.Context, userSegment string, cfg connector.ConfigState) (connector.StatusReport, error) {
	rep := connector.StatusReport{
		Meta:              d.meta,
		Enabled:           cfg.Enabled,
		BinaryOverride:    cfg.BinaryOverride,
		AuthIsolationMode: "per_user_auth_dir",
		PrereqHint:        "官方 Linux/Windows 发行包支持一键 SHA-256 下载部署，无需额外 Node/Python 依赖。",
	}
	if d.runner != nil {
		installed, binPath, ver, skillOK, skillPath, writeReady := d.runner.BinaryStatus(ctx)
		rep.Installed = installed
		rep.BinaryPath = binPath
		rep.Version = ver
		rep.SkillInstalled = skillOK
		rep.SkillPath = skillPath
		rep.WritePublishReady = writeReady
		if installed && cfg.Enabled {
			if st, err := d.runner.AuthStatus(ctx, userSegment); err == nil {
				rep.LoggedIn = st.LoggedIn
				rep.CredentialStatus = st.CredentialStatus
				rep.AccountLabel = st.OpenID
				rep.ExpiresAt = st.ExpiresAt
			}
		}
	}
	if d.installer != nil {
		if latest, err := d.installer.CheckLatestVersion(ctx); err == nil && latest != "" {
			rep.LatestVersion = latest
			if rep.Installed && rep.Version != "" && rep.Version != latest {
				rep.UpdateAvailable = true
			}
		}
	}
	if !rep.Installed {
		rep.Message = "尚未在服务端部署 douyin-open-cli，可在后台一键 SHA-256 官方校验安装。"
	}
	return rep, nil
}

func (d *DouyinDriver) InstallOrUpgrade(ctx context.Context, cfg connector.ConfigState) (connector.StatusReport, error) {
	if d.installer == nil {
		return connector.StatusReport{}, connector.NewError(503, "installer_unavailable", "抖音 CLI 安装器尚未启用")
	}
	ver, binPath, skillPath, err := d.installer.InstallOrUpdate(ctx)
	if err != nil {
		return connector.StatusReport{}, mapDouyinErr(err)
	}
	st, stErr := d.Status(ctx, "", cfg)
	if stErr != nil {
		st = connector.StatusReport{Meta: d.meta, Enabled: cfg.Enabled, Installed: true}
	}
	st.Installed = true
	st.Version = ver
	st.BinaryPath = binPath
	if skillPath != "" {
		st.SkillInstalled = true
		st.SkillPath = skillPath
	}
	st.UpdateAvailable = false
	st.Message = "官方 douyin-open-cli 已通过 SHA-256 校验并安装成功"
	return st, nil
}

func (d *DouyinDriver) BeginAuth(ctx context.Context, userSegment string, _ connector.ConfigState, in connector.AuthBeginInput) (connector.AuthBeginResult, error) {
	if d.runner == nil {
		return connector.AuthBeginResult{}, connector.NewError(503, "connector_cli_not_installed", "抖音 CLI 运行时尚未启用")
	}
	res, err := d.runner.BeginAuth(ctx, userSegment, in.Force)
	if err != nil {
		return connector.AuthBeginResult{}, mapDouyinErr(err)
	}
	return connector.AuthBeginResult{
		Status:       res.Status,
		QRDataURI:    res.QRDataURI,
		ExpiresAt:    res.ExpiresAt,
		AccountLabel: res.OpenID,
		Instructions: res.Instructions,
		GuideURL:     res.GuideURL,
	}, nil
}

func (d *DouyinDriver) CompleteAuth(ctx context.Context, userSegment string, _ connector.ConfigState) (connector.AuthCompleteResult, error) {
	if d.runner == nil {
		return connector.AuthCompleteResult{}, connector.NewError(503, "connector_cli_not_installed", "抖音 CLI 运行时尚未启用")
	}
	res, err := d.runner.CompleteAuth(ctx, userSegment)
	if err != nil {
		return connector.AuthCompleteResult{}, mapDouyinErr(err)
	}
	return connector.AuthCompleteResult{
		Status:            res.Status,
		LoggedIn:          res.LoggedIn,
		AccountLabel:      res.OpenID,
		ExpiresAt:         res.ExpiresAt,
		RetryAfterSeconds: res.RetryAfterSeconds,
		Message:           res.Message,
	}, nil
}

func (d *DouyinDriver) Logout(ctx context.Context, userSegment string, _ connector.ConfigState) error {
	if d.runner == nil {
		return connector.NewError(503, "connector_cli_not_installed", "抖音 CLI 运行时尚未启用")
	}
	return mapDouyinErr(d.runner.Logout(ctx, userSegment))
}

func (d *DouyinDriver) ListResources(ctx context.Context, userSegment string, _ connector.ConfigState, q connector.ResourceQuery) (connector.ResourceListResult, error) {
	if d.runner == nil {
		return connector.ResourceListResult{}, connector.NewError(503, "connector_cli_not_installed", "抖音 CLI 运行时尚未启用")
	}
	cursorVal, _ := strconv.ParseInt(strings.TrimSpace(q.Cursor), 10, 64)
	var raw douyin.VideoListResult
	var err error
	if strings.EqualFold(strings.TrimSpace(q.Kind), "favorites") {
		raw, err = d.runner.ListFavorites(ctx, userSegment, q.Count, cursorVal)
	} else {
		raw, err = d.runner.ListVideos(ctx, userSegment, q.Count, cursorVal)
	}
	if err != nil {
		return connector.ResourceListResult{}, mapDouyinErr(err)
	}
	items := make([]connector.ResourceItem, 0, len(raw.Items))
	for _, it := range raw.Items {
		kind := "video"
		if strings.EqualFold(q.Kind, "favorites") {
			kind = "favorite_video"
		}
		items = append(items, connector.ResourceItem{
			ID:        it.ItemID,
			Kind:      kind,
			Title:     it.Title,
			CoverURL:  it.CoverURL,
			SourceURL: it.ShareURL,
			Text:      it.HighQualityText,
			MediaType: it.MediaType,
			Metrics: map[string]int{
				"play_count":    int(it.PlayCount),
				"digg_count":    int(it.DiggCount),
				"comment_count": int(it.CommentCount),
				"share_count":   int(it.ShareCount),
			},
		})
	}
	nextCur := ""
	if raw.Cursor > 0 {
		nextCur = strconv.FormatInt(raw.Cursor, 10)
	}
	return connector.ResourceListResult{
		Items:      items,
		NextCursor: nextCur,
		HasMore:    raw.HasMore,
	}, nil
}

func (d *DouyinDriver) ReadResource(ctx context.Context, userSegment string, _ connector.ConfigState, id, _ string) (connector.ResourceContent, error) {
	if d.runner == nil {
		return connector.ResourceContent{}, connector.NewError(503, "connector_cli_not_installed", "抖音 CLI 运行时尚未启用")
	}
	res, err := d.runner.ExtractVideoText(ctx, userSegment, id)
	if err != nil {
		return connector.ResourceContent{}, mapDouyinErr(err)
	}
	return connector.ResourceContent{
		ID:   res.ItemID,
		Kind: "video_transcript",
		Text: res.HighQualityText,
	}, nil
}

func (d *DouyinDriver) PreparePublish(ctx context.Context, _ connector.ConfigState, in connector.PublishPrepInput) (connector.PublishPrepPlan, error) {
	installed, _, _, _, _, writeReady := d.runner.BinaryStatus(ctx)
	plan, err := douyin.BuildPublishPrepPlan(douyin.PublishPrepInput{
		ProjectID:   in.ProjectID,
		Title:       in.Title,
		Description: in.Description,
		Hashtags:    in.Hashtags,
		Width:       in.Width,
		Height:      in.Height,
		DurationSec: in.DurationSec,
		MediaURL:    in.MediaURL,
	}, installed, writeReady)
	if err != nil {
		return connector.PublishPrepPlan{}, mapDouyinErr(err)
	}
	return connector.PublishPrepPlan{
		Title:             plan.Title,
		FormattedCaption:  plan.FormattedCaption,
		AspectRatio:       plan.AspectRatio,
		SpecCompatible:    plan.SpecCompatible,
		Warnings:          plan.Warnings,
		CLICapabilityMode: plan.CLICapabilityMode,
		RecommendedFlow:   plan.RecommendedFlow,
		JianyingReady:     plan.JianyingReady,
		DryRunCommand:     plan.DryRunCommand,
	}, nil
}
