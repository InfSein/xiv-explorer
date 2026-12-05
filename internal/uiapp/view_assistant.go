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
		a.assistScroll.Y = 0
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
	a.assistScroll.Y = 0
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

func (a *App) renderAssistantView(c *ui.Context) {
	t := themeOf(c)
	kitPanel(c, a.panelRadius(c)).Fill().Children(func() {
		// 1. 顶部精简标题栏
		a.renderAssistantHeader(c)

		ui.Row(c).Grow(1).Shrink(1).FillWidth().MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			if a.assistHistoryOpen {
				a.renderAssistantHistoryPane(c)
				kitSeparator(c, true).FillHeight()
			}

			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
				// 2. 中部消息阅读流（或空状态示例引导）
				ui.Scroll(c.Key("assist-chat-scroll")).TrackScroll(&a.assistScroll).Grow(1).Shrink(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(20, 24, 24, 24).Children(func() {
						ui.Column(c).FillWidth().MaxWidth(840).Gap(18).Children(func() {
							if len(a.assistMessages) == 0 {
								a.renderAssistantEmptyState(c)
							} else {
								for i := range a.assistMessages {
									a.renderAssistantMessage(c, i, &a.assistMessages[i])
								}
								// 底部滚动锚点
								anchor := ui.Box(c.Key("assist-bottom-anchor")).Size(1, 1)
								if a.assistScrollBottom {
									anchor.ScrollIntoView()
									a.assistScrollBottom = false
								}
							}
						})
					})
				})

				// 3. 底部固定提问输入区（居中 840px 保持一致视觉轴线）
				ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(10, 24, 14, 24).
					BorderWidth(hairline, 0, 0, 0).BorderColor(t.border).Background(t.background).Children(func() {
					a.renderAssistantComposer(c)
				})
			})
		})
	})
}

func (a *App) renderAssistantHistoryPane(c *ui.Context) {
	t := themeOf(c)
	sessions := a.aiHistory.AssistantSessions
	ui.Column(c.Key("assist-history-drawer")).Width(260).Shrink(0).FillHeight().Background(t.sidebar).Children(func() {
		ui.Row(c).FillWidth().Padding(10, 12).Gap(6).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			BorderWidth(0, 0, hairline, 0).BorderColor(t.border).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Shrink(1).Children(func() {
				ui.Text(c, a.t("assistant.history_title")).FontSize(t.text.xs).FontWeight(600).TextColor(t.foreground).SingleLine()
				if len(sessions) > 0 {
					numTextf(c, "(%d)", len(sessions)).FontSize(t.text.micro).TextColor(t.muted).SingleLine()
				}
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				if len(sessions) > 0 {
					if kitButton(c, "assist-hist-clear", a.t("assistant.history_clear_all"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: a.assistBusy}) {
						a.clearAssistantSessions()
					}
				}
				if kitIconButton(c, "assist-hist-close", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeXs}) {
					a.assistHistoryOpen = false
				}
			})
		})

		if len(sessions) == 0 {
			kitEmpty(c, icoClock, a.t("assistant.history_empty"), "", nil)
			return
		}

		ui.Scroll(c.Key("assist-history-scroll")).TrackScroll(&a.assistHistoryScroll).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(8).Gap(6).Children(func() {
				for _, sess := range sessions {
					isCur := a.assistSessionID == sess.ID
					card := ui.Row(c.Key("assist-hist-card-"+sess.ID)).FillWidth().Padding(8, 10).Gap(6).Radius(t.radius.md).
						Border(hairline, t.border).AlignItems(ui.Center)
					if isCur {
						card.Background(t.tint(1.75)).Border(hairline, t.primary)
					} else {
						card.Background(t.card)
					}
					card.Children(func() {
						bodyBtn := ui.ButtonBase(c.Key("assist-hist-load-" + sess.ID)).Label(sess.Title).
							Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Start).Cursor(ui.CursorPointer)
						bodyBtn.Children(func() {
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								ui.Text(c, nonEmptyStr(sess.Title, a.t("assistant.title"))).
									FontSize(t.text.xs).FontWeight(500).TextColor(t.foreground).SingleLine().Shrink(1)
								ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
									numText(c, a.tf("assistant.history_msg_count", "count", strconv.Itoa(len(sess.Messages)))).
										FontSize(t.text.micro).TextColor(t.muted).SingleLine()
									numText(c, time.UnixMilli(sess.UpdatedAt).Format("01-02 15:04")).
										FontSize(t.text.micro).TextColor(t.muted).SingleLine()
								})
							})
						})
						if bodyBtn.Clicked() {
							a.loadAssistantSession(sess.ID)
						}
						if kitIconButton(c, "assist-hist-del-"+sess.ID, icoTrash, a.t("assistant.history_delete"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: a.assistBusy}) {
							a.deleteAssistantSession(sess.ID)
						}
					})
				}
			})
		})
	})
}

