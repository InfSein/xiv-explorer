package uiapp

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/InfSein/xiv-explorer/internal/ai"
	"github.com/InfSein/xiv-explorer/internal/config"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// streamDeltaBatcher 将高速 SSE 逐 token 文本增量按固定间隔（45ms）合批投递到主 UI 线程，避免高频全树重绘堵塞窗口消息循环。
type streamDeltaBatcher struct {
	mu      sync.Mutex
	buf     strings.Builder
	pending bool
	closed  bool
	flushFn func(chunk string)
}

func newStreamDeltaBatcher(flushFn func(chunk string)) *streamDeltaBatcher {
	return &streamDeltaBatcher{flushFn: flushFn}
}

func (b *streamDeltaBatcher) Push(delta string) {
	if delta == "" {
		return
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.buf.WriteString(delta)
	if !b.pending {
		b.pending = true
		time.AfterFunc(45*time.Millisecond, b.drain)
	}
	b.mu.Unlock()
}

func (b *streamDeltaBatcher) drain() {
	b.mu.Lock()
	b.pending = false
	if b.closed || b.buf.Len() == 0 {
		b.mu.Unlock()
		return
	}
	chunk := b.buf.String()
	b.buf.Reset()
	b.mu.Unlock()
	if b.flushFn != nil {
		b.flushFn(chunk)
	}
}

func (b *streamDeltaBatcher) FlushAndClose() {
	b.mu.Lock()
	b.closed = true
	chunk := b.buf.String()
	b.buf.Reset()
	b.mu.Unlock()
	if chunk != "" && b.flushFn != nil {
		b.flushFn(chunk)
	}
}

type assistantMessageItem struct {
	Role         string // "user" | "assistant"
	Content      string
	Error        string
	Model        string
	Traces       []ai.ToolTrace
	TracesOpen   bool
	DurationMs   int64
	Streaming    bool
	parsedRaw    string
	parsedBlocks []mdBlock
}

func (a *App) assistantToolDisplayName(name string) string {
	key := "assistant.tool_" + name
	lbl := a.t(key)
	if lbl == key {
		return name
	}
	return lbl
}

func (a *App) persistCurrentAssistantSession() {
	if len(a.assistMessages) == 0 {
		return
	}
	title := ""
	saved := make([]config.SavedAssistantMessage, 0, len(a.assistMessages))
	for _, m := range a.assistMessages {
		if m.Role == "user" && title == "" {
			title = collapseHistoryPreview(m.Content, 28)
		}
		if m.Role == "assistant" && m.Streaming && strings.TrimSpace(m.Content) == "" && strings.TrimSpace(m.Error) == "" && len(m.Traces) == 0 {
			continue
		}
		var traces []config.SavedToolTrace
		if len(m.Traces) > 0 {
			traces = make([]config.SavedToolTrace, len(m.Traces))
			for i, tr := range m.Traces {
				traces[i] = config.SavedToolTrace{
					ID:         tr.ID,
					Name:       tr.Name,
					Args:       tr.Args,
					Summary:    tr.Summary,
					Done:       tr.Done,
					Failed:     tr.Failed,
					DurationMs: tr.DurationMs,
				}
			}
		}
		saved = append(saved, config.SavedAssistantMessage{
			Role:       m.Role,
			Content:    m.Content,
			Error:      m.Error,
			Model:      m.Model,
			Traces:     traces,
			DurationMs: m.DurationMs,
		})
	}
	if len(saved) == 0 {
		return
	}
	if title == "" {
		title = a.t("assistant.title")
	}
	if a.assistSessionID == "" {
		a.assistSessionID = config.NewAIHistoryID("chat")
	}
	now := time.Now().UnixMilli()
	a.aiHistory.UpsertAssistantSession(config.AssistantSession{
		ID:        a.assistSessionID,
		Title:     title,
		UpdatedAt: now,
		Messages:  saved,
	})
	a.saveAIHistoryAsync()
}

func (a *App) loadAssistantSession(id string) {
	if a.assistBusy {
		return
	}
	for _, sess := range a.aiHistory.AssistantSessions {
		if sess.ID != id {
			continue
		}
		msgs := make([]assistantMessageItem, 0, len(sess.Messages))
		for _, m := range sess.Messages {
			var traces []ai.ToolTrace
			if len(m.Traces) > 0 {
				traces = make([]ai.ToolTrace, len(m.Traces))
				for i, tr := range m.Traces {
					traces[i] = ai.ToolTrace{
						ID:         tr.ID,
						Name:       tr.Name,
						Args:       tr.Args,
						Summary:    tr.Summary,
						Done:       tr.Done,
						Failed:     tr.Failed,
						DurationMs: tr.DurationMs,
					}
				}
			}
			msgs = append(msgs, assistantMessageItem{
				Role:       m.Role,
				Content:    m.Content,
				Error:      m.Error,
				Model:      m.Model,
				Traces:     traces,
				DurationMs: m.DurationMs,
			})
		}
		a.assistSessionID = sess.ID
		a.assistMessages = msgs
		a.assistDraft = ""
		a.assistCopiedIdx = -1
		resetScroll(a.assistScroll)
		return
	}
}

func (a *App) deleteAssistantSession(id string) {
	if a.aiHistory.DeleteAssistantSession(id) {
		if a.assistSessionID == id {
			a.assistSessionID = ""
		}
		a.saveAIHistoryAsync()
	}
}

func (a *App) clearAssistantSessions() {
	if a.aiHistory.ClearAssistantSessions() {
		a.assistSessionID = ""
		a.saveAIHistoryAsync()
	}
}

// ClearAssistantChat 清空当前智能助手对话并开启新会话（保留已保存的历史对话）。
func (a *App) ClearAssistantChat() {
	a.StopAssistant()
	a.assistMessages = nil
	a.assistSessionID = ""
	resetScroll(a.assistScroll)
	a.assistCopiedIdx = -1
}

// StopAssistant 中止当前正在生成的智能助手请求。
func (a *App) StopAssistant() {
	wasBusy := a.assistBusy
	if a.assistCancel != nil {
		a.assistCancel()
		a.assistCancel = nil
	}
	a.assistBusy = false
	if n := len(a.assistMessages); n > 0 && a.assistMessages[n-1].Role == "assistant" {
		a.assistMessages[n-1].Streaming = false
	}
	if wasBusy {
		a.persistCurrentAssistantSession()
	}
}

// SendAssistantPrompt 向智能助手发送一条新提问，触发多轮本地数据工具调用与流式回答。
func (a *App) SendAssistantPrompt(rawPrompt string) {
	prompt := strings.TrimSpace(rawPrompt)
	if prompt == "" || a.assistBusy {
		return
	}
	client := a.activeAIClient()
	if client == nil {
		a.assistMessages = append(a.assistMessages,
			assistantMessageItem{Role: "user", Content: prompt},
			assistantMessageItem{Role: "assistant", Error: a.t("assistant.ai_unconfigured")},
		)
		a.assistScrollBottom = true
		a.persistCurrentAssistantSession()
		a.markContentDirty()
		return
	}

	// 追加用户消息与占位助手回复消息
	a.assistMessages = append(a.assistMessages, assistantMessageItem{
		Role:    "user",
		Content: prompt,
	})
	history := make([]ai.Message, 0, len(a.assistMessages))
	for _, m := range a.assistMessages {
		if m.Error != "" || strings.TrimSpace(m.Content) == "" {
			continue
		}
		history = append(history, ai.Message{Role: m.Role, Content: m.Content})
	}

	replyIdx := len(a.assistMessages)
	a.assistMessages = append(a.assistMessages, assistantMessageItem{
		Role:      "assistant",
		Model:     a.cfg.AI.Model,
		Streaming: true,
	})
	a.assistDraft = ""
	a.assistBusy = true
	a.assistScrollBottom = true

	if a.assistCancel != nil {
		a.assistCancel()
		a.assistCancel = nil
	}
	a.assistSeq++
	seq := a.assistSeq
	ctx, cancel := context.WithCancel(context.Background())
	a.assistCancel = cancel

	agent := ai.NewAssistantAgent(client, a.service, string(a.Language()))

	onToolStart := func(tr ai.ToolTrace) {
		update := func() {
			if a.assistSeq != seq || replyIdx >= len(a.assistMessages) {
				return
			}
			a.assistMessages[replyIdx].Traces = append(a.assistMessages[replyIdx].Traces, tr)
			a.assistScrollBottom = true
		}
		if a.win == nil {
			update()
		} else {
			a.dispatchUI(update)
		}
	}
	onToolDone := func(tr ai.ToolTrace) {
		update := func() {
			if a.assistSeq != seq || replyIdx >= len(a.assistMessages) {
				return
			}
			traces := a.assistMessages[replyIdx].Traces
			replaced := false
			for i := len(traces) - 1; i >= 0; i-- {
				if traces[i].ID == tr.ID && traces[i].Name == tr.Name {
					traces[i] = tr
					replaced = true
					break
				}
			}
			if !replaced {
				a.assistMessages[replyIdx].Traces = append(traces, tr)
			}
		}
		if a.win == nil {
			update()
		} else {
			a.dispatchUI(update)
		}
	}
	var batcher *streamDeltaBatcher
	if a.win != nil {
		batcher = newStreamDeltaBatcher(func(chunk string) {
			a.dispatchUI(func() {
				if a.assistSeq != seq || replyIdx >= len(a.assistMessages) {
					return
				}
				a.assistMessages[replyIdx].Content += chunk
				a.assistScrollBottom = true
			})
		})
	}
	onDelta := func(delta string) {
		if a.win == nil {
			if a.assistSeq != seq || replyIdx >= len(a.assistMessages) {
				return
			}
			a.assistMessages[replyIdx].Content += delta
			a.assistScrollBottom = true
			return
		}
		batcher.Push(delta)
	}

	applyFinish := func(res *ai.AssistantResult, err error) {
		cancel()
		if a.assistSeq != seq {
			return
		}
		a.assistCancel = nil
		a.assistBusy = false
		if replyIdx >= len(a.assistMessages) {
			return
		}
		msg := &a.assistMessages[replyIdx]
		msg.Streaming = false
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			msg.Error = a.tf("assistant.err_failed", "err", err.Error())
			a.persistCurrentAssistantSession()
			a.markDirty()
			return
		}
		if res != nil {
			if res.Content != "" {
				msg.Content = res.Content
			}
			msg.DurationMs = res.DurationMs
			if len(res.ToolTraces) > 0 {
				msg.Traces = res.ToolTraces
			}
		}
		a.assistScrollBottom = true
		a.persistCurrentAssistantSession()
		a.markDirty()
	}

	cbs := ai.AssistantCallbacks{
		OnToolStart:    onToolStart,
		OnToolDone:     onToolDone,
		OnContentDelta: onDelta,
	}

	if a.win == nil {
		res, err := agent.Ask(ctx, history, cbs)
		applyFinish(res, err)
		return
	}
	go func() {
		res, err := agent.Ask(ctx, history, cbs)
		if batcher != nil {
			batcher.FlushAndClose()
		}
		a.dispatchUI(func() {
			applyFinish(res, err)
		})
	}()
}

