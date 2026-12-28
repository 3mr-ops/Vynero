package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

func (a *app) modelWorkbenchLinks(c *ui.Context, idx int) {
	if !crossfadeHere {
		return
	}
	if motionButton(c.Key("try-local-mix"), l10n.T("Try Adaptive Transition")).Clicked() {
		a.openModelWorkbench(false, idx)
	}
}
func (a *app) openModelWorkbench(karaoke bool, idx int) {
	kind := "mix-preview"
	if karaoke {
		kind = "karaoke-preview"
	}
	p, q := &a.localModel, &a.localFiles
	if !p.busy() {
		var next, first string
		if idx < 0 {
			idx = q.current
			if idx < 0 || idx >= len(q.songs) {
				idx = 0
			}
		}
		if idx >= 0 && idx < len(q.songs) {
			first = q.songs[idx].path
			if idx+1 < q.limit() {
				next = q.songs[idx+1].path
			}
		}
		changed := false
		if first != "" {
			if karaoke {
				changed = p.karaoke != first
				p.karaoke = first
			} else {
				changed = p.outgoing != first || p.incoming != next
				p.outgoing, p.incoming = first, next
			}
		}
		if changed || (len(p.data) > 0 && p.result.Action != kind) {
			p.clear()
			p.notice = ""
		}
	}
	a.open(route{page: pageModelPreview, section: kind})
	if !a.modelPacks.known && a.modelPacks.operation == "" {
		a.modelCommand("status", "")
	}
}

func modelPreviewError(err error) string {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "two seconds"):
		return "Choose two songs with at least two seconds of audio each."
	case strings.Contains(msg, "no such file") || strings.Contains(msg, "cannot find"):
		return "The selected file or model worker was not found. Choose the file again and check model status."
	case strings.Contains(msg, "install the"):
		return "The model pack is missing. Check model status and install the pack."
	default:
		return "Could not create the preview. Check the model pack and audio format."
	}
}

