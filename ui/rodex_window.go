package ui

import (
	"fmt"
	"strconv"

	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

// rodexAttachment is one item attached to the mail being written, keyed by
// the wire inventory index the server acknowledged.
type rodexAttachment struct {
	Index  uint16
	ItemID uint32
	Count  int
}

type RodexWindow struct {
	Window
	unread   bool
	mail     []network.RodexMailHeader
	end      bool
	page     int
	wantNext bool
	selected network.RodexMailHeader
	body     string
	zeny     int64
	items    int
	compose  bool
	to       string
	title    string
	text     string
	sendZeny string
	attach   string
	message  string
	sender   string

	receiverID   int32
	receiverName string
	pendingSend  bool
	attached     []rodexAttachment
	mailWeight   int16
	pickPage     int
}

func (w *RodexWindow) SetUnread(show bool) { w.unread = show }

func (w *RodexWindow) Unread() bool { return w.unread }

func (w *RodexWindow) OpenMailbox(ctx Context) {
	w.EnsureWindow(rodexWindowW, rodexWindowH)
	w.compose = false
	w.message = ""
	w.mail = nil
	w.end = false
	w.page = 0
	w.wantNext = false
	w.selected = network.RodexMailHeader{}
	w.body = ""
	w.resetCompose()
	w.Window.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.applySize()
		w.SetContent(w.widgetTree(w.ctx))
	})
	if ctx.Network != nil {
		_ = ctx.Network.SendRodexOpen()
	}
	w.Publish(ctx)
}

func (w *RodexWindow) Toggle(ctx Context) {
	if w.IsOpen() {
		w.closeMailbox(ctx)
		return
	}
	w.OpenMailbox(ctx)
}

func (w *RodexWindow) closeMailbox(ctx Context) {
	if ctx.Network != nil {
		if w.compose {
			_ = ctx.Network.SendRodexCancelWrite()
		}
		_ = ctx.Network.SendRodexClose()
	}
	w.compose = false
	w.resetCompose()
	w.Close()
	w.Publish(ctx)
}

func (w *RodexWindow) refresh(ctx Context) {
	if w.IsOpen() {
		w.SetContent(w.widgetTree(ctx))
		w.Publish(ctx)
	}
}

// SetList merges a ZC_MAIL_LIST (0x0AC2) or next-page (0x09F0) batch.
// Hercules resends the whole box on refresh, so mail already shown is
// skipped by id rather than listed twice.
func (w *RodexWindow) SetList(ctx Context, list network.RodexMailList) {
	seen := make(map[int64]struct{}, len(w.mail))
	for _, m := range w.mail {
		seen[m.MailID] = struct{}{}
	}
	added := 0
	for _, m := range list.Mail {
		if _, ok := seen[m.MailID]; ok {
			continue
		}
		seen[m.MailID] = struct{}{}
		w.mail = append(w.mail, m)
		added++
	}
	w.end = list.End || (list.NextPage && added == 0)
	if w.wantNext && w.page+1 < w.pageCount() {
		w.page++
	}
	w.wantNext = false
	w.clampPage()
	w.refresh(ctx)
}

func (w *RodexWindow) pageCount() int {
	rows := rodexRows
	if rows < 1 {
		rows = 1
	}
	if len(w.mail) == 0 {
		return 1
	}
	return (len(w.mail) + rows - 1) / rows
}

func (w *RodexWindow) clampPage() {
	if w.page >= w.pageCount() {
		w.page = w.pageCount() - 1
	}
	if w.page < 0 {
		w.page = 0
	}
}

func (w *RodexWindow) pageMail() []network.RodexMailHeader {
	w.clampPage()
	start := w.page * rodexRows
	end := start + rodexRows
	if end > len(w.mail) {
		end = len(w.mail)
	}
	if start > end {
		start = end
	}
	return w.mail[start:end]
}

// NextPage shows the next page, asking the server for the mail below the
// oldest one listed (CZ_REQ_NEXT_MAIL_LIST) when the box is not complete.
func (w *RodexWindow) NextPage(ctx Context) {
	if w.page+1 < w.pageCount() {
		w.page++
		w.refresh(ctx)
		return
	}
	if w.end || len(w.mail) == 0 || ctx.Network == nil {
		return
	}
	last := w.mail[len(w.mail)-1]
	w.wantNext = true
	_ = ctx.Network.SendRodexNextPage(last.OpenType, last.MailID)
}

