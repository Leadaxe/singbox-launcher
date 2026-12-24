package linkscheme

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	"singbox-launcher/internal/debuglog"
)

// Передача ссылки запущенному экземпляру: система на каждое нажатие стартует
// новый процесс (Windows, Linux), тот отдаёт текст ссылки и выходит. По
// каналу идёт только текст: длина (uint32, big-endian), байты, в ответ один
// байт. Канал открыт только тому же пользователю системы.

const (
	// MaxLink — предел длины ссылки в канале.
	MaxLink = 1 << 20
	// transportTimeout — сколько ждать другую сторону.
	transportTimeout = 5 * time.Second

	ackByte = 'K'
)

// ErrNoInstance — запущенного экземпляра, который принял бы ссылку, нет.
var ErrNoInstance = errors.New("no running instance accepts links")

// writeLink отдаёт ссылку и ждёт подтверждения.
func writeLink(rw io.ReadWriter, link string) error {
	if len(link) == 0 || len(link) > MaxLink {
		return fmt.Errorf("link length %d is out of range", len(link))
	}
	buf := make([]byte, 4, 4+len(link))
	binary.BigEndian.PutUint32(buf, uint32(len(link)))
	if _, err := rw.Write(append(buf, link...)); err != nil {
		return err
	}
	var ack [1]byte
	if _, err := io.ReadFull(rw, ack[:]); err != nil {
		return err
	}
	if ack[0] != ackByte {
		return errors.New("the running instance refused the link")
	}
	return nil
}

// readLink принимает одну ссылку. onLink зовётся до подтверждения.
func readLink(rw io.ReadWriter, onLink func(string)) {
	var head [4]byte
	if _, err := io.ReadFull(rw, head[:]); err != nil {
		return
	}
	n := binary.BigEndian.Uint32(head[:])
	if n == 0 || n > MaxLink {
		debuglog.WarnLog("links: a message of %d bytes refused", n)
		return
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(rw, body); err != nil {
		return
	}
	onLink(string(body))
	if _, err := rw.Write([]byte{ackByte}); err != nil {
		debuglog.DebugLog("links: acknowledge: %v", err)
	}
}