// The preview only consumes the explicitly chosen local files. Opening this
// page verifies cached packs, but never downloads weights or begins inference.
func (a *app) modelPreviewPage(c *ui.Context) {
	p, m := &a.localModel, &a.modelPacks
	kara := a.route.section == "karaoke-preview"
	kind, pack, title, install := "mix-preview", "automix", "Adaptive Transition preview", "Download Adaptive Transition models"
	if kara {
		kind, pack, title, install = "karaoke-preview", "karaoke", "Karaoke preview", "Download karaoke models"
	}
	a.scrollPage(c, "model-workbench-"+pack, func() {
		a.heading(c, l10n.T(title), l10n.T("LOCAL AUDIO PREVIEWS"))
		text := func(s string) { ui.Text(c, s).TextColor(a.pal.muted).FontSize(14) }
		if kara {
			text(l10n.T("Preview accompaniment or isolated vocals from the first 7.8 seconds. Your original stays unchanged."))
		} else {
			text(l10n.T("Hear the handoff now, without waiting for either song to finish. This preview does not change your queue."))
		}
		ui.Column(c.Key("model-inputs")).FillWidth().Padding(14).Gap(8).Background(a.pal.press).Radius(12).Children(func() {
			pick := func(slot *string, label, button string) {
				name := l10n.T("No file selected")
				if *slot != "" {
					name = filepath.Base(*slot)
				}
				ui.Row(c.Key(label)).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
					ui.Text(c, l10n.T(label)+": "+name).FontWeight(600).FontSize(14).Grow(1).MinWidth(0).SingleLine()
					if motionButton(c.Key(button), l10n.T(button)).Disabled(p.busy()).Clicked() {
						a.chooseModelFile(slot, l10n.T(button))
					}
				})
			}
			if kara {
				pick(&p.karaoke, "Karaoke song", "Choose karaoke audio")
				a.karaokeOutputButtons(c)

			} else {
				pick(&p.outgoing, "Outgoing song", "Choose outgoing audio")
				pick(&p.incoming, "Incoming song", "Choose incoming audio")
			}
		})
		hint := ""
		disabled := true
		switch {
		case p.processing:
			hint = "Analyzing selected audio locally…"
			if p.cancelling {
				hint = "Cancelling model operation…"
			}
		case m.operation != "":
			hint = "Checking downloaded files…"
			if m.operation == "install" {
				hint = "Downloading and verifying…"
			}
		case !m.known:
			hint = "Installation status not checked"
		case !m.ready(pack):
			hint = "The model pack is missing. Check model status and install the pack."
		case (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy()):
			hint = "Preparing the next queue transition. Try the preview when it finishes."
		case kara && p.karaoke == "":
			hint = "Choose one local song to test Karaoke."
		case !kara && (p.outgoing == "" || p.incoming == ""):
			hint = "Choose an outgoing song and an incoming song to test the transition."
		default:
			hint = "Verified and ready for local tests"
			disabled = p.busy()
		}
		text(l10n.T(hint))
		ui.Row(c.Key("actions")).Gap(8).Wrap().Children(func() {
			btn := "Generate transition preview"
			if kara {
				btn = "Generate karaoke preview"
			}
			if motionPrimaryButton(c.Key("render"), l10n.T(btn)).Disabled(disabled).Clicked() {
				a.generateModelPreview(kind)
			}
			if p.processing {
				if motionButton(c.Key("cancel-render"), l10n.T("Cancel")).Disabled(p.cancelling).Clicked() {
					p.abort()
				}
			}
			if !m.known && m.operation == "" {
				if motionButton(c.Key("check"), l10n.T("Check model status")).Disabled(p.processing || (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy())).Clicked() {
					a.modelCommand("status", "")
				}
			}
			if m.known && !m.ready(pack) && m.operation == "" {
				if motionButton(c.Key("install"), l10n.T(install)).Disabled(p.processing || (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy())).Clicked() {
					a.modelCommand("install", pack)
				}
			}
			if m.operation != "" {
				if motionButton(c.Key("cancel-op"), l10n.T("Cancel")).Disabled(m.cancelling).Clicked() {
					m.abort()
				}
			}
		})
		if m.notice != "" {
			text(l10n.T(m.notice))
		}
		if p.notice != "" {
			text(l10n.T(p.notice))
		}
		if len(p.data) == 0 || p.result.Action != kind {
			return
		}
		ui.Column(c.Key("result")).FillWidth().Padding(14).Gap(8).Background(a.pal.press).Radius(12).Children(func() {
			ui.Text(c, l10n.T("Local preview ready")).FontWeight(700).FontSize(17)
			if kara {
				key := "Instrumental preview · %.1f seconds · 4 stems"
				if p.result.Results.OutputStem == "vocals" {
					key = "Vocals preview · %.1f seconds"
				}
				text(fmt.Sprintf(l10n.T(key), p.duration.Seconds()))
			} else {
				mode := "Beat-aligned DJ blend (bass exchange)"
				switch p.result.Results.ModeID {
				case "phrase-blend":
					mode = "Phrase-aware filtered blend (original tempo)"
				case "smooth-fallback":
					mode = "Smooth fallback blend (original tempo)"
				case "phrase-cut":
					mode = "Phrase-aligned cut (tempo differs)"
				case "clean-cut":
					mode = "Clean cut (weak grid)"
				}
				text(fmt.Sprintf(l10n.T("%s · %.1f seconds · %.1f to %.1f BPM · %.1f s overlap"), l10n.T(mode), p.duration.Seconds(), p.result.Results.OutgoingBPM, p.result.Results.IncomingBPM, p.result.Results.OverlapSeconds))
			}
			ui.Row(c).Gap(8).Wrap().Children(func() {
				if p.auditioning {
					if motionButton(c.Key("stop"), l10n.T("Stop preview")).Clicked() {
						p.stopAudition()
					}
				} else {
					label := "Listen to preview"
					if a.localFiles.playing {
						label = "Pause local song and listen"
					}
					if motionPrimaryButton(c.Key("listen"), l10n.T(label)).Disabled(p.busy()).Clicked() {
						if a.localFiles.playing {
							a.toggleLocal()
						}
						a.auditionModelPreview()
					}
				}
				if motionButton(c.Key("save"), l10n.T("Save preview WAV")).Disabled(p.busy()).Clicked() {
					a.saveModelPreview()
				}
			})
		})
	})
}

func (a *app) karaokeOutputButtons(c *ui.Context) {
	p := &a.localModel
	ui.Row(c.Key("stem")).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Text(c, l10n.T("Preview output")).FontSize(14)
		for i, k := range []string{"Accompaniment", "Vocals only"} {
			vocals := i == 1
			button := motionButton
			if vocals == p.vocalsOnly {
				button = motionPrimaryButton
			}
			if button(c.Key(k), l10n.T(k)).AccessSelected(vocals == p.vocalsOnly).Disabled(p.busy()).Clicked() && p.vocalsOnly != vocals {
				p.vocalsOnly = vocals
				p.clear()
				p.notice = ""
			}
		}
	})
}