func (a *App) renderAssistantHeader(c *ui.Context) {
	t := themeOf(c)
	ui.Row(c).FillWidth().Padding(10, 16).Gap(12).Justify(ui.SpaceBetween).AlignItems(ui.Center).
		BorderWidth(0, 0, hairline, 0).BorderColor(t.border).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Grow(1).Shrink(1).Children(func() {
			ui.Text(c, a.t("assistant.title")).FontSize(t.text.base).FontWeight(600).TextColor(t.foreground).SingleLine()
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			if a.isAIConfigured() {
				drawPill(c, a.cfg.AI.Model, pillNeutral)
			} else if len(a.assistMessages) > 0 {
				if kitButton(c, "assist-go-settings", a.t("settings.ai_go_configure"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoSettings}) {
					a.navigateTab(tabSettings)
				}
			}
			histLbl := a.t("assistant.history_btn")
			if n := len(a.aiHistory.AssistantSessions); n > 0 {
				histLbl += fmt.Sprintf(" (%d)", n)
			}
			histVar := btnOutline
			if a.assistHistoryOpen {
				histVar = btnSecondary
			}
			if kitButton(c, "assist-history-toggle", histLbl, btnOpts{variant: histVar, size: btnSizeSm, icon: icoClock}) {
				a.assistHistoryOpen = !a.assistHistoryOpen
			}
			if kitButton(c, "assist-new-chat", a.t("assistant.new_chat"), btnOpts{
				variant:  btnGhost,
				size:     btnSizeSm,
				icon:     icoPlus,
				disabled: len(a.assistMessages) == 0 && strings.TrimSpace(a.assistDraft) == "",
			}) {
				a.ClearAssistantChat()
			}
		})
	})
}

func (a *App) renderAssistantEmptyState(c *ui.Context) {
	t := themeOf(c)
	ui.Column(c).FillWidth().Padding(32, 0, 12, 0).Gap(20).AlignItems(ui.Center).Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(8).MaxWidth(520).Children(func() {
			ui.Icon(c, icoAssistant).Size(24, 24).TextColor(t.muted)
			ui.Text(c, a.t("assistant.empty_title")).FontSize(t.text.xl).FontWeight(600).TextColor(t.foreground).TextAlign(ui.Center)
			ui.Text(c, a.t("assistant.empty_desc")).FontSize(t.text.sm).LineHeight(lineProse).TextColor(t.muted).TextAlign(ui.Center)
		})

		if !a.isAIConfigured() {
			kitBlock(c, ui.Row(c).FillWidth().MaxWidth(640).Padding(10, 14).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12), toneWarning).Children(func() {
				ui.Text(c, a.t("assistant.ai_unconfigured")).FontSize(t.text.xs).Grow(1).Shrink(1)
				if kitButton(c, "assist-empty-cfg-btn", a.t("settings.ai_go_configure"), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoSettings}) {
					a.navigateTab(tabSettings)
				}
			})
		}

		// 3 个可直接点击发起的真实场景示例提问
		samples := []string{
			a.t("assistant.sample_1"),
			a.t("assistant.sample_2"),
			a.t("assistant.sample_3"),
		}
		ui.Column(c).FillWidth().MaxWidth(640).Gap(8).Children(func() {
			for i, q := range samples {
				btn := kitLinkSurface(c, ui.ButtonBase(c.Key(fmt.Sprintf("assist-sample-%d", i))).Label(q).
					FillWidth().Padding(10, 14).Radius(t.radius.lg).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10))
				btn.Children(func() {
					ui.Text(c, q).FontSize(t.text.sm).TextColor(t.foreground).Grow(1).Shrink(1)
					ui.Icon(c, icoArrowRight).Size(iconSm, iconSm).Shrink(0).TextColor(t.muted)
				})
				if btn.Clicked() {
					if a.isAIConfigured() {
						a.SendAssistantPrompt(q)
					} else {
						a.assistDraft = q
					}
				}
			}
		})
	})
}

