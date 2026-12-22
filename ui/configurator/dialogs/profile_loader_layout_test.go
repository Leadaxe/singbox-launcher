package dialogs

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"singbox-launcher/internal/locale"
)

// Предупреждение загруженного профиля встаёт на своё место сразу, без
// следующей перерисовки: не под кнопкой «Load .ovpn file…» и не поверх формы.
// Узкое окно — отдельный случай: высота текста известна только после того,
// как ему дали ширину.
func TestProfileWarningDoesNotCoverForm(t *testing.T) {
	const profile = "client\ndev tun\nremote a.example.com 1194\nremote b.example.com 443 tcp\n" +
		"auth-user-pass\nup /etc/openvpn/up.sh\n<ca>\n-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n</ca>\n"

	for name, width := range map[string]float32{"обычное окно": 720, "узкое окно": 0} {
		t.Run(name, func(t *testing.T) {
			test.NewTempApp(t)
			f := newAddServerForm("")
			f.proto.SetSelected(locale.T("OpenVPN"))
			w := test.NewWindow(f.container)
			defer w.Close()
			if width == 0 {
				width = f.container.MinSize().Width // уже окно не сделать
			}
			w.Resize(fyne.NewSize(width, 760))

			l, form := f.profile, f.forms[profileFormScheme]
			l.apply(w, profile, "work.ovpn")

			if !l.status.Visible() || l.status.Text == "" {
				t.Fatal("предупреждения о логине нет")
			}
			pos := fyne.CurrentApp().Driver().AbsolutePositionForObject
			row := l.box.Objects[0] // кнопка с подсказкой
			rowBottom := pos(row).Y + row.Size().Height
			top, bottom := pos(l.status).Y, pos(l.status).Y+l.status.Size().Height
			formTop := pos(form.Object()).Y
			t.Logf("окно %v: кнопка до %v, предупреждение %v–%v (нужно %v), форма с %v",
				w.Canvas().Size(), rowBottom, top, bottom, l.status.MinSize().Height, formTop)
			if top < rowBottom {
				t.Errorf("предупреждение (%v) выше низа кнопки (%v)", top, rowBottom)
			}
			if l.status.Size().Height < l.status.MinSize().Height {
				t.Errorf("текст не помещается: высота %v, нужно %v", l.status.Size().Height, l.status.MinSize().Height)
			}
			if formTop < bottom {
				t.Errorf("форма (%v) выше низа предупреждения (%v)", formTop, bottom)
			}
		})
	}
}
