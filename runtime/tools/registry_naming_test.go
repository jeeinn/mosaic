package tools

import (
	"testing"
	"time"
)

func TestDeriveArtifactName(t *testing.T) {
	now := time.Date(2026, 12, 15, 15, 3, 12, 0, time.Local)
	cases := []struct {
		name         string
		orig         string
		missionTitle string
		want         string
	}{
		{
			name:         "chinese topic with full-width colon",
			orig:         "research-report.md",
			missionTitle: "调研向量数据库选型：pgvector 与独立向量库对比",
			want:         "report-20261215_150312-调研向量数据库选型.md",
		},
		{
			name:         "no separator, long title truncates at 16 runes",
			orig:         "report.md",
			missionTitle: "这是一个非常长的调研主题标题需要被截断处理示例",
			want:         "report-20261215_150312-这是一个非常长的调研主题标题需要.md",
		},
		{
			name:         "illegal filesystem chars stripped",
			orig:         "report.md",
			missionTitle: "改<造>名:称/测试",
			want:         "report-20261215_150312-改造名.md",
		},
		{
			name:         "empty title falls back",
			orig:         "report.md",
			missionTitle: "   ",
			want:         "report-20261215_150312-报告.md",
		},
		{
			name:         "patch keeps patch extension and prefix",
			orig:         "change.patch",
			missionTitle: "修复登录缺陷",
			want:         "patch-20261215_150312-修复登录缺陷.patch",
		},
		{
			name:         "diff extension preserved",
			orig:         "change.diff",
			missionTitle: "重构任务",
			want:         "patch-20261215_150312-重构任务.diff",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DeriveArtifactName(c.orig, c.missionTitle, now); got != c.want {
				t.Fatalf("DeriveArtifactName(%q, %q) = %q, want %q", c.orig, c.missionTitle, got, c.want)
			}
		})
	}
}