func (a *App) renderAssistantMessage(c *ui.Context, idx int, msg *assistantMessageItem) {
	t := themeOf(c)

	// 用户提问：简洁靠右石板块，区分提问与长文回答
	if msg.Role == "user" {
		ui.Row(c.Key(fmt.Sprintf("assist-msg-%d", idx))).FillWidth().Justify(ui.End).Children(func() {
			kitCard(c, ui.Column(c).MaxWidth(660).Padding(10, 14).Selectable(), toneCard).Children(func() {
				ui.Text(c, msg.Content).FontSize(t.text.sm).LineHeight(lineProse).TextColor(t.foreground)
			})
		})
		return
	}

	// 智能助手回答：全宽文档流式阅读体验
	copied := a.assistCopiedIdx == idx && time.Now().Before(a.assistCopiedUntil)
	ui.Column(c.Key(fmt.Sprintf("assist-msg-%d", idx))).FillWidth().Gap(8).
		Padding(0, 0, 12, 0).BorderWidth(0, 0, hairline, 0).BorderColor(t.border).Children(func() {
		// 顶行元信息与复制按钮
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icoAssistant).Size(iconSm, iconSm).TextColor(t.primary)
				ui.Text(c, a.t("assistant.role_assistant")).FontSize(t.text.xs).FontWeight(600).TextColor(t.foreground).SingleLine()
				if msg.Model != "" && msg.Model != a.cfg.AI.Model {
					ui.Text(c, msg.Model).FontSize(t.text.micro).TextColor(t.muted).SingleLine()
				}
				if msg.Streaming {
					ui.Spinner(c).FontSize(spinnerSizeSm).TextColor(t.primary)
				}
			})

			if strings.TrimSpace(msg.Content) != "" {
				lbl := a.t("assistant.copy_reply")
				if copied {
					lbl = a.t("assistant.copied")
				}
				if kitButton(c, fmt.Sprintf("assist-copy-%d", idx), lbl, btnOpts{variant: btnGhost, size: btnSizeXs, icon: icoCopy}) {
					c.WriteClipboard(msg.Content)
					a.assistCopiedIdx = idx
					a.assistCopiedUntil = time.Now().Add(2 * time.Second)
				}
			}
		})

		// 工具调用轨迹折叠条（实时展示正在调用的数据工具，完成后收起可展开核验）
		if len(msg.Traces) > 0 {
			a.renderAssistantToolTraces(c, idx, msg)
		}

		// 回复正文（结构化 Markdown 渲染，带块解析缓存避免每帧重复解析）
		if msg.Content != "" {
			if msg.parsedRaw != msg.Content {
				msg.parsedBlocks = parseMarkdownBlocks(msg.Content)
				msg.parsedRaw = msg.Content
			}
			ui.Column(c).FillWidth().Selectable().Children(func() {
				renderAssistantMarkdownBlocks(c, msg.Content, msg.parsedBlocks)
			})
		} else if msg.Streaming && len(msg.Traces) == 0 {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 0).Children(func() {
				ui.Spinner(c).FontSize(iconSm).TextColor(t.primary)
				ui.Text(c, a.t("assistant.thinking")).FontSize(t.text.xs).TextColor(t.muted)
			})
		}

		if msg.Error != "" {
			kitAlert(c, toneDanger, msg.Error)
		}
	})
}

