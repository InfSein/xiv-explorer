package config

import (
	"fmt"
	"testing"
)

func TestAppConfigMusicVolumeRoundTrip(t *testing.T) {
	dir := t.TempDir()

	// 未设置时应为 nil（调用方使用默认 75）
	cfg0, err := LoadAppConfig(dir)
	if err != nil {
		t.Fatalf("LoadAppConfig 失败: %v", err)
	}
	if cfg0.MusicVolume != nil {
		t.Fatalf("未保存音量时期望 nil，实际 %+v", *cfg0.MusicVolume)
	}

	// 显式保存 0%（静音音量）不应与未设置混淆
	zero := 0
	if err := SaveAppConfig(dir, AppConfig{MusicVolume: &zero}); err != nil {
		t.Fatalf("SaveAppConfig(0) 失败: %v", err)
	}
	cfgZero, err := LoadAppConfig(dir)
	if err != nil {
		t.Fatalf("LoadAppConfig(0) 失败: %v", err)
	}
	if cfgZero.MusicVolume == nil || *cfgZero.MusicVolume != 0 {
		t.Fatalf("显式保存 0%% 音量未能正确恢复: %+v", cfgZero.MusicVolume)
	}

	// 超界值自动归一化到 [0, 100]
	over := 140
	if err := SaveAppConfig(dir, AppConfig{MusicVolume: &over}); err != nil {
		t.Fatalf("SaveAppConfig(140) 失败: %v", err)
	}
	cfgOver, err := LoadAppConfig(dir)
	if err != nil {
		t.Fatalf("LoadAppConfig(140) 失败: %v", err)
	}
	if cfgOver.MusicVolume == nil || *cfgOver.MusicVolume != 100 {
		t.Fatalf("超界音量未归一化为 100: %+v", cfgOver.MusicVolume)
	}
}

func TestAIHistoryStorePersistenceAndMutations(t *testing.T) {
	dir := t.TempDir()
	store := LoadAIHistory(dir)

	// 1. 术语偏好记忆：支持记住选中译名以及明确取消勾选("")
	store.SetTermPref("ja", "zh", "イシュガルド", "伊修加德")
	store.SetTermPref("ja", "zh", "モグ", "")
	if got, ok := store.GetTermPref("ja", "zh", "イシュガルド"); !ok || got != "伊修加德" {
		t.Fatalf("获取术语偏好失败: ok=%v got=%q", ok, got)
	}
	if got, ok := store.GetTermPref("ja", "zh", "モグ"); !ok || got != "" {
		t.Fatalf("取消勾选记忆失败: ok=%v got=%q", ok, got)
	}
	if _, ok := store.GetTermPref("en", "zh", "イシュガルド"); ok {
		t.Fatalf("不同语言方向的术语偏好不应串台")
	}

	// 2. 翻译历史新增、上线截断、删除与清空
	for i := 0; i < MaxTranslatorHistoryRecords+5; i++ {
		store.AddTranslation(TranslationRecord{
			ID:         fmt.Sprintf("tr-%d", i),
			CreatedAt:  int64(1000 + i),
			SourceLang: "ja",
			TargetLang: "zh",
			SourceText: fmt.Sprintf("原文-%d", i),
			ResultText: fmt.Sprintf("译文-%d", i),
			Terms:      []SavedGlossaryTerm{{Source: "A", Target: "B"}},
		})
	}
	if len(store.Translations) != MaxTranslatorHistoryRecords {
		t.Fatalf("翻译历史未按上限 %d 截断，实际 %d", MaxTranslatorHistoryRecords, len(store.Translations))
	}
	if store.Translations[0].ID != fmt.Sprintf("tr-%d", MaxTranslatorHistoryRecords+4) {
		t.Fatalf("最新翻译未置顶: %q", store.Translations[0].ID)
	}

	// 3. 智能助手会话新增、置顶更新与落盘恢复
	store.UpsertAssistantSession(AssistantSession{
		ID:        "chat-1",
		Title:     "第一轮提问",
		CreatedAt: 100,
		UpdatedAt: 100,
		Messages:  []SavedAssistantMessage{{Role: "user", Content: "你好"}},
	})
	store.UpsertAssistantSession(AssistantSession{
		ID:        "chat-2",
		Title:     "第二轮提问",
		CreatedAt: 200,
		UpdatedAt: 200,
		Messages:  []SavedAssistantMessage{{Role: "user", Content: "查物品"}},
	})
	store.UpsertAssistantSession(AssistantSession{
		ID:        "chat-1",
		Title:     "第一轮提问",
		UpdatedAt: 300,
		Messages: []SavedAssistantMessage{
			{Role: "user", Content: "你好"},
			{Role: "assistant", Content: "您好", Traces: []SavedToolTrace{{Name: "search_items", Summary: "ok"}}},
		},
	})

	if err := SaveAIHistory(dir, store); err != nil {
		t.Fatalf("SaveAIHistory 失败: %v", err)
	}
	reloaded := LoadAIHistory(dir)
	if len(reloaded.AssistantSessions) != 2 || reloaded.AssistantSessions[0].ID != "chat-1" || reloaded.AssistantSessions[0].CreatedAt != 100 {
		t.Fatalf("会话置顶与创建时间保留异常: %+v", reloaded.AssistantSessions)
	}
	if got, ok := reloaded.GetTermPref("ja", "zh", "モグ"); !ok || got != "" {
		t.Fatalf("重启后术语取消勾选记忆丢失: ok=%v got=%q", ok, got)
	}

	if !reloaded.DeleteTranslation(reloaded.Translations[0].ID) || len(reloaded.Translations) != MaxTranslatorHistoryRecords-1 {
		t.Fatalf("删除单条翻译记录失败")
	}
	if !reloaded.ClearTranslations() || len(reloaded.Translations) != 0 {
		t.Fatalf("清空翻译记录失败")
	}
	if !reloaded.DeleteAssistantSession("chat-2") || len(reloaded.AssistantSessions) != 1 {
		t.Fatalf("删除单条对话历史失败")
	}
	if !reloaded.ClearAssistantSessions() || len(reloaded.AssistantSessions) != 0 {
		t.Fatalf("清空对话历史失败")
	}
}