func (a *App) renderAssistantView() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. 顶部精简标题栏
		a.renderAssistantHeader()

		ui.Row().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			if a.assistHistoryOpen {
				a.renderAssistantHistoryPane()
				kitSeparator(true).Style(s.Height(s.Fill))
			}

			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				// 2. 中部消息阅读流（或空状态示例引导）
				ui.ScrollView().Key("assist-chat-scroll").TrackScroll(a.assistScroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 24, 24, 24)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(840), s.Gap(18)).Children(func() {
							if len(a.assistMessages) == 0 {
								a.renderAssistantEmptyState()
							} else {
								for i := range a.assistMessages {
									a.renderAssistantMessage(i, &a.assistMessages[i])
								}
								// 底部滚动锚点
								anchor := ui.Box().Key("assist-bottom-anchor").Style(s.Width(1), s.Height(1))
								if a.assistScrollBottom {
									anchor.ScrollIntoView(ui.ScrollIntoViewOptions{})
									a.assistScrollBottom = false
								}
							}
						})
					})
				})

				// 3. 底部固定提问输入区（居中 840px 保持一致视觉轴线）
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(10, 24, 14, 24), s.BorderColor(t.border), s.Background(t.background), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
					a.renderAssistantComposer()
				})
			})
		})
	})
}