func (w *RodexWindow) PrevPage(ctx Context) {
	if w.page > 0 {
		w.page--
		w.refresh(ctx)
	}
}

func (w *RodexWindow) SetRead(ctx Context, msg network.RodexRead) {
	w.body = msg.Body
	w.zeny = msg.Zeny
	w.items = msg.Items
	w.compose = false
	w.applySize()
	w.refresh(ctx)
}

func (w *RodexWindow) SetMessage(ctx Context, message string) {
	w.message = message
	w.refresh(ctx)
}

// MailAck applies a delete, get-zeny or get-items acknowledgement locally.
func (w *RodexWindow) MailAck(ctx Context, ack network.RodexMailIDAck) {
	switch ack.Kind {
	case network.PacketZCRodexDelete:
		out := w.mail[:0]
		for _, m := range w.mail {
			if m.MailID != ack.MailID {
				out = append(out, m)
			}
		}
		w.mail = out
		if w.selected.MailID == ack.MailID {
			w.selected = network.RodexMailHeader{}
			w.body = ""
		}
		w.message = "Mail deleted."
	case network.PacketZCRodexGetZeny:
		if ack.Result == 0 {
			if w.selected.MailID == ack.MailID {
				w.zeny = 0
			}
			w.message = "Zeny received."
		} else {
			w.message = "Could not take the zeny."
		}
	case network.PacketZCRodexGetItems:
		if ack.Result == 0 {
			if w.selected.MailID == ack.MailID {
				w.items = 0
			}
			w.message = "Items received."
		} else {
			w.message = "Could not take the items (inventory full?)."
		}
	}
	w.clampPage()
	w.refresh(ctx)
}

func (w *RodexWindow) resetCompose() {
	w.to, w.title, w.text, w.sendZeny, w.attach = "", "", "", "", ""
	w.receiverID, w.receiverName = 0, ""
	w.pendingSend = false
	w.attached = nil
	w.mailWeight = 0
	w.pickPage = 0
}

// StartCompose opens the write form and the server write session
// (CZ_REQ_OPEN_WRITE_MAIL), which attachments need.
func (w *RodexWindow) StartCompose(ctx Context) {
	w.resetCompose()
	w.compose = true
	w.message = ""
	if ctx.Network != nil {
		_ = ctx.Network.SendRodexOpenWrite("")
	}
	w.applySize()
	w.refresh(ctx)
}

func (w *RodexWindow) CancelCompose(ctx Context) {
	if ctx.Network != nil && w.compose {
		_ = ctx.Network.SendRodexCancelWrite()
	}
	w.compose = false
	w.resetCompose()
	w.applySize()
	w.refresh(ctx)
}

func (w *RodexWindow) SetOpenWrite(ctx Context, ack network.RodexOpenWriteAck) {
	if ack.Result == 1 {
		return
	}
	w.compose = false
	w.resetCompose()
	w.message = "Mail cannot be written right now."
	w.applySize()
	w.refresh(ctx)
}

func (w *RodexWindow) SetCheckName(ctx Context, res network.RodexCheckName) {
	if res.CharID == 0 {
		w.receiverID, w.receiverName = 0, ""
		w.pendingSend = false
		w.message = "No character with that name."
		w.refresh(ctx)
		return
	}
	w.receiverID, w.receiverName = res.CharID, w.to
	w.message = fmt.Sprintf("Recipient %s found (Lv %d).", res.Name, res.BaseLevel)
	if w.pendingSend {
		w.pendingSend = false
		w.sendNow(ctx)
	}
	w.refresh(ctx)
}

// AttachItem asks the server to attach an inventory item. The amount box
// picks how many; empty or too large attaches what is left of the stack.
func (w *RodexWindow) AttachItem(ctx Context, item session.InventoryItem) {
	left := item.Amount - w.attachedCount(item.Index)
	if left <= 0 || ctx.Network == nil {
		return
	}
	if w.attachedCount(item.Index) == 0 && len(w.attached) >= network.RodexMaxItems {
		w.SetMessage(ctx, fmt.Sprintf("A mail holds at most %d items.", network.RodexMaxItems))
		return
	}
	n, _ := strconv.Atoi(w.attach)
	if n <= 0 || n > left {
		n = left
	}
	_ = ctx.Network.SendRodexAddItem(item.Index, uint16(n))
}

