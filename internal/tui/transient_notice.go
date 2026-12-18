package tui

import (
	"strings"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

func (m model) modelAppliedNotice() string {
	return i18n.T(i18n.KeyTUINoticeModelApplied, displayValue(m.activeModelLabel(), i18n.T(i18n.KeyTUINoticeNone)), displayValue(m.providerName, i18n.T(i18n.KeyTUINoticeDefaultProvider)), effortDisplayLabel(m.effortDisplay()))
}

func (m model) modelAppliedNoticeFor(persistErr error) (string, transientNoticeTone) {
	if persistErr != nil {
		return i18n.T(i18n.KeyTUINoticeNotSaved, m.modelAppliedNotice(), persistErr.Error()), transientNoticeWarning
	}
	return m.modelAppliedNotice(), transientNoticeSuccess
}

func (m model) effortAppliedNotice() string {
	return i18n.T(i18n.KeyTUINoticeEffort, effortDisplayLabel(m.effortDisplay()))
}

func (m model) selfCorrectAppliedNotice() string {
	if m.megaBrain {
		if m.selfCorrectTests {
			return i18n.T(i18n.KeyTUINoticeSelfCorrectMegaOn)
		}
		return i18n.T(i18n.KeyTUINoticeSelfCorrectMegaOff)
	}
	if m.selfCorrectTests {
		return i18n.T(i18n.KeyTUINoticeSelfCorrectOn)
	}
	return i18n.T(i18n.KeyTUINoticeSelfCorrectOff)
}

const transientNoticeDuration = 4 * time.Second

type transientNoticeTone uint8

const (
	transientNoticeInfo transientNoticeTone = iota
	transientNoticeSuccess
	transientNoticeWarning
)

type transientNotice struct {
	text string
	tone transientNoticeTone
}

type transientNoticeExpiredMsg struct {
	seq int
}

func (m model) showTransientNotice(text string, tone transientNoticeTone) (model, tea.Cmd) {
	m, shown := m.setTransientNotice(text, tone)
	if !shown {
		return m, nil
	}
	seq := m.transientNoticeSeq
	m.transientNoticeTimerSeq = seq
	return m, transientNoticeExpiryCmd(seq)
}

func (m model) showTransientNoticeInline(text string, tone transientNoticeTone) model {
	m, _ = m.setTransientNotice(text, tone)
	return m
}

func transientNoticeExpiryCmd(seq int) tea.Cmd {
	return tea.Tick(transientNoticeDuration, func(time.Time) tea.Msg {
		return transientNoticeExpiredMsg{seq: seq}
	})
}

func (m model) ensureTransientNoticeTimer() (model, tea.Cmd) {
	if m.transientNotice.text == "" || m.transientNoticeTimerSeq == m.transientNoticeSeq {
		return m, nil
	}
	m.transientNoticeTimerSeq = m.transientNoticeSeq
	return m, transientNoticeExpiryCmd(m.transientNoticeSeq)
}

func (m model) setTransientNotice(text string, tone transientNoticeTone) (model, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return m, false
	}
	m.transientNotice = transientNotice{
		text: text,
		tone: tone,
	}
	m.transientNoticeSeq++
	return m, true
}

func (m model) transientNoticeLine(width int) string {
	notice := m.transientNotice
	if strings.TrimSpace(notice.text) == "" {
		return ""
	}
	style := qgTheme.muted
	switch notice.tone {
	case transientNoticeSuccess:
		style = qgTheme.ink
	case transientNoticeWarning:
		style = qgTheme.amber
	}
	return fitStyledLine("  "+style.Render(notice.text), width)
}