func (a *App) renderAssistantHistoryPane() {
	t := themeOf()
	sessions := a.aiHistory.AssistantSessions
	ui.Column().Key("assist-history-drawer").Style(s.Width(260), s.NoShrink(true), s.Height(s.Fill), s.Background(t.sidebar)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(6), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Text(a.t("assistant.history_title")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				if len(sessions) > 0 {
					numTextf("(%d)", len(sessions)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				}
			})
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				if len(sessions) > 0 {
					kitButton("assist-hist-clear", a.t("assistant.history_clear_all"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: a.assistBusy}).OnClick(func() {
						a.clearAssistantSessions()
						a.markDirty()
					})
				}
				kitIconButton("assist-hist-close", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
					a.assistHistoryOpen = false
					a.markDirty()
				})
			})
		})

		if len(sessions) == 0 {
			kitEmpty(icoClock, a.t("assistant.history_empty"), "", nil)
			return
		}

		ui.ScrollView().Key("assist-history-scroll").TrackScroll(a.assistHistoryScroll).Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Gap(6)).Children(func() {
				for _, sess := range sessions {
					isCur := a.assistSessionID == sess.ID
					card := ui.Row().Key("assist-hist-card-"+sess.ID).Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Radius(t.radius.md), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center))
					if isCur {
						card.Style(s.Background(t.tint(1.75)), s.BorderColor(t.primary))
					} else {
						card.Style(s.Background(t.card))
					}
					card.Children(func() {
						bodyBtn := ui.ButtonBase().Key("assist-hist-load-"+sess.ID).Label(sess.Title).
							Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Align(s.Start), s.Cursor(s.CursorPointer))
						bodyBtn.Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
								ui.Text(nonEmptyStr(sess.Title, a.t("assistant.title"))).
									Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
									numText(a.tf("assistant.history_msg_count", "count", strconv.Itoa(len(sess.Messages)))).
										Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
									numText(time.UnixMilli(sess.UpdatedAt).Format("01-02 15:04")).
										Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
								})
							})
						})
						bodyBtn.OnClick(func() {
							a.loadAssistantSession(sess.ID)
							a.markContentDirty()
						})
						kitIconButton("assist-hist-del-"+sess.ID, icoTrash, a.t("assistant.history_delete"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: a.assistBusy}).OnClick(func() {
							a.deleteAssistantSession(sess.ID)
							a.markDirty()
						})
					})
				}
			})
		})
	})
}