func (w *RodexWindow) RemoveAttachment(ctx Context, a rodexAttachment) {
	if ctx.Network != nil && a.Count > 0 {
		_ = ctx.Network.SendRodexRemoveItem(a.Index, uint16(a.Count))
	}
}

func (w *RodexWindow) attachedCount(index uint16) int {
	for _, a := range w.attached {
		if a.Index == index {
			return a.Count
		}
	}
	return 0
}

// SetAddAck applies ZC_ACK_ADD_ITEM_RODEX: Count is the amount just added.
func (w *RodexWindow) SetAddAck(ctx Context, ack network.RodexAddAck) {
	if ack.Result != 0 {
		w.SetMessage(ctx, rodexAddError(ack.Result))
		return
	}
	w.mailWeight = ack.Weight
	for i := range w.attached {
		if w.attached[i].Index == ack.Index {
			w.attached[i].Count += int(ack.Count)
			w.message = "Item attached."
			w.refresh(ctx)
			return
		}
	}
	w.attached = append(w.attached, rodexAttachment{Index: ack.Index, ItemID: ack.ItemID, Count: int(ack.Count)})
	w.message = "Item attached."
	w.refresh(ctx)
}

func rodexAddError(result uint8) string {
	switch result {
	case 1:
		return "Too heavy to attach."
	case 3:
		return fmt.Sprintf("A mail holds at most %d items.", network.RodexMaxItems)
	case 4:
		return "That item cannot be mailed."
	default:
		return "Could not attach item."
	}
}

// SetRemoveAck applies ZC_ACK_REMOVE_ITEM_MAIL.
func (w *RodexWindow) SetRemoveAck(ctx Context, ack network.RodexRemoveAck) {
	if ack.Result != 1 {
		w.SetMessage(ctx, "Could not remove item.")
		return
	}
	w.mailWeight = ack.Weight
	out := w.attached[:0]
	for _, a := range w.attached {
		if a.Index == ack.Index {
			a.Count -= int(ack.Count)
			if a.Count <= 0 {
				continue
			}
		}
		out = append(out, a)
	}
	w.attached = out
	w.message = "Item removed."
	w.refresh(ctx)
}

// SetSendResult handles ZC_WRITE_MAIL_RESULT; it returns true on success
// so the caller can refresh the box.
func (w *RodexWindow) SetSendResult(ctx Context, result uint8) bool {
	if result == 0 {
		w.compose = false
		w.resetCompose()
		w.message = "Mail sent."
		w.applySize()
		w.refresh(ctx)
		return true
	}
	switch result {
	case 2:
		w.message = "Daily mail limit reached."
	case 3:
		w.message = "Mail could not be sent: attached item error."
	case 4:
		w.message = "Mail could not be sent: check the recipient first."
	default:
		w.message = "Mail could not be sent (not enough zeny for the fee?)."
	}
	w.refresh(ctx)
	return false
}

func (w *RodexWindow) Send(ctx Context) {
	if ctx.Network == nil || w.to == "" {
		w.SetMessage(ctx, "Enter a recipient.")
		return
	}
	if w.receiverID == 0 || w.receiverName != w.to {
		// The server only accepts a recipient it has just looked up.
		w.pendingSend = true
		_ = ctx.Network.SendCheckName(w.to)
		return
	}
	w.sendNow(ctx)
}

func (w *RodexWindow) sendNow(ctx Context) {
	if ctx.Network == nil {
		return
	}
	n, _ := strconv.ParseInt(w.sendZeny, 10, 64)
	_ = ctx.Network.SendRodexSend(w.to, w.sender, w.title, w.text, n, w.receiverID)
}

func (w *RodexWindow) fee() int64 {
	n, _ := strconv.ParseInt(w.sendZeny, 10, 64)
	return network.RodexMailFee(n, len(w.attached))
}

