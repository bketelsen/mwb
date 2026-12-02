// internal/network/handler.go
package network

import (
	"log/slog"

	"github.com/bketelsen/mwb/internal/input"
	"github.com/bketelsen/mwb/internal/protocol"
)

// MouseDevice is the interface for mouse injection.
type MouseDevice interface {
	MoveTo(x, y int32) error
	ButtonDown(button uint16) error
	ButtonUp(button uint16) error
	Wheel(delta int32) error
}

// KeyboardDevice is the interface for keyboard injection.
type KeyboardDevice interface {
	KeyDown(code uint16) error
	KeyUp(code uint16) error
}

// Handler processes incoming MWB packets and injects input events.
type Handler struct {
	Mouse    MouseDevice
	Keyboard KeyboardDevice
}

// HandlePacket dispatches a packet to the appropriate handler.
func (h *Handler) HandlePacket(pkt *protocol.Packet) {
	switch pkt.Type {
	case protocol.Mouse:
		h.handleMouse(pkt)
	case protocol.Keyboard:
		h.handleKeyboard(pkt)
	case protocol.Hello, protocol.Awake, protocol.HandshakeAck:
		// expected control packets — ignore silently
	default:
		slog.Debug("unhandled packet type", "type", pkt.Type)
	}
}

func (h *Handler) handleMouse(pkt *protocol.Packet) {
	md := pkt.Mouse
	// Windows reports the cursor up to one pixel past the screen edge
	// (e.g. X=-34 at the left edge of a 1920px screen). Clamp to the device
	// range so the pointer lands exactly on the edge, where hot corners are.
	md.X = clampAbs(md.X)
	md.Y = clampAbs(md.Y)
	var err error
	switch int(md.DwFlags) {
	case protocol.WM_MOUSEMOVE:
		err = h.Mouse.MoveTo(md.X, md.Y)
	case protocol.WM_LBUTTONDOWN:
		err = h.clickAt(md.X, md.Y, input.BTN_LEFT, true)
	case protocol.WM_LBUTTONUP:
		err = h.clickAt(md.X, md.Y, input.BTN_LEFT, false)
	case protocol.WM_RBUTTONDOWN:
		err = h.clickAt(md.X, md.Y, input.BTN_RIGHT, true)
	case protocol.WM_RBUTTONUP:
		err = h.clickAt(md.X, md.Y, input.BTN_RIGHT, false)
	case protocol.WM_MBUTTONDOWN:
		err = h.clickAt(md.X, md.Y, input.BTN_MIDDLE, true)
	case protocol.WM_MBUTTONUP:
		err = h.clickAt(md.X, md.Y, input.BTN_MIDDLE, false)
	case protocol.WM_MOUSEWHEEL:
		delta := md.WheelDelta / 120
		if delta == 0 && md.WheelDelta > 0 {
			delta = 1
		} else if delta == 0 && md.WheelDelta < 0 {
			delta = -1
		}
		err = h.Mouse.Wheel(delta)
	default:
		slog.Debug("unhandled mouse event", "flags", md.DwFlags)
		return
	}
	if err != nil {
		slog.Error("mouse input error", "err", err)
	}
}

// clickAt moves the cursor to the point and then presses or releases the
// button. A failed move returns its error, and the click is skipped.
func (h *Handler) clickAt(x, y int32, button uint16, press bool) error {
	if err := h.Mouse.MoveTo(x, y); err != nil {
		return err
	}
	if press {
		return h.Mouse.ButtonDown(button)
	}
	return h.Mouse.ButtonUp(button)
}

func (h *Handler) handleKeyboard(pkt *protocol.Packet) {
	kd := pkt.Keyboard
	keyCode, ok := input.VKToKeyCode(kd.WVk)
	if !ok {
		slog.Debug("unknown VK code", "vk", kd.WVk)
		return
	}
	var err error
	isUp := (kd.DwFlags & protocol.LLKHF_UP) != 0
	if isUp {
		err = h.Keyboard.KeyUp(keyCode)
	} else {
		err = h.Keyboard.KeyDown(keyCode)
	}
	if err != nil {
		slog.Error("keyboard input error", "err", err)
	}
}

// clampAbs limits an absolute coordinate to the 0-65535 device range.
func clampAbs(v int32) int32 {
	return min(max(v, 0), 65535)
}
