package tailscalewidgets

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/locale"
)

// CarriersEditor edits the endpoint's dialers independently of its AWG profile.
type CarriersEditor struct {
	Box        fyne.CanvasObject
	mode       *widget.Select
	udp, relay *widget.Entry
	region     *widget.Entry
}

func NewCarriersEditor(body map[string]interface{}, onChange func()) *CarriersEditor {
	e := &CarriersEditor{udp: widget.NewEntry(), relay: widget.NewEntry(), region: widget.NewEntry()}
	auto, derp := locale.T("Automatic"), locale.T("DERP only")
	choices := []string{auto, derp}
	selection := auto
	switch mode, _ := body["underlay_mode"].(string); mode {
	case "derp":
		selection = derp
	case "", "auto":
	default:
		choices = append(choices, mode)
		selection = mode
	}
	e.mode = widget.NewSelect(choices, nil)
	e.mode.SetSelected(selection)
	if value := body["derp_region"]; value != nil {
		e.region.SetText(fmt.Sprint(value))
	}
	for key, field := range map[string]*widget.Entry{"wireguard_dialer": e.udp, "derp_dialer": e.relay} {
		if value := body[key]; value != nil {
			if data, err := json.Marshal(value); err == nil {
				field.SetText(string(data))
			}
		}
		field.SetPlaceHolder(`{"detour":"outbound-tag"}`)
	}
	if onChange != nil {
		e.mode.OnChanged = func(string) { onChange() }
		for _, field := range []*widget.Entry{e.udp, e.relay, e.region} {
			field.OnChanged = func(string) { onChange() }
		}
	}
	form := widget.NewForm(
		widget.NewFormItem(locale.T("Tailscale carrier mode"), e.mode),
		widget.NewFormItem(locale.T("Peer UDP dialer (JSON)"), e.udp),
		widget.NewFormItem(locale.T("DERP dialer (JSON)"), e.relay),
		widget.NewFormItem(locale.T("DERP region"), e.region),
	)
	e.Box = widget.NewAccordion(widget.NewAccordionItem(locale.T("Tailscale transport paths"), form))
	return e
}

func (e *CarriersEditor) Apply(body map[string]interface{}) error {
	for _, item := range []struct {
		key   string
		label string
		field *widget.Entry
	}{
		{"wireguard_dialer", "Peer UDP dialer (JSON)", e.udp},
		{"derp_dialer", "DERP dialer (JSON)", e.relay},
	} {
		delete(body, item.key)
		if input := strings.TrimSpace(item.field.Text); input != "" {
			var value map[string]interface{}
			if err := json.Unmarshal([]byte(input), &value); err != nil || value == nil {
				return fmt.Errorf("%s: %s", locale.T(item.label), locale.T("Invalid JSON"))
			}
			body[item.key] = value
		}
	}
	delete(body, "derp_region")
	if input := strings.TrimSpace(e.region.Text); input != "" {
		region, err := strconv.Atoi(input)
		if err != nil || region <= 0 {
			return fmt.Errorf("%s: %s", locale.T("DERP region"), locale.T("Invalid number"))
		}
		body["derp_region"] = region
	}
	delete(body, "underlay_mode")
	switch e.mode.Selected {
	case locale.T("Automatic"):
	case locale.T("DERP only"):
		body["underlay_mode"] = "derp"
	default:
		body["underlay_mode"] = e.mode.Selected
	}
	return nil
}
