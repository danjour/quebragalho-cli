package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

func (m model) handleAttachmentOpenFailed(msg attachmentOpenFailedMsg) (tea.Model, tea.Cmd) {
	return m.appendImageNotice(i18n.T(i18n.KeyTUINoticeOpenAttachmentFailed, msg.err.Error())), nil
}

func (m model) handleFileLinkOpenFailed(msg fileLinkOpenFailedMsg) (tea.Model, tea.Cmd) {
	return m.appendSystemNotice(i18n.T(i18n.KeyTUINoticeOpenFileFailed, msg.err.Error())), nil
}

func (m model) handleAttachmentThumbnail(msg attachmentThumbnailMsg) (tea.Model, tea.Cmd) {
	next := m.storeAttachmentThumbnail(msg)
	if next.btw.active && next.btw.parent != nil {
		parent := *next.btw.parent
		parent = parent.storeAttachmentThumbnail(msg)
		next.btw.parent = &parent
	}
	return next, nil
}

func (m model) handleVideoFrames(msg videoFramesMsg) (tea.Model, tea.Cmd) {
	if m.btw.active && m.btw.parent != nil {
		if _, ok := m.btw.parent.pendingVideoExtractions[msg.id]; ok {
			parent := *m.btw.parent
			parent, cmd := parent.completeVideoFrames(msg)
			m.btw.parent = &parent
			return m, cmd
		}
		return m, nil
	}
	return m.completeVideoFrames(msg)
}
