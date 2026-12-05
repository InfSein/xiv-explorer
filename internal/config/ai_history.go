package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

var aiHistoryIDSeq atomic.Uint64

// NewAIHistoryID 生成带递增序号的唯一历史记录 ID，避免短时间内重复创建发生时间戳碰撞。
func NewAIHistoryID(prefix string) string {
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), aiHistoryIDSeq.Add(1))
}

const (
	// MaxTranslatorHistoryRecords 定义术语翻译历史记录的最大保留条数。
	MaxTranslatorHistoryRecords = 100
	// MaxAssistantSessions 定义智能助手会话历史的最大保留条数。
	MaxAssistantSessions = 60
	aiHistoryVersion     = 1
)

// SavedGlossaryTerm 保存翻译记录中实际一并发送的术语条目。
type SavedGlossaryTerm struct {
	Source    string `json:"source"`
	Target    string `json:"target"`
	Category  string `json:"category,omitempty"`
	SheetName string `json:"sheetName,omitempty"`
}

// TranslationRecord 保存单次术语翻译的原文、匹配并发送的术语及译文结果。
type TranslationRecord struct {
	ID         string              `json:"id"`
	CreatedAt  int64               `json:"createdAt"`
	SourceLang string              `json:"sourceLang"`
	TargetLang string              `json:"targetLang"`
	Model      string              `json:"model,omitempty"`
	SourceText string              `json:"sourceText"`
	Terms      []SavedGlossaryTerm `json:"terms,omitempty"`
	ResultText string              `json:"resultText"`
}

// SavedToolTrace 保存智能助手单次本地数据工具调用的可序列化轨迹。
type SavedToolTrace struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	Args       string `json:"args,omitempty"`
	Summary    string `json:"summary,omitempty"`
	Done       bool   `json:"done,omitempty"`
	Failed     bool   `json:"failed,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
}

// SavedAssistantMessage 保存智能助手单条用户提问或助手回答记录。
type SavedAssistantMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content,omitempty"`
	Error      string           `json:"error,omitempty"`
	Model      string           `json:"model,omitempty"`
	Traces     []SavedToolTrace `json:"traces,omitempty"`
	DurationMs int64            `json:"durationMs,omitempty"`
}

// AssistantSession 保存一组完整的智能助手对话会话。
type AssistantSession struct {
	ID        string                  `json:"id"`
	Title     string                  `json:"title"`
	CreatedAt int64                   `json:"createdAt"`
	UpdatedAt int64                   `json:"updatedAt"`
	Messages  []SavedAssistantMessage `json:"messages,omitempty"`
}

// AIHistoryStore 持久化术语翻译记忆、翻译历史记录与智能助手对话历史。
type AIHistoryStore struct {
	Version             int                          `json:"version"`
	TranslatorTermPrefs map[string]map[string]string `json:"translatorTermPrefs,omitempty"`
	Translations        []TranslationRecord          `json:"translations,omitempty"`
	AssistantSessions   []AssistantSession           `json:"assistantSessions,omitempty"`
}

// AIHistoryFilePath 返回应用数据目录下的 AI 历史与术语记忆文件路径。
func AIHistoryFilePath(dataDir string) string {
	return filepath.Join(dataDir, "ai_history.json")
}

// DefaultAIHistory 返回初始化后的空 AI 历史仓库结构。
func DefaultAIHistory() AIHistoryStore {
	return AIHistoryStore{
		Version:             aiHistoryVersion,
		TranslatorTermPrefs: make(map[string]map[string]string),
	}
}