func (a *App) renderAssistantHeader() {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(12), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Text(a.t("assistant.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if a.isAIConfigured() {
				drawPill(a.cfg.AI.Model, pillNeutral)
			} else if len(a.assistMessages) > 0 {
				kitButton("assist-go-settings", a.t("settings.ai_go_configure"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoSettings}).OnClick(func() {
					a.navigateTab(tabSettings)
					a.markDirty()
				})
			}
			histLbl := a.t("assistant.history_btn")
			if n := len(a.aiHistory.AssistantSessions); n > 0 {
				histLbl += fmt.Sprintf(" (%d)", n)
			}
			histVar := btnOutline
			if a.assistHistoryOpen {
				histVar = btnSecondary
			}
			kitButton("assist-history-toggle", histLbl, btnOpts{variant: histVar, size: btnSizeSm, icon: icoClock}).OnClick(func() {
				a.assistHistoryOpen = !a.assistHistoryOpen
				a.markDirty()
			})
			kitButton("assist-new-chat", a.t("assistant.new_chat"), btnOpts{
				variant:  btnGhost,
				size:     btnSizeSm,
				icon:     icoPlus,
				disabled: len(a.assistMessages) == 0 && strings.TrimSpace(a.assistDraft) == "",
			}).OnClick(func() {
				a.ClearAssistantChat()
				a.markDirty()
			})
		})
	})
}