func (a *App) renderAssistantToolTraces(c *ui.Context, msgIdx int, msg *assistantMessageItem) {
	t := themeOf(c)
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

	kitCard(c, ui.Column(c).FillWidth().Clip(), toneCard).Children(func() {
		trig := ui.ButtonBase(c.Key(fmt.Sprintf("assist-trace-trig-%d", msgIdx))).Label(headerText).
			FillWidth().Padding(7, 10).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).
			Cursor(ui.CursorPointer).Transition(colorTransition(motionFast))
		if trig.Hovered() {
			trig.Background(t.tint(1))
		}
		trig.Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Grow(1).Shrink(1).Children(func() {
				if running {
					ui.Spinner(c).FontSize(iconXs).TextColor(t.primary)
				} else {
					ui.Icon(c, icoWrench).Size(iconXs, iconXs).Shrink(0).TextColor(t.muted)
				}
				numText(c, headerText).FontSize(t.text.xs).FontWeight(500).TextColor(t.subdued).SingleLine().Grow(1).Shrink(1)
			})
			chev := icoChevronRight
			if expanded {
				chev = icoChevronDown
			}
			ui.Icon(c, chev).Size(iconXs, iconXs).Shrink(0).TextColor(t.muted)
		})
		if trig.Clicked() {
			msg.TracesOpen = !msg.TracesOpen
		}

		if expanded {
			kitSeparator(c, false)
			ui.Column(c).FillWidth().Padding(6, 10).Gap(6).Children(func() {
				for ti, tr := range msg.Traces {
					ui.Row(c.Key(fmt.Sprintf("assist-tr-%d-%d", msgIdx, ti))).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
						ui.Box(c).Padding(2, 0, 0, 0).Shrink(0).Children(func() {
							switch {
							case !tr.Done:
								ui.Spinner(c).FontSize(iconXs).TextColor(t.primary)
							case tr.Failed:
								ui.Icon(c, icoAlertCircle).Size(iconXs, iconXs).TextColor(t.dangerText)
							default:
								ui.Icon(c, icoCheck).Size(iconXs, iconXs).TextColor(t.successText)
							}
						})
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
							ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Baseline).Gap(8).Children(func() {
								ui.Text(c, a.assistantToolDisplayName(tr.Name)).FontSize(t.text.xs).FontWeight(500).TextColor(t.foreground).SingleLine()
								if tr.Done {
									numTextf(c, "%d ms", tr.DurationMs).FontSize(t.text.micro).TextColor(t.muted).SingleLine().Shrink(0)
								}
							})
							if tr.Summary != "" {
								col := t.muted
								if tr.Failed {
									col = t.dangerText
								}
								numText(c, tr.Summary).FontSize(t.text.micro).TextColor(col)
							}
						})
					})
				}
			})
		}
	})
}

func (a *App) renderAssistantComposer(c *ui.Context) {
	t := themeOf(c)
	ui.Column(c).FillWidth().MaxWidth(840).Gap(8).Children(func() {
		kitTextArea(c, "assist-input-area", &a.assistDraft, kitTextAreaOpts{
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

		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, a.t("assistant.input_hint")).FontSize(t.text.micro).TextColor(t.muted).SingleLine()

			if a.assistBusy {
				if kitButton(c, "assist-stop-btn", a.t("assistant.stop_btn"), btnOpts{
					variant: btnDanger,
					size:    btnSizeSm,
					icon:    icoStop,
				}) {
					a.StopAssistant()
				}
			} else {
				if kitButton(c, "assist-send-btn", a.t("assistant.send_btn"), btnOpts{
					variant:  btnDefault,
					size:     btnSizeSm,
					icon:     icoSend,
					disabled: strings.TrimSpace(a.assistDraft) == "",
				}) {
					a.SendAssistantPrompt(a.assistDraft)
				}
			}
		})
	})
}