// Clone 返回 AIHistoryStore 的深拷贝，供后台异步落盘安全使用。
func (s AIHistoryStore) Clone() AIHistoryStore {
	out := AIHistoryStore{
		Version:             s.Version,
		TranslatorTermPrefs: make(map[string]map[string]string, len(s.TranslatorTermPrefs)),
	}
	if out.Version <= 0 {
		out.Version = aiHistoryVersion
	}
	for pair, inner := range s.TranslatorTermPrefs {
		cpInner := make(map[string]string, len(inner))
		for k, v := range inner {
			cpInner[k] = v
		}
		out.TranslatorTermPrefs[pair] = cpInner
	}
	if len(s.Translations) > 0 {
		out.Translations = make([]TranslationRecord, len(s.Translations))
		for i, rec := range s.Translations {
			if len(rec.Terms) > 0 {
				rec.Terms = append([]SavedGlossaryTerm(nil), rec.Terms...)
			}
			out.Translations[i] = rec
		}
	}
	if len(s.AssistantSessions) > 0 {
		out.AssistantSessions = make([]AssistantSession, len(s.AssistantSessions))
		for i, sess := range s.AssistantSessions {
			if len(sess.Messages) > 0 {
				msgs := make([]SavedAssistantMessage, len(sess.Messages))
				for j, m := range sess.Messages {
					if len(m.Traces) > 0 {
						m.Traces = append([]SavedToolTrace(nil), m.Traces...)
					}
					msgs[j] = m
				}
				sess.Messages = msgs
			}
			out.AssistantSessions[i] = sess
		}
	}
	return out
}

// LoadAIHistory 从应用数据目录读取 AI 历史与术语记忆；文件不存在或损坏时安全回退为空结构。
func LoadAIHistory(dataDir string) AIHistoryStore {
	out := DefaultAIHistory()
	if strings.TrimSpace(dataDir) == "" {
		return out
	}
	raw, err := os.ReadFile(AIHistoryFilePath(dataDir))
	if err != nil {
		return out
	}
	var parsed AIHistoryStore
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return out
	}
	if parsed.Version <= 0 {
		parsed.Version = aiHistoryVersion
	}
	if parsed.TranslatorTermPrefs == nil {
		parsed.TranslatorTermPrefs = make(map[string]map[string]string)
	}
	if len(parsed.Translations) > MaxTranslatorHistoryRecords {
		parsed.Translations = parsed.Translations[:MaxTranslatorHistoryRecords]
	}
	if len(parsed.AssistantSessions) > MaxAssistantSessions {
		parsed.AssistantSessions = parsed.AssistantSessions[:MaxAssistantSessions]
	}
	return parsed
}

// SaveAIHistory 以原子临时文件替换的方式将 AI 历史与术语记忆写入 ai_history.json。
func SaveAIHistory(dataDir string, store AIHistoryStore) error {
	if strings.TrimSpace(dataDir) == "" {
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("创建 AI 历史记录目录失败: %w", err)
	}
	cp := store.Clone()
	data, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 AI 历史记录失败: %w", err)
	}
	p := AIHistoryFilePath(dataDir)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		if renameErr := os.Rename(tmp, p); renameErr == nil {
			return nil
		}
		_ = os.Remove(tmp)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return fmt.Errorf("写入 AI 历史记录失败: %w", err)
	}
	return nil
}

func translatorLangPairKey(srcLang, dstLang string) string {
	return strings.TrimSpace(srcLang) + "->" + strings.TrimSpace(dstLang)
}

// SetTermPref 记录指定语言方向下某原文术语的用户选择（target 为空字符串表示用户明确取消勾选）。
func (s *AIHistoryStore) SetTermPref(srcLang, dstLang, source, target string) {
	if s == nil {
		return
	}
	src := strings.TrimSpace(source)
	if src == "" {
		return
	}
	pair := translatorLangPairKey(srcLang, dstLang)
	if s.TranslatorTermPrefs == nil {
		s.TranslatorTermPrefs = make(map[string]map[string]string)
	}
	inner := s.TranslatorTermPrefs[pair]
	if inner == nil {
		inner = make(map[string]string)
		s.TranslatorTermPrefs[pair] = inner
	}
	inner[src] = strings.TrimSpace(target)
}