func (w *RodexWindow) applySize() {
	if w.compose {
		w.SetSize(rodexComposeW, rodexWindowH)
		return
	}
	w.SetSize(rodexWindowW, rodexWindowH)
}

func (w *RodexWindow) Update(ctx Context) bool {
	w.EnsureWindow(rodexWindowW, rodexWindowH)
	if !w.IsOpen() {
		return false
	}
	if ctx.Session != nil {
		w.sender = ctx.Session.SelectedCharacter().Name
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *RodexWindow) widgetTree(ctx Context) widget.Widget {
	title := "RoDEX"
	if w.unread {
		title = "RoDEX *"
	}
	width := rodexWindowW
	if w.compose {
		width = rodexComposeW
	}
	return Win(
		Title(title),
		CloseButton(true),
		OnClose(func() { w.closeMailbox(ctx) }),
		Size(float32(width), float32(rodexWindowH)),
		Content(w.content(ctx)),
		Footer(w.footer(ctx)...),
	)
}

func (w *RodexWindow) content(ctx Context) widget.Widget {
	if w.compose {
		return w.composeForm(ctx)
	}
	rows := []widget.Widget{}
	if w.message != "" {
		rows = append(rows, rotheme.Label(w.message))
	}
	for _, mail := range w.pageMail() {
		mail := mail
		label := fmt.Sprintf("%s — %s", mail.Sender, mail.Title)
		rows = append(rows, rotheme.Button(label, func() {
			w.selected = mail
			if ctx.Network != nil {
				_ = ctx.Network.SendRodexRead(mail.OpenType, mail.MailID)
			}
		}).Height(float32(rodexRowH)))
	}
	pageLabel := fmt.Sprintf("Page %d/%d", w.page+1, w.pageCount())
	if !w.end && len(w.mail) > 0 {
		pageLabel += "+"
	}
	rows = append(rows, primitives.HBox(
		rotheme.Button("<", func() { w.PrevPage(ctx) }),
		primitives.Expanded(rotheme.Label(pageLabel)),
		rotheme.Button(">", func() { w.NextPage(ctx) }),
	).Height(float32(rodexRowH)))
	if w.selected.MailID != 0 {
		rows = append(rows,
			rotheme.Label(fmt.Sprintf("From %s", w.selected.Sender)),
			rotheme.Label(w.body),
			rotheme.Label(fmt.Sprintf("Zeny %d  Items %d", w.zeny, w.items)),
		)
	}
	return primitives.Box(rows...).Padding(float32(rodexPad)).Gap(float32(rodexGap))
}

func (w *RodexWindow) composeForm(ctx Context) widget.Widget {
	to := rotheme.TextField(w.to, textfield.TypeText, func(v string) { w.to = v }, func(string) {}, textfield.MaxLength(24))
	title := rotheme.TextField(w.title, textfield.TypeText, func(v string) { w.title = v }, func(string) {}, textfield.MaxLength(64))
	body := rotheme.TextField(w.text, textfield.TypeText, func(v string) { w.text = v }, func(string) {})
	zeny := rotheme.TextField(w.sendZeny, textfield.TypeText, func(v string) { w.sendZeny = filterDigits(v, 10) }, func(string) {}, textfield.MaxLength(10))
	amount := rotheme.TextField(w.attach, textfield.TypeText, func(v string) { w.attach = filterDigits(v, 5) }, func(string) {}, textfield.MaxLength(5))
	left := []widget.Widget{}
	if w.message != "" {
		left = append(left, rotheme.Label(w.message))
	}
	left = append(left,
		primitives.HBox(primitives.Box(rotheme.Label("To")).Width(float32(rodexLabelW)), primitives.Expanded(to)).Height(float32(rodexRowH)),
		primitives.HBox(primitives.Box(rotheme.Label("Title")).Width(float32(rodexLabelW)), primitives.Expanded(title)).Height(float32(rodexRowH)),
		primitives.HBox(primitives.Box(rotheme.Label("Zeny")).Width(float32(rodexLabelW)), primitives.Expanded(zeny)).Height(float32(rodexRowH)),
		rotheme.Label(fmt.Sprintf("Fee %d z (2%% of zeny + %d z per item)", w.fee(), network.RodexAttachItemCost)),
		primitives.Expanded(body),
	)
	right := []widget.Widget{
		rotheme.Label(fmt.Sprintf("Attached %d/%d  weight %d", len(w.attached), network.RodexMaxItems, w.mailWeight)),
	}
	for _, a := range w.attached {
		a := a
		right = append(right, primitives.HBox(
			primitives.Expanded(rotheme.Label(fmt.Sprintf("%s x%d", marketItemName(ctx, a.ItemID), a.Count))),
			rotheme.Button("Remove", func() { w.RemoveAttachment(ctx, a) }),
		).Height(float32(rodexRowH)))
	}
	right = append(right, primitives.HBox(
		primitives.Box(rotheme.Label("Amount")).Width(float32(rodexLabelW)), primitives.Expanded(amount),
	).Height(float32(rodexRowH)))
	pick := w.pickable(ctx)
	rows := rodexPickRows
	if rows < 1 {
		rows = 1
	}
	pages := (len(pick) + rows - 1) / rows
	if pages < 1 {
		pages = 1
	}
	if w.pickPage >= pages {
		w.pickPage = pages - 1
	}
	start := w.pickPage * rows
	end := start + rows
	if end > len(pick) {
		end = len(pick)
	}
	for _, item := range pick[start:end] {
		item := item
		right = append(right, primitives.HBox(
			primitives.Expanded(rotheme.Label(fmt.Sprintf("%s x%d", inventoryItemDisplayName(ctx.Resources, item), item.Amount-w.attachedCount(item.Index)))),
			rotheme.Button("Attach", func() { w.AttachItem(ctx, item) }),
		).Height(float32(rodexRowH)))
	}
	right = append(right, primitives.HBox(
		rotheme.Button("<", func() {
			if w.pickPage > 0 {
				w.pickPage--
				w.refresh(ctx)
			}
		}),
		primitives.Expanded(rotheme.Label(fmt.Sprintf("Inventory %d/%d", w.pickPage+1, pages))),
		rotheme.Button(">", func() {
			if w.pickPage+1 < pages {
				w.pickPage++
				w.refresh(ctx)
			}
		}),
	).Height(float32(rodexRowH)))
	return primitives.HBox(
		primitives.Expanded(primitives.Box(left...).Gap(float32(rodexGap))),
		primitives.Expanded(primitives.Box(right...).Gap(float32(rodexGap))),
	).Padding(float32(rodexPad)).Gap(float32(rodexGap))
}

// pickable lists inventory items that can still be attached: carried, not
// worn, and not already fully in the mail.
func (w *RodexWindow) pickable(ctx Context) []session.InventoryItem {
	if ctx.Session == nil {
		return nil
	}
	out := []session.InventoryItem{}
	for _, item := range ctx.Session.Inventory.Items {
		if item.ItemID == 0 || item.Amount <= 0 || item.WearLocation != 0 || item.Equipped {
			continue
		}
		if item.Amount-w.attachedCount(item.Index) <= 0 {
			continue
		}
		out = append(out, item)
	}
	return out
}

func (w *RodexWindow) footer(ctx Context) []widget.Widget {
	if w.compose {
		return []widget.Widget{
			rotheme.Button("Cancel", func() { w.CancelCompose(ctx) }),
			rotheme.Button("Check", func() {
				if ctx.Network != nil && w.to != "" {
					_ = ctx.Network.SendCheckName(w.to)
				}
			}),
			rotheme.Button("Send", func() { w.Send(ctx) }),
		}
	}
	return []widget.Widget{
		rotheme.Button("New", func() { w.StartCompose(ctx) }),
		rotheme.Button("Claim", func() {
			if ctx.Network == nil || w.selected.MailID == 0 {
				return
			}
			if w.zeny > 0 {
				_ = ctx.Network.SendRodexGetZeny(w.selected.OpenType, w.selected.MailID)
			}
			if w.items > 0 {
				_ = ctx.Network.SendRodexGetItems(w.selected.OpenType, w.selected.MailID)
			}
		}),
		rotheme.Button("Delete", func() {
			if ctx.Network != nil && w.selected.MailID != 0 {
				_ = ctx.Network.SendRodexDelete(w.selected.OpenType, w.selected.MailID)
			}
		}),
	}
}