func (a *App) renderAssistantEmptyState() {
	t := themeOf()
	ui.Column().Style(s.Width(s.Fill), s.Padding(32, 0, 12, 0), s.Gap(20), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(8), s.MaxWidth(520)).Children(func() {
			ui.Icon(icoAssistant).Style(s.Width(24), s.Height(24), s.TextColor(t.muted))
			ui.Text(a.t("assistant.empty_title")).Style(s.FontSize(t.text.xl), s.FontWeight(600), s.TextColor(t.foreground), s.TextAlign(s.Center))
			ui.Text(a.t("assistant.empty_desc")).Style(s.FontSize(t.text.sm), s.LineHeight(lineProse), s.TextColor(t.muted), s.TextAlign(s.Center))
		})

		if !a.isAIConfigured() {
			kitBlock(ui.Row().Style(s.Width(s.Fill), s.MaxWidth(640), s.Padding(10, 14), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12)), toneWarning).Children(func() {
				ui.Text(a.t("assistant.ai_unconfigured")).Style(s.FontSize(t.text.xs), s.Grow(1), s.Shrink(1))
				kitButton("assist-empty-cfg-btn", a.t("settings.ai_go_configure"), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoSettings}).OnClick(func() {
					a.navigateTab(tabSettings)
					a.markDirty()
				})
			})
		}

		// 3 个可直接点击发起的真实场景示例提问
		samples := []string{
			a.t("assistant.sample_1"),
			a.t("assistant.sample_2"),
			a.t("assistant.sample_3"),
		}
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(640), s.Gap(8)).Children(func() {
			for i, q := range samples {
				btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("assist-sample-%d", i)).Label(q).
					Style(s.Width(s.Fill), s.Padding(10, 14), s.Radius(t.radius.lg), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)))
				btn.Children(func() {
					ui.Text(q).Style(s.FontSize(t.text.sm), s.TextColor(t.foreground), s.Grow(1), s.Shrink(1))
					ui.Icon(icoArrowRight).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(t.muted))
				})
				btn.OnClick(func() {
					if a.isAIConfigured() {
						a.SendAssistantPrompt(q)
					} else {
						a.assistDraft = q
					}
					a.markContentDirty()
				})
			}
		})
	})
}

func (a *App) renderAssistantMessage(idx int, msg *assistantMessageItem) {
	c := ui.Current()
	t := themeOf()

	// 用户提问：简洁靠右石板块，区分提问与长文回答
	if msg.Role == "user" {
		ui.Row().Key(fmt.Sprintf("assist-msg-%d", idx)).Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			kitCard(ui.Column().Style(s.MaxWidth(660), s.Padding(10, 14)).Selectable(), toneCard).Children(func() {
				ui.Text(msg.Content).Style(s.FontSize(t.text.sm), s.LineHeight(lineProse), s.TextColor(t.foreground))
			})
		})
		return
	}

	// 智能助手回答：全宽文档流式阅读体验
	copied := a.assistCopiedIdx == idx && time.Now().Before(a.assistCopiedUntil)
	ui.Column().Key(fmt.Sprintf("assist-msg-%d", idx)).Style(s.Width(s.Fill), s.Gap(8), s.Padding(0, 0, 12, 0), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		// 顶行元信息与复制按钮
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
				ui.Icon(icoAssistant).Style(s.Width(iconSm), s.Height(iconSm), s.TextColor(t.primary))
				ui.Text(a.t("assistant.role_assistant")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				if msg.Model != "" && msg.Model != a.cfg.AI.Model {
					ui.Text(msg.Model).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				}
				if msg.Streaming {
					ui.Spinner().Style(s.FontSize(spinnerSizeSm), s.TextColor(t.primary))
				}
			})

			if strings.TrimSpace(msg.Content) != "" {
				lbl := a.t("assistant.copy_reply")
				if copied {
					lbl = a.t("assistant.copied")
				}
				kitButton(fmt.Sprintf("assist-copy-%d", idx), lbl, btnOpts{variant: btnGhost, size: btnSizeXs, icon: icoCopy}).OnClick(func() {
					c.WriteClipboard(msg.Content)
					a.assistCopiedIdx = idx
					a.assistCopiedUntil = time.Now().Add(2 * time.Second)
					a.markDirty()
				})
			}
		})

		// 工具调用轨迹折叠条（实时展示正在调用的数据工具，完成后收起可展开核验）
		if len(msg.Traces) > 0 {
			a.renderAssistantToolTraces(idx, msg)
		}

		// 回复正文（结构化 Markdown 渲染，带块解析缓存避免每帧重复解析）
		if msg.Content != "" {
			if msg.parsedRaw != msg.Content {
				msg.parsedBlocks = parseMarkdownBlocks(msg.Content)
				msg.parsedRaw = msg.Content
			}
			ui.Column().Style(s.Width(s.Fill)).Selectable().Children(func() {
				renderAssistantMarkdownBlocks(msg.Content, msg.parsedBlocks)
			})
		} else if msg.Streaming && len(msg.Traces) == 0 {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(4, 0)).Children(func() {
				ui.Spinner().Style(s.FontSize(iconSm), s.TextColor(t.primary))
				ui.Text(a.t("assistant.thinking")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
			})
		}

		if msg.Error != "" {
			kitAlert(toneDanger, msg.Error)
		}
	})
}