// GetTermPref 查询指定语言方向下某原文术语是否已有记忆选择（target 为空且 ok=true 表示曾被取消勾选）。
func (s *AIHistoryStore) GetTermPref(srcLang, dstLang, source string) (string, bool) {
	if s == nil || s.TranslatorTermPrefs == nil {
		return "", false
	}
	inner := s.TranslatorTermPrefs[translatorLangPairKey(srcLang, dstLang)]
	if len(inner) == 0 {
		return "", false
	}
	target, ok := inner[strings.TrimSpace(source)]
	return target, ok
}

// AddTranslation 将一条翻译记录插入历史顶部，并限制最多保留 MaxTranslatorHistoryRecords 条。
func (s *AIHistoryStore) AddTranslation(rec TranslationRecord) {
	if s == nil {
		return
	}
	if strings.TrimSpace(rec.ID) == "" {
		rec.ID = NewAIHistoryID("tr")
	}
	if len(rec.Terms) > 0 {
		rec.Terms = append([]SavedGlossaryTerm(nil), rec.Terms...)
	}
	next := make([]TranslationRecord, 0, min(len(s.Translations)+1, MaxTranslatorHistoryRecords))
	next = append(next, rec)
	for _, item := range s.Translations {
		if item.ID == rec.ID {
			continue
		}
		next = append(next, item)
		if len(next) >= MaxTranslatorHistoryRecords {
			break
		}
	}
	s.Translations = next
}

// DeleteTranslation 按 ID 删除单条翻译历史记录。
func (s *AIHistoryStore) DeleteTranslation(id string) bool {
	if s == nil || len(s.Translations) == 0 || id == "" {
		return false
	}
	for i, item := range s.Translations {
		if item.ID == id {
			s.Translations = append(s.Translations[:i], s.Translations[i+1:]...)
			return true
		}
	}
	return false
}

// ClearTranslations 清空全部术语翻译历史记录（保留术语偏好记忆）。
func (s *AIHistoryStore) ClearTranslations() bool {
	if s == nil || len(s.Translations) == 0 {
		return false
	}
	s.Translations = nil
	return true
}

// UpsertAssistantSession 新增或更新一条智能助手会话并将其置顶，最多保留 MaxAssistantSessions 条。
func (s *AIHistoryStore) UpsertAssistantSession(sess AssistantSession) {
	if s == nil || strings.TrimSpace(sess.ID) == "" {
		return
	}
	if sess.CreatedAt <= 0 {
		for _, old := range s.AssistantSessions {
			if old.ID == sess.ID && old.CreatedAt > 0 {
				sess.CreatedAt = old.CreatedAt
				break
			}
		}
		if sess.CreatedAt <= 0 {
			sess.CreatedAt = sess.UpdatedAt
		}
	}
	msgs := make([]SavedAssistantMessage, len(sess.Messages))
	for i, m := range sess.Messages {
		if len(m.Traces) > 0 {
			m.Traces = append([]SavedToolTrace(nil), m.Traces...)
		}
		msgs[i] = m
	}
	sess.Messages = msgs

	next := make([]AssistantSession, 0, min(len(s.AssistantSessions)+1, MaxAssistantSessions))
	next = append(next, sess)
	for _, old := range s.AssistantSessions {
		if old.ID == sess.ID {
			continue
		}
		next = append(next, old)
		if len(next) >= MaxAssistantSessions {
			break
		}
	}
	s.AssistantSessions = next
}

// DeleteAssistantSession 按 ID 删除单条智能助手会话历史。
func (s *AIHistoryStore) DeleteAssistantSession(id string) bool {
	if s == nil || len(s.AssistantSessions) == 0 || id == "" {
		return false
	}
	for i, sess := range s.AssistantSessions {
		if sess.ID == id {
			s.AssistantSessions = append(s.AssistantSessions[:i], s.AssistantSessions[i+1:]...)
			return true
		}
	}
	return false
}

// ClearAssistantSessions 清空全部智能助手会话历史。
func (s *AIHistoryStore) ClearAssistantSessions() bool {
	if s == nil || len(s.AssistantSessions) == 0 {
		return false
	}
	s.AssistantSessions = nil
	return true
}