func (a *App) renderAssistantToolTraces(msgIdx int, msg *assistantMessageItem) {
	t := themeOf()
	running := false
	for _, tr := range msg.Traces {
		if !tr.Done {
			running = true
			break
		}
	}
	expanded := msg.TracesOpen || running

	sec := fmt.Sprintf("%.1f", float64(msg.DurationMs)/1000.0)
	headerText := a.tf("assistant.tools_summary", "count", strconv.Itoa(len(msg.Traces)), "sec", sec)
	if running {
		headerText = a.tf("assistant.tools_running", "count", strconv.Itoa(len(msg.Traces)))
	}

	kitCard(ui.Column().Style(s.Width(s.Fill), s.Overflow(s.Clip)), toneCard).Children(func() {
		trig := ui.ButtonBase().Key(fmt.Sprintf("assist-trace-trig-%d", msgIdx)).Label(headerText).
			Style(s.Width(s.Fill), s.Padding(7, 10), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.tint(1))), colorTransition(motionFast))
		trig.Children(func() {
			ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Grow(1), s.Shrink(1)).Children(func() {
				if running {
					ui.Spinner().Style(s.FontSize(iconXs), s.TextColor(t.primary))
				} else {
					ui.Icon(icoWrench).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.muted))
				}
				numText(headerText).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued), s.SingleLine(true), s.Grow(1), s.Shrink(1))
			})
			chev := icoChevronRight
			if expanded {
				chev = icoChevronDown
			}
			ui.Icon(chev).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.muted))
		})
		trig.OnClick(func() {
			msg.TracesOpen = !msg.TracesOpen
		})

		if expanded {
			kitSeparator(false)
			ui.Column().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(6)).Children(func() {
				for ti, tr := range msg.Traces {
					ui.Row().Key(fmt.Sprintf("assist-tr-%d-%d", msgIdx, ti)).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
						ui.Box().Style(s.Padding(2, 0, 0, 0), s.NoShrink(true)).Children(func() {
							switch {
							case !tr.Done:
								ui.Spinner().Style(s.FontSize(iconXs), s.TextColor(t.primary))
							case tr.Failed:
								ui.Icon(icoAlertCircle).Style(s.Width(iconXs), s.Height(iconXs), s.TextColor(t.dangerText))
							default:
								ui.Icon(icoCheck).Style(s.Width(iconXs), s.Height(iconXs), s.TextColor(t.successText))
							}
						})
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Baseline), s.Gap(8)).Children(func() {
								ui.Text(a.assistantToolDisplayName(tr.Name)).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
								if tr.Done {
									numTextf("%d ms", tr.DurationMs).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
								}
							})
							if tr.Summary != "" {
								col := t.muted
								if tr.Failed {
									col = t.dangerText
								}
								numText(tr.Summary).Style(s.FontSize(t.text.micro), s.TextColor(col))
							}
						})
					})
				}
			})
		}
	})
}

func (a *App) renderAssistantComposer() {
	t := themeOf()
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(840), s.Gap(8)).Children(func() {
		kitTextArea("assist-input-area", &a.assistDraft, kitTextAreaOpts{
			placeholder: a.t("assistant.input_placeholder"),
			label:       a.t("assistant.input_label"),
			disabled:    a.assistBusy,
			minHeight:   56,
			maxHeight:   140,
			onTextKey: func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods != 0 {
					return false
				}
				txt := strings.TrimSpace(k.Text())
				if txt == "" || a.assistBusy {
					return true
				}
				k.SetText("")
				a.SendAssistantPrompt(txt)
				return true
			},
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(a.t("assistant.input_hint")).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))

			if a.assistBusy {
				kitButton("assist-stop-btn", a.t("assistant.stop_btn"), btnOpts{
					variant: btnDanger,
					size:    btnSizeSm,
					icon:    icoStop,
				}).OnClick(func() {
					a.StopAssistant()
					a.markDirty()
				})
			} else {
				kitButton("assist-send-btn", a.t("assistant.send_btn"), btnOpts{
					variant:  btnDefault,
					size:     btnSizeSm,
					icon:     icoSend,
					disabled: strings.TrimSpace(a.assistDraft) == "",
				}).OnClick(func() {
					a.SendAssistantPrompt(a.assistDraft)
					a.markDirty()
				})
			}
		})
	})
}
